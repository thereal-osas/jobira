package matchscore

import (
	"context"
	"database/sql"
	"fmt"
	"math"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/lib/pq"
)

func TestIntegration_ListCandidatesRadius(t *testing.T) {
	dsn := os.Getenv("JOBIRA_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("JOBIRA_TEST_DATABASE_URL not configured")
	}

	// Protect the main Jobira database.
	if !strings.Contains(dsn, "jobira_test") {
		t.Fatal("integration test requires jobira_test database")
	}

	ctx := context.Background()

	adminDB, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer adminDB.Close()

	if err := adminDB.PingContext(ctx); err != nil {
		t.Fatal(err)
	}

	var databaseName string
	if err := adminDB.QueryRowContext(
		ctx,
		"SELECT current_database()",
	).Scan(&databaseName); err != nil {
		t.Fatal(err)
	}

	if databaseName != "jobira_test" {
		t.Fatalf("refusing to run against %q", databaseName)
	}

	schema := fmt.Sprintf(
		"matchscore_test_%d",
		time.Now().UnixNano(),
	)

	_, err = adminDB.ExecContext(
		ctx,
		"CREATE SCHEMA "+pq.QuoteIdentifier(schema),
	)
	if err != nil {
		t.Fatal(err)
	}

	defer func() {
		_, dropErr := adminDB.ExecContext(
			context.Background(),
			"DROP SCHEMA IF EXISTS "+
				pq.QuoteIdentifier(schema)+" CASCADE",
		)
		if dropErr != nil {
			t.Errorf("cleanup failed: %v", dropErr)
		}
	}()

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

	statements := []string{
		`CREATE TABLE users (
			id BIGINT PRIMARY KEY,
			full_name TEXT NOT NULL
		)`,

		`CREATE TABLE jobs (
			id BIGINT PRIMARY KEY,
			client_id BIGINT NOT NULL,
			job_type TEXT NOT NULL,
			location TEXT NOT NULL,
			latitude DOUBLE PRECISION,
			longitude DOUBLE PRECISION
		)`,

		`CREATE TABLE applications (
			id BIGINT PRIMARY KEY,
			job_id BIGINT NOT NULL,
			cleaner_id BIGINT NOT NULL,
			status TEXT NOT NULL,
			created_at TIMESTAMP NOT NULL DEFAULT NOW()
		)`,

		`CREATE TABLE cleaner_profiles (
			user_id BIGINT PRIMARY KEY,
			location TEXT,
			postcode_area TEXT,
			services_offered TEXT,
			availability_status TEXT,
			is_verified BOOLEAN,
			reliability_score INTEGER,
			response_rate INTEGER,
			latitude DOUBLE PRECISION,
			longitude DOUBLE PRECISION,
			travel_radius_miles INTEGER
		)`,

		`CREATE TABLE cleaner_reputation (
			cleaner_id BIGINT PRIMARY KEY,
			average_response_minutes INTEGER,
			average_rating NUMERIC(3,2),
			total_reviews INTEGER,
			badge TEXT
		)`,

		`INSERT INTO users (id, full_name)
		 VALUES
		 (5, 'Test Client'),
		 (7, 'Canary Wharf Cleaner'),
		 (8, 'Manchester Cleaner')`,

		`INSERT INTO jobs (
			id, client_id, job_type, location,
			latitude, longitude
		) VALUES (
			10, 5, 'domestic', 'Canary Wharf, London',
			51.5061, -0.0181
		)`,

		`INSERT INTO cleaner_profiles (
			user_id, location, postcode_area,
			services_offered, availability_status,
			is_verified, reliability_score, response_rate,
			latitude, longitude, travel_radius_miles
		) VALUES
		(
			7, 'Canary Wharf, London', 'E14',
			'domestic cleaning', 'available',
			true, 90, 95,
			51.506156, -0.018127, 15
		),
		(
			8, 'Manchester', 'M1',
			'domestic cleaning', 'available',
			false, 40, 80,
			53.4808, -2.2426, 15
		)`,

		`INSERT INTO cleaner_reputation (
			cleaner_id, average_response_minutes,
			average_rating, total_reviews, badge
		) VALUES
		(7, 10, 4.80, 20, 'Verified'),
		(8, 30, 4.20, 5, 'New Cleaner')`,

		`INSERT INTO applications (
			id, job_id, cleaner_id, status
		) VALUES
		(101, 10, 7, 'pending'),
		(102, 10, 8, 'pending')`,
	}

	for _, statement := range statements {
		if _, err := db.ExecContext(ctx, statement); err != nil {
			t.Fatalf("setup failed: %v", err)
		}
	}

	repo := NewSQLRepository(db)

	candidates, err := repo.ListCandidates(ctx, 10, 5)
	if err != nil {
		t.Fatalf("ListCandidates failed: %v", err)
	}

	if len(candidates) != 2 {
		t.Fatalf(
			"expected 2 applicants, got %d",
			len(candidates),
		)
	}

	byCleaner := make(map[uint]CandidateData)

	for _, candidate := range candidates {
		if _, exists := byCleaner[candidate.CleanerID]; exists {
			t.Fatalf(
				"duplicate cleaner %d",
				candidate.CleanerID,
			)
		}
		byCleaner[candidate.CleanerID] = candidate
	}

	nearby, ok := byCleaner[7]
	if !ok {
		t.Fatal("Canary Wharf cleaner missing")
	}

	if nearby.TravelRadiusMiles != 15 {
		t.Fatalf(
			"expected 15-mile radius, got %d",
			nearby.TravelRadiusMiles,
		)
	}

	if nearby.ReliabilityScore != 90 ||
		nearby.ResponseRate != 95 {
		t.Fatal("cleaner profile scores scanned incorrectly")
	}

	if nearby.CleanerLatitude == nil ||
		nearby.CleanerLongitude == nil ||
		nearby.JobLatitude == nil ||
		nearby.JobLongitude == nil {
		t.Fatal("nearby cleaner coordinates missing")
	}

	if math.Abs(*nearby.CleanerLatitude-51.506156) > 0.000001 {
		t.Fatal("nearby cleaner latitude incorrect")
	}

	distant, ok := byCleaner[8]
	if !ok {
		t.Fatal("Manchester cleaner missing")
	}

	if distant.CleanerLatitude == nil ||
		math.Abs(*distant.CleanerLatitude-53.4808) > 0.000001 {
		t.Fatal("Manchester coordinates scanned incorrectly")
	}

	service := NewService(repo)

	result, err := service.RankJobCandidates(ctx, 10, 5)
	if err != nil {
		t.Fatalf("RankJobCandidates failed: %v", err)
	}

	if result.TotalApplicants != 2 {
		t.Fatalf(
			"expected 2 ranked applicants, got %d",
			result.TotalApplicants,
		)
	}

	found := make(map[uint]CleanerMatch)
	for _, match := range result.Matches {
		found[match.CleanerID] = match
	}

	nearbyMatch, ok := found[7]
	if !ok {
		t.Fatal("nearby cleaner missing from ranking")
	}

	if nearbyMatch.WithinTravelRadius == nil ||
		!*nearbyMatch.WithinTravelRadius {
		t.Fatal("nearby cleaner should be within radius")
	}

	if nearbyMatch.DistanceMiles == nil ||
		*nearbyMatch.DistanceMiles > 15 {
		t.Fatal("nearby cleaner distance incorrect")
	}

	distantMatch, ok := found[8]
	if !ok {
		t.Fatal("distant cleaner must remain visible")
	}

	if distantMatch.WithinTravelRadius == nil ||
		*distantMatch.WithinTravelRadius {
		t.Fatal("Manchester cleaner should be outside radius")
	}

	if distantMatch.DistanceMiles == nil ||
		*distantMatch.DistanceMiles <= 15 {
		t.Fatal("Manchester distance incorrect")
	}

	t.Logf(
		"PASS: nearby=%.2f miles, distant=%.2f miles",
		*nearbyMatch.DistanceMiles,
		*distantMatch.DistanceMiles,
	)
}
