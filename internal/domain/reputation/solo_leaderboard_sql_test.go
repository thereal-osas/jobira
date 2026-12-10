package reputation

import (
	"context"
	"regexp"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestSQLRepository_SoloLeaderboardEligibility(t *testing.T) {
	repo, mock, cleanup := newMockRepository(t)
	defer cleanup()

	pattern := `(?s)` +
		`FROM\s+cleaner_reputation\s+cr` +
		`.*AND\s*\(\s*\$4\s*=\s*''` +
		`.*\$4\s*=\s*'solo'` +
		`.*EXISTS\s*\(` +
		`.*FROM\s+user_subscriptions\s+us` +
		`.*JOIN\s+subscription_plans\s+sp` +
		`.*us\.user_id\s*=\s*cr\.cleaner_id` +
		`.*us\.status\s*=\s*'active'` +
		`.*us\.current_period_end\s*>\s*\(NOW\(\) AT TIME ZONE 'UTC'\).*us\.cancel_at IS NULL.*us\.cancel_at > \(NOW\(\) AT TIME ZONE 'UTC'\)` +
		`` +
		`.*sp\.plan_type\s*=\s*'solo'`

	mock.ExpectQuery(regexp.MustCompile(pattern).String()).
		WithArgs("", "", nil, "solo").
		WillReturnRows(sqlmock.NewRows([]string{}))

	entries, err := repo.ListLeaderboard(
		context.Background(),
		LeaderboardFilters{AccountType: "solo"},
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(entries) != 0 {
		t.Fatalf("expected zero mock entries, got %d", len(entries))
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet SQL expectations: %v", err)
	}
}

func TestSQLRepository_GeneralLeaderboardPreservesEmptyAccountType(t *testing.T) {
	repo, mock, cleanup := newMockRepository(t)
	defer cleanup()

	pattern := `(?s)` +
		`FROM\s+cleaner_reputation\s+cr` +
		`.*AND\s*\(\s*\$4\s*=\s*''` +
		`.*\$4\s*=\s*'solo'` +
		`.*ORDER\s+BY\s+cr\.cleaner_id\s+ASC`

	mock.ExpectQuery(regexp.MustCompile(pattern).String()).
		WithArgs("", "", nil, "").
		WillReturnRows(sqlmock.NewRows([]string{}))

	entries, err := repo.ListLeaderboard(
		context.Background(),
		LeaderboardFilters{},
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(entries) != 0 {
		t.Fatalf("expected zero mock entries, got %d", len(entries))
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet SQL expectations: %v", err)
	}
}
