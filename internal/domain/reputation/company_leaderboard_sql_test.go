package reputation

import (
	"context"
	"regexp"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestSQLCompanyLeaderboardRepository_FiltersCompanyAccounts(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	repo := NewSQLCompanyLeaderboardRepository(db)

	mock.ExpectQuery(
		regexp.MustCompile(
			`(?s)JOIN\s+companies\s+c\s+ON\s+c\.id\s*=\s*bs\.company_id` +
				`\s+AND\s+c\.account_type\s*=\s*\$1` +
				`.*WHERE\s+EXISTS\s*\(` +
				`.*FROM\s+user_subscriptions\s+us` +
				`.*JOIN\s+subscription_plans\s+sp` +
				`.*us\.user_id\s*=\s*c\.owner_id` +
				`.*us\.status\s*=\s*'active'` +
				`.*us\.current_period_end\s*>\s*\(NOW\(\) AT TIME ZONE 'UTC'\).*us\.cancel_at IS NULL.*us\.cancel_at > \(NOW\(\) AT TIME ZONE 'UTC'\)` +
				`` +
				`.*sp\.plan_type\s*=\s*\$1`,
		).String()).
		WithArgs("company").
		WillReturnRows(
			sqlmock.NewRows([]string{
				"id",
				"lifetime_xp",
				"referral_points",
				"name",
				"completed_jobs",
				"cleaner_cancellations",
				"total_reviews",
				"average_rating",
				"repeat_clients",
				"recommendation_percentage",
			}).AddRow(
				2,
				104, 4,
				"Jobira Elite Cleaning",
				15,
				1,
				12,
				4.8,
				4,
				90,
			),
		)

	entries, err := repo.ListCompanyLeaderboard(
		context.Background(),
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(entries) != 1 {
		t.Fatalf("expected 1 company, got %d", len(entries))
	}

	if entries[0].LifetimeXP != 104 {
		t.Fatal("Incorrect lifetime XP")
	}

	if entries[0].ReferralPoints != 4 {
		t.Fatal("Incorrect referral points")
	}

	if entries[0].CompanyID != 2 {
		t.Fatalf(
			"expected company ID 2, got %d",
			entries[0].CompanyID,
		)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet SQL expectations: %v", err)
	}
}

func TestSQLCompanyLeaderboardRepository_RejectsUnsupportedAccountType(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	repo := NewSQLCompanyLeaderboardRepository(db)

	_, err = repo.ListTeamLeaderboard(
		context.Background(),
		"invalid_account_type",
	)

	if err == nil {
		t.Fatal("expected unsupported account type to return an error")
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unexpected database query: %v", err)
	}
}

func TestSQLCompanyLeaderboardRepository_FiltersDuoAccounts(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	repo := NewSQLCompanyLeaderboardRepository(db)

	pattern := `(?s)` +
		`JOIN\s+companies\s+c\s+ON\s+c\.id\s*=\s*bs\.company_id` +
		`.*c\.account_type\s*=\s*\$1` +
		`.*WHERE\s+EXISTS\s*\(` +
		`.*FROM\s+user_subscriptions\s+us` +
		`.*JOIN\s+subscription_plans\s+sp` +
		`.*us\.user_id\s*=\s*c\.owner_id` +
		`.*us\.status\s*=\s*'active'` +
		`.*us\.current_period_end\s*>\s*\(NOW\(\) AT TIME ZONE 'UTC'\).*us\.cancel_at IS NULL.*us\.cancel_at > \(NOW\(\) AT TIME ZONE 'UTC'\)` +
		`` +
		`.*sp\.plan_type\s*=\s*\$1`

	mock.ExpectQuery(pattern).
		WithArgs("duo").
		WillReturnRows(
			sqlmock.NewRows([]string{
				"id",
				"lifetime_xp",
				"referral_points",
				"name",
				"completed_jobs",
				"cleaner_cancellations",
				"total_reviews",
				"average_rating",
				"repeat_clients",
				"recommendation_percentage",
			}).AddRow(
				3,
				104, 4,
				"Jobira Duo",
				12,
				1,
				9,
				4.7,
				3,
				90,
			),
		)

	entries, err := repo.ListTeamLeaderboard(
		context.Background(),
		"duo",
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(entries) != 1 {
		t.Fatalf("expected 1 Duo account, got %d", len(entries))
	}

	if entries[0].LifetimeXP != 104 {
		t.Fatal("Incorrect lifetime XP")
	}

	if entries[0].ReferralPoints != 4 {
		t.Fatal("Incorrect referral points")
	}

	if entries[0].CompanyID != 3 {
		t.Fatalf(
			"expected Duo account ID 3, got %d",
			entries[0].CompanyID,
		)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet SQL expectations: %v", err)
	}
}
