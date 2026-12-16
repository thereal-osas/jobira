package profilemedia

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	_ "github.com/lib/pq"
)

func openProfileMediaIntegrationDB(t *testing.T) *sql.DB {
	t.Helper()

	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not configured")
	}

	parsed, err := url.Parse(dsn)
	if err != nil {
		t.Fatalf("invalid test database URL: %v", err)
	}

	if parsed.Scheme != "postgres" &&
		parsed.Scheme != "postgresql" {
		t.Fatal("integration tests require PostgreSQL")
	}

	if (parsed.Hostname() != "localhost" &&
		parsed.Hostname() != "127.0.0.1") ||
		parsed.Port() != "5433" ||
		strings.TrimPrefix(parsed.Path, "/") != "jobira_talent_test_20261212182541" {
		t.Fatal("refusing to run outside jobira_test")
	}

	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}

	db.SetMaxOpenConns(20)
	db.SetMaxIdleConns(10)

	ctx, cancel := context.WithTimeout(
		context.Background(),
		10*time.Second,
	)
	defer cancel()

	if err := db.PingContext(ctx); err != nil {
		db.Close()
		t.Fatal(err)
	}

	var databaseName string
	if err := db.QueryRowContext(
		ctx,
		"SELECT current_database()",
	).Scan(&databaseName); err != nil {
		db.Close()
		t.Fatal(err)
	}

	if databaseName != "jobira_talent_test_20261212182541" {
		db.Close()
		t.Fatalf("unexpected database: %s", databaseName)
	}

	t.Cleanup(func() {
		db.Close()
	})

	return db
}

func createProfileMediaIntegrationUser(
	t *testing.T,
	db *sql.DB,
) uint {
	t.Helper()

	var id uint

	email := fmt.Sprintf(
		"profilemedia-test-%d@example.invalid",
		time.Now().UnixNano(),
	)

	err := db.QueryRow(
		`INSERT INTO users (
			full_name,
			email,
			password_hash
		)
		VALUES ($1, $2, $3)
		RETURNING id`,
		"Profile Media Integration Test",
		email,
		"integration-test-not-a-real-password",
	).Scan(&id)

	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		_, err := db.Exec(
			"DELETE FROM users WHERE id = $1",
			id,
		)
		if err != nil {
			t.Errorf("cleanup test user %d: %v", id, err)
		}
	})

	return id
}

func integrationMedia(
	userID uint,
	key string,
) *ProfileMedia {
	return &ProfileMedia{
		OwnerUserID:     &userID,
		MediaType:       MediaTypePortfolio,
		URL:             "",
		StorageKey:      strings.Replace(key, "pending/", "media/", 1),
		SourceUploadKey: key,
		Caption:         "Integration test",
		SortOrder:       0,
	}
}

func TestIntegration_ConcurrentDuplicateRegistration(t *testing.T) {
	db := openProfileMediaIntegrationDB(t)
	userID := createProfileMediaIntegrationUser(t, db)

	repo := NewSQLRepository(db)

	const workers = 10

	type result struct {
		media   *ProfileMedia
		created bool
		err     error
	}

	results := make(chan result, workers)

	var wg sync.WaitGroup
	start := make(chan struct{})

	key := fmt.Sprintf(
		"pending/users/%d/concurrent-duplicate.jpg",
		userID,
	)

	for i := 0; i < workers; i++ {
		wg.Add(1)

		go func() {
			defer wg.Done()

			<-start

			ctx, cancel := context.WithTimeout(
				context.Background(),
				15*time.Second,
			)
			defer cancel()

			media, created, err :=
				repo.RegisterFinalizedMedia(
					ctx,
					integrationMedia(userID, key),
				)

			results <- result{
				media:   media,
				created: created,
				err:     err,
			}
		}()
	}

	close(start)
	wg.Wait()
	close(results)

	createdCount := 0
	var expectedID uint

	for r := range results {
		if r.err != nil {
			t.Errorf("registration failed: %v", r.err)
			continue
		}

		if r.media == nil {
			t.Error("registration returned nil media")
			continue
		}

		if r.created {
			createdCount++
		}

		if expectedID == 0 {
			expectedID = r.media.ID
		} else if r.media.ID != expectedID {
			t.Errorf(
				"expected media ID %d, got %d",
				expectedID,
				r.media.ID,
			)
		}
	}

	if createdCount != 1 {
		t.Errorf(
			"expected exactly 1 creation, got %d",
			createdCount,
		)
	}

	var count int

	err := db.QueryRow(
		`SELECT COUNT(*)
		 FROM profile_media
		 WHERE source_upload_key = $1`,
		key,
	).Scan(&count)

	if err != nil {
		t.Fatal(err)
	}

	if count != 1 {
		t.Fatalf(
			"expected exactly 1 database record, got %d",
			count,
		)
	}
}

func TestIntegration_ConcurrentPortfolioLimit(t *testing.T) {
	db := openProfileMediaIntegrationDB(t)
	userID := createProfileMediaIntegrationUser(t, db)

	repo := NewSQLRepository(db)

	// Four existing images leave two portfolio slots.
	for i := 0; i < 4; i++ {
		key := fmt.Sprintf(
			"pending/users/%d/existing-%d.jpg",
			userID,
			i,
		)

		_, created, err := repo.RegisterFinalizedMedia(
			context.Background(),
			integrationMedia(userID, key),
		)
		if err != nil {
			t.Fatalf("seed image %d: %v", i, err)
		}
		if !created {
			t.Fatalf("seed image %d was not created", i)
		}
	}

	const workers = 10

	type result struct {
		created bool
		err     error
	}

	results := make(chan result, workers)

	var wg sync.WaitGroup
	start := make(chan struct{})

	for i := 0; i < workers; i++ {
		wg.Add(1)

		go func(index int) {
			defer wg.Done()

			<-start

			ctx, cancel := context.WithTimeout(
				context.Background(),
				15*time.Second,
			)
			defer cancel()

			key := fmt.Sprintf(
				"pending/users/%d/limit-%d.jpg",
				userID,
				index,
			)

			_, created, err :=
				repo.RegisterFinalizedMedia(
					ctx,
					integrationMedia(userID, key),
				)

			results <- result{
				created: created,
				err:     err,
			}
		}(i)
	}

	close(start)
	wg.Wait()
	close(results)

	createdCount := 0
	limitCount := 0

	for r := range results {
		switch {
		case r.err == nil && r.created:
			createdCount++

		case errors.Is(r.err, ErrPortfolioLimitReached):
			limitCount++

		default:
			t.Errorf(
				"unexpected registration result: created=%v err=%v",
				r.created,
				r.err,
			)
		}
	}

	if createdCount != 2 {
		t.Errorf(
			"expected 2 successful uploads, got %d",
			createdCount,
		)
	}

	if limitCount != 8 {
		t.Errorf(
			"expected 8 limit rejections, got %d",
			limitCount,
		)
	}

	var count int

	err := db.QueryRow(
		`SELECT COUNT(*)
		 FROM profile_media
		 WHERE owner_user_id = $1
		   AND media_type = 'portfolio'`,
		userID,
	).Scan(&count)

	if err != nil {
		t.Fatal(err)
	}

	if count != 6 {
		t.Fatalf(
			"expected exactly 6 portfolio images, got %d",
			count,
		)
	}
}
