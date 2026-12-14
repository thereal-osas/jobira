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

func TestIntegration_PropertyOwnership(t *testing.T) {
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

	if databaseName != "jobira_test" {
		t.Fatalf("refusing database %q", databaseName)
	}

	schema := fmt.Sprintf("property_security_%d", time.Now().UnixNano())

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
			"DROP SCHEMA IF EXISTS "+pq.QuoteIdentifier(schema)+" CASCADE",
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

	_, err = db.ExecContext(ctx, `
        CREATE TABLE users (
    id BIGINT PRIMARY KEY,
    role TEXT NOT NULL,
    account_family TEXT NOT NULL,
    account_status TEXT NOT NULL
);

CREATE TABLE subscription_plans (
    id BIGINT PRIMARY KEY,
    plan_type TEXT NOT NULL,
    role_type TEXT NOT NULL,
    subscription_tier TEXT NOT NULL,
    billing_interval TEXT NOT NULL,
    is_active BOOLEAN NOT NULL DEFAULT TRUE
);

CREATE TABLE user_subscriptions (
    user_id BIGINT NOT NULL,
    plan_id BIGINT NOT NULL,
    status TEXT NOT NULL,
    current_period_end TIMESTAMPTZ,
    cancel_at TIMESTAMPTZ,
    updated_at TIMESTAMPTZ DEFAULT NOW()
);

CREATE TABLE platform_access_settings (
    id BIGINT PRIMARY KEY,
    launch_grace_enabled BOOLEAN NOT NULL DEFAULT FALSE,
    launch_grace_started_at TIMESTAMP
);

INSERT INTO users (
    id,role,account_family,account_status
) VALUES
    (10,'client','household','active'),
    (20,'client','household','active');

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
    `)
	if err != nil {
		t.Fatal(err)
	}

	repo := NewSQLRepository(db)

	property := &Property{
		OwnerUserID:     10,
		Name:            "Test Flat",
		PropertyType:    PropertyTypeFlat,
		PropertyPurpose: "personal_cleaning",
		AddressLine1:    "1 Test Street",
		City:            "London",
		Postcode:        "E1 1AA",
	}

	if !CanManagePropertyPurpose("household", property.PropertyPurpose, property.PropertyType) {
		t.Fatal("Household purpose rejected")
	}

	if err := repo.Create(ctx, property); err != nil {
		t.Fatal(err)
	}

	property.Name = "Updated Flat"

	t.Run("outsider cannot update", func(t *testing.T) {
		err := repo.Update(ctx, 20, property)
		if !errors.Is(err, ErrPropertyNotFound) {
			t.Fatalf("expected property not found, got %v", err)
		}
	})

	t.Run("owner can update", func(t *testing.T) {
		if err := repo.Update(ctx, 10, property); err != nil {
			t.Fatal(err)
		}

		saved, err := repo.GetByID(ctx, property.ID)
		if err != nil {
			t.Fatal(err)
		}
		if saved.Name != "Updated Flat" {
			t.Fatalf("unexpected name: %q", saved.Name)
		}
	})

	t.Run("outsider cannot archive", func(t *testing.T) {
		err := repo.Archive(ctx, 20, property.ID)
		if !errors.Is(err, ErrPropertyNotFound) {
			t.Fatalf("expected property not found, got %v", err)
		}
	})

	t.Run("owner can archive", func(t *testing.T) {
		if err := repo.Archive(ctx, 10, property.ID); err != nil {
			t.Fatal(err)
		}

		saved, err := repo.GetByID(ctx, property.ID)
		if err != nil {
			t.Fatal(err)
		}
		if saved.IsActive {
			t.Fatal("property should be archived")
		}
	})
}
func TestIntegration_CompanyPropertyOwnershipTransfer(t *testing.T) {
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

	if databaseName != "jobira_test" {
		t.Fatalf("refusing database %q", databaseName)
	}

	schema := fmt.Sprintf("property_transfer_%d", time.Now().UnixNano())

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
			"DROP SCHEMA IF EXISTS "+pq.QuoteIdentifier(schema)+" CASCADE",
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

	repo := NewSQLRepository(db)
	companyID := uint(5)

	property := &Property{
		OwnerUserID:  10,
		CompanyID:    &companyID,
		Name:         "Company Office",
		PropertyType: PropertyTypeOffice,
		AddressLine1: "10 Business Road",
		City:         "London",
		Postcode:     "E1 2AB",
	}

	if err := repo.Create(ctx, property); err != nil {
		t.Fatal(err)
	}

	t.Run("outsider cannot create company property", func(t *testing.T) {
		outsiderProperty := &Property{
			OwnerUserID:  20,
			CompanyID:    &companyID,
			Name:         "Unauthorised Office",
			PropertyType: PropertyTypeOffice,
			AddressLine1: "20 Business Road",
			City:         "London",
			Postcode:     "E1 2AB",
		}

		err := repo.Create(ctx, outsiderProperty)
		if !errors.Is(err, ErrForbidden) {
			t.Fatalf("expected forbidden, got %v", err)
		}
	})

	t.Run("company owner can create property", func(t *testing.T) {
		ownerProperty := &Property{
			OwnerUserID:  10,
			CompanyID:    &companyID,
			Name:         "Second Company Office",
			PropertyType: PropertyTypeOffice,
			AddressLine1: "11 Business Road",
			City:         "London",
			Postcode:     "E1 2AB",
		}

		if err := repo.Create(ctx, ownerProperty); err != nil {
			t.Fatal(err)
		}

		if ownerProperty.ID == 0 {
			t.Fatal("expected created property ID")
		}
	})

	t.Run("outsider cannot create company property", func(t *testing.T) {
		outsiderProperty := &Property{
			OwnerUserID:  20,
			CompanyID:    &companyID,
			Name:         "Unauthorised Office",
			PropertyType: PropertyTypeOffice,
			AddressLine1: "20 Business Road",
			City:         "London",
			Postcode:     "E1 2AB",
		}

		err := repo.Create(ctx, outsiderProperty)
		if !errors.Is(err, ErrForbidden) {
			t.Fatalf("expected forbidden, got %v", err)
		}
	})

	t.Run("company owner can create property", func(t *testing.T) {
		ownerProperty := &Property{
			OwnerUserID:  10,
			CompanyID:    &companyID,
			Name:         "Second Company Office",
			PropertyType: PropertyTypeOffice,
			AddressLine1: "11 Business Road",
			City:         "London",
			Postcode:     "E1 2AB",
		}

		if err := repo.Create(ctx, ownerProperty); err != nil {
			t.Fatal(err)
		}

		if ownerProperty.ID == 0 {
			t.Fatal("expected created property ID")
		}
	})

	property.Name = "Updated Company Office"

	t.Run("company owner can update", func(t *testing.T) {
		if err := repo.Update(ctx, 10, property); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("company outsider cannot update", func(t *testing.T) {
		if err := repo.Update(ctx, 20, property); !errors.Is(err, ErrPropertyNotFound) {
			t.Fatalf("expected property not found, got %v", err)
		}
	})
	t.Run("current owner can read company property", func(t *testing.T) {
		saved, err := repo.GetAccessibleByID(ctx, 10, property.ID)
		if err != nil {
			t.Fatal(err)
		}
		if saved.ID != property.ID {
			t.Fatalf("unexpected property ID: %d", saved.ID)
		}
	})

	t.Run("outsider cannot read company property", func(t *testing.T) {
		_, err := repo.GetAccessibleByID(ctx, 20, property.ID)
		if !errors.Is(err, ErrPropertyNotFound) {
			t.Fatalf("expected property not found, got %v", err)
		}
	})

	t.Run("current owner can list company properties", func(t *testing.T) {
		properties, err := repo.ListAccessibleByCompany(ctx, 10, companyID)
		if err != nil {
			t.Fatal(err)
		}
		if len(properties) == 0 {
			t.Fatal("expected company properties")
		}
	})

	t.Run("outsider cannot list company properties", func(t *testing.T) {
		properties, err := repo.ListAccessibleByCompany(ctx, 20, companyID)
		if err != nil {
			t.Fatal(err)
		}
		if len(properties) != 0 {
			t.Fatalf("outsider received %d properties", len(properties))
		}
	})

	if _, err := db.ExecContext(
		ctx, "UPDATE companies SET owner_id = 30 WHERE id = 5",
	); err != nil {
		t.Fatal(err)
	}

	t.Run("former owner cannot read after transfer", func(t *testing.T) {
		_, err := repo.GetAccessibleByID(ctx, 10, property.ID)
		if !errors.Is(err, ErrPropertyNotFound) {
			t.Fatalf("expected property not found, got %v", err)
		}
	})

	t.Run("new owner can read after transfer", func(t *testing.T) {
		saved, err := repo.GetAccessibleByID(ctx, 30, property.ID)
		if err != nil {
			t.Fatal(err)
		}
		if saved.ID != property.ID {
			t.Fatalf("unexpected property ID: %d", saved.ID)
		}
	})

	t.Run("former owner cannot list after transfer", func(t *testing.T) {
		properties, err := repo.ListAccessibleByCompany(ctx, 10, companyID)
		if err != nil {
			t.Fatal(err)
		}
		if len(properties) != 0 {
			t.Fatalf("former owner received %d properties", len(properties))
		}
	})

	t.Run("new owner can list after transfer", func(t *testing.T) {
		properties, err := repo.ListAccessibleByCompany(ctx, 30, companyID)
		if err != nil {
			t.Fatal(err)
		}
		if len(properties) == 0 {
			t.Fatal("new owner should see company properties")
		}
	})
	t.Run("former owner cannot create", func(t *testing.T) {
		formerOwnerProperty := &Property{
			OwnerUserID:  10,
			CompanyID:    &companyID,
			Name:         "Former Owner Property",
			PropertyType: PropertyTypeOffice,
			AddressLine1: "12 Business Road",
			City:         "London",
			Postcode:     "E1 2AB",
		}

		err := repo.Create(ctx, formerOwnerProperty)
		if !errors.Is(err, ErrForbidden) {
			t.Fatalf("expected forbidden, got %v", err)
		}
	})

	t.Run("new owner can create", func(t *testing.T) {
		newOwnerProperty := &Property{
			OwnerUserID:  30,
			CompanyID:    &companyID,
			Name:         "New Owner Property",
			PropertyType: PropertyTypeOffice,
			AddressLine1: "13 Business Road",
			City:         "London",
			Postcode:     "E1 2AB",
		}

		if err := repo.Create(ctx, newOwnerProperty); err != nil {
			t.Fatal(err)
		}

		if newOwnerProperty.ID == 0 {
			t.Fatal("expected created property ID")
		}
	})

	t.Run("former owner cannot update", func(t *testing.T) {
		if err := repo.Update(ctx, 10, property); !errors.Is(err, ErrPropertyNotFound) {
			t.Fatalf("expected property not found, got %v", err)
		}
	})

	t.Run("former owner cannot archive", func(t *testing.T) {
		if err := repo.Archive(ctx, 10, property.ID); !errors.Is(err, ErrPropertyNotFound) {
			t.Fatalf("expected property not found, got %v", err)
		}
	})

	t.Run("new owner can update", func(t *testing.T) {
		if err := repo.Update(ctx, 30, property); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("new owner can archive", func(t *testing.T) {
		if err := repo.Archive(ctx, 30, property.ID); err != nil {
			t.Fatal(err)
		}

		saved, err := repo.GetByID(ctx, property.ID)
		if err != nil {
			t.Fatal(err)
		}

		if saved.IsActive {
			t.Fatal("company property should be archived")
		}
	})
}

func TestIntegration_ArchivedPropertyAccess(t *testing.T) {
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
	if err := adminDB.QueryRowContext(ctx,
		"SELECT current_database()",
	).Scan(&databaseName); err != nil {
		t.Fatal(err)
	}

	if databaseName != "jobira_test" {
		t.Fatalf("refusing database %q", databaseName)
	}

	schema := fmt.Sprintf("property_archive_%d", time.Now().UnixNano())

	if _, err := adminDB.ExecContext(ctx,
		"CREATE SCHEMA "+pq.QuoteIdentifier(schema),
	); err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		cleanupCtx, cancel := context.WithTimeout(
			context.Background(), 10*time.Second,
		)
		defer cancel()

		_, err := adminDB.ExecContext(cleanupCtx,
			"DROP SCHEMA IF EXISTS "+pq.QuoteIdentifier(schema)+" CASCADE",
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
        VALUES (5, 30);
    `)
	if err != nil {
		t.Fatal(err)
	}

	repo := NewSQLRepository(db)
	service := NewService(repo)
	companyID := uint(5)

	property := &Property{
		OwnerUserID:        30,
		CompanyID:          &companyID,
		Name:               "Archived Office",
		PropertyType:       PropertyTypeOffice,
		AddressLine1:       "30 Business Road",
		City:               "London",
		Postcode:           "E1 2AB",
		AccessInstructions: func() *string { s := "Private access code"; return &s }(),
	}

	if err := repo.Create(ctx, property); err != nil {
		t.Fatal(err)
	}

	if err := repo.Archive(ctx, 30, property.ID); err != nil {
		t.Fatal(err)
	}

	t.Run("archived property excluded from listing", func(t *testing.T) {
		properties, err := repo.ListAccessibleByCompany(ctx, 30, companyID)
		if err != nil {
			t.Fatal(err)
		}
		if len(properties) != 0 {
			t.Fatalf("expected no active properties, got %d", len(properties))
		}
	})

	t.Run("former owner cannot read archived property", func(t *testing.T) {
		_, err := repo.GetAccessibleByID(ctx, 10, property.ID)
		if !errors.Is(err, ErrPropertyNotFound) {
			t.Fatalf("expected property not found, got %v", err)
		}
	})

	t.Run("current owner sees inactive status", func(t *testing.T) {
		_, err := service.GetByID(ctx, 30, property.ID)
		if !errors.Is(err, ErrPropertyInactive) {
			t.Fatalf("expected property inactive, got %v", err)
		}
	})
}
