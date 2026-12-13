package propertyprofiles

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/lib/pq"
)

func TestIntegration_ConcurrentOwnershipTransferCreate(t *testing.T) {
	dsn := os.Getenv("JOBIRA_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("JOBIRA_TEST_DATABASE_URL not configured")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	adminDB, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = adminDB.Close() })

	var databaseName string
	if err := adminDB.QueryRowContext(
		ctx, "SELECT current_database()",
	).Scan(&databaseName); err != nil {
		t.Fatal(err)
	}

	if databaseName != "jobira_test" && databaseName != "jobira_talent_test_20261212182541" {
		t.Fatalf("refusing database %q", databaseName)
	}

	schema := fmt.Sprintf(
		"property_concurrency_%d", time.Now().UnixNano(),
	)

	if _, err := adminDB.ExecContext(
		ctx, "CREATE SCHEMA "+pq.QuoteIdentifier(schema),
	); err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(
			context.Background(), 10*time.Second,
		)
		defer cleanupCancel()

		_, err := adminDB.ExecContext(
			cleanupCtx,
			"DROP SCHEMA IF EXISTS "+
				pq.QuoteIdentifier(schema)+" CASCADE",
		)
		if err != nil {
			t.Errorf("schema cleanup: %v", err)
		}
	})

	testDSN, err := pq.ParseURL(dsn)
	if err != nil {
		testDSN = dsn
	}
	testDSN += " search_path=" + schema

	db, err := sql.Open("postgres", testDSN)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	db.SetMaxOpenConns(5)

	_, err = db.ExecContext(ctx, `
        CREATE TABLE companies (
            id BIGINT PRIMARY KEY,
            owner_id BIGINT NOT NULL
        );

        CREATE TABLE property_profiles (
            id BIGSERIAL PRIMARY KEY,
            owner_user_id BIGINT NOT NULL,
            company_id BIGINT,
            name TEXT NOT NULL,
            property_type TEXT NOT NULL,
            property_purpose TEXT,
            address_line_1 TEXT NOT NULL,
            address_line_2 TEXT,
            city TEXT NOT NULL,
            postcode TEXT NOT NULL,
            bedrooms INTEGER,
            bathrooms INTEGER,
            access_instructions TEXT,
            cleaning_instructions TEXT,
            is_active BOOLEAN NOT NULL DEFAULT TRUE,
            created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
            updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
        );

        INSERT INTO companies (id, owner_id)
        VALUES (5, 10);
    `)
	if err != nil {
		t.Fatal(err)
	}

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()

	// Transfer ownership but keep the transaction open.
	_, err = tx.ExecContext(ctx, `
        UPDATE companies
        SET owner_id = 30
        WHERE id = 5
    `)
	if err != nil {
		t.Fatal(err)
	}

	// A short PostgreSQL lock timeout proves whether Create
	// actually waits for the ownership transaction.
	lockDSN := testDSN +
		" options='-c lock_timeout=750ms'"

	lockedDB, err := sql.Open("postgres", lockDSN)
	if err != nil {
		t.Fatal(err)
	}
	defer lockedDB.Close()

	var lockDatabaseName string
	if err := lockedDB.QueryRowContext(
		ctx, "SELECT current_database()",
	).Scan(&lockDatabaseName); err != nil {
		t.Fatal(err)
	}
	if lockDatabaseName != "jobira_test" && lockDatabaseName != "jobira_talent_test_20261212182541" {
		t.Fatalf("lock test connected to %q", lockDatabaseName)
	}

	repo := NewSQLRepository(lockedDB)
	companyID := uint(5)

	property := &Property{
		OwnerUserID:  10,
		CompanyID:    &companyID,
		Name:         "Concurrent Office",
		PropertyType: PropertyTypeOffice,
		AddressLine1: "5 Business Road",
		City:         "London",
		Postcode:     "E1 2AB",
	}

	// The old owner cannot obtain the company lock
	// while the transfer transaction is still open.
	err = repo.Create(ctx, property)

	var pqErr *pq.Error
	if !errors.As(err, &pqErr) ||
		string(pqErr.Code) != "55P03" {
		t.Fatalf(
			"expected PostgreSQL lock timeout 55P03, got %v",
			err,
		)
	}

	// Complete the ownership transfer.
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}

	// Create a company property belonging to the new owner.
	protectedProperty := &Property{
		OwnerUserID:  30,
		CompanyID:    &companyID,
		Name:         "Protected Office",
		PropertyType: PropertyTypeOffice,
		AddressLine1: "30 Business Road",
		City:         "London",
		Postcode:     "E1 2AB",
	}

	if err := repo.Create(ctx, protectedProperty); err != nil {
		t.Fatalf("create protected property: %v", err)
	}

	// Hold an ownership transfer back to the former owner.
	transferTx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer transferTx.Rollback()

	if _, err := transferTx.ExecContext(ctx, `
        UPDATE companies
        SET owner_id = 10
        WHERE id = 5
    `); err != nil {
		t.Fatal(err)
	}

	// The currently committed owner must wait for the
	// outstanding company ownership transaction.
	protectedProperty.Name = "Blocked Update"

	err = repo.Update(ctx, 30, protectedProperty)

	var updateLockErr *pq.Error
	if !errors.As(err, &updateLockErr) ||
		string(updateLockErr.Code) != "55P03" {
		t.Fatalf("expected update lock timeout 55P03, got %v", err)
	}

	err = repo.Archive(ctx, 30, protectedProperty.ID)

	var archiveLockErr *pq.Error
	if !errors.As(err, &archiveLockErr) ||
		string(archiveLockErr.Code) != "55P03" {
		t.Fatalf("expected archive lock timeout 55P03, got %v", err)
	}

	if err := transferTx.Commit(); err != nil {
		t.Fatal(err)
	}

	// User 30 is now the former owner.
	if err := repo.Update(ctx, 30, protectedProperty); !errors.Is(err, ErrPropertyNotFound) {
		t.Fatalf("expected former owner update denied, got %v", err)
	}

	if err := repo.Archive(ctx, 30, protectedProperty.ID); !errors.Is(err, ErrPropertyNotFound) {
		t.Fatalf("expected former owner archive denied, got %v", err)
	}

	// Restore ownership to user 30 for the remaining tests.
	if _, err := db.ExecContext(ctx, `
        UPDATE companies SET owner_id = 30 WHERE id = 5
    `); err != nil {
		t.Fatal(err)
	}

	// The former owner must now be rejected.
	err = repo.Create(ctx, property)
	if !errors.Is(err, ErrForbidden) {
		t.Fatalf(
			"expected former owner forbidden, got %v",
			err,
		)
	}

	// The new owner must be allowed to create.
	property.OwnerUserID = 30

	if err := repo.Create(ctx, property); err != nil {
		t.Fatalf("new owner creation failed: %v", err)
	}

	if property.ID == 0 {
		t.Fatal("expected new property ID")
	}
}
