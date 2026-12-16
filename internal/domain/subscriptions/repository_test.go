package subscriptions

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
)

func newSubscriptionRepositoryTest(
	t *testing.T,
) (*SQLRepository, sqlmock.Sqlmock) {
	t.Helper()

	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf(
			"failed creating sqlmock: %v",
			err,
		)
	}

	return NewSQLRepository(db), mock
}

func planColumns() []string {
	return []string{
		"id",
		"name",
		"role_type",
		"plan_type",
		"subscription_tier",
		"price_pence",
		"billing_interval",
		"application_limit",
		"job_post_limit",
		"cleaner_seat_limit",
		"posting_included",
		"analytics_enabled",
		"team_management",
		"recruitment_tools",
		"domestic_only",
		"job_pulse_enabled",
		"rebooking_enabled",
		"my_cleaners_enabled",
		"company_profile",
		"shared_team_profile",
		"applicant_management",
		"included_permanent_seats",
		"extra_permanent_seat_price_pence",
		"is_active",
		"created_at",
		"updated_at",
	}
}

func planRow(
	id uint,
	name string,
	roleType string,
	planType string,
	pricePence int,
	billingInterval string,
) []driver.Value {
	return []driver.Value{
		id,
		name,
		roleType,
		planType,
		"standard",
		pricePence,
		billingInterval,
		999999, // application_limit
		999999, // job_post_limit
		1,      // cleaner_seat_limit
		true,   // posting_included
		true,   // analytics_enabled
		false,  // team_management
		false,  // recruitment_tools
		false,  // domestic_only
		true,   // job_pulse_enabled
		true,   // rebooking_enabled
		false,  // my_cleaners_enabled
		false,  // company_profile
		false,  // shared_team_profile
		false,  // applicant_management
		1,      // included_permanent_seats
		0,      // extra_permanent_seat_price_pence
		true,   // is_active
		time.Now(),
		time.Now(),
	}
}

func subscriptionColumns() []string {
	return []string{
		"id",
		"user_id",
		"plan_id",
		"status",
		"trial_started_at",
		"trial_ends_at",
		"current_period_start",
		"current_period_end",
		"cancel_at",
		"created_at",
		"updated_at",
	}
}

func TestNewSQLRepository(t *testing.T) {
	db, _, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	repository := NewSQLRepository(db)

	if repository == nil {
		t.Fatal("expected repository")
	}

	if repository.db != db {
		t.Fatal(
			"expected supplied database",
		)
	}
}

func TestSQLRepository_ListPlans_Success(
	t *testing.T,
) {
	repository, mock :=
		newSubscriptionRepositoryTest(t)

	mock.ExpectQuery(
		`(?s)SELECT.*role_type, plan_type, subscription_tier, price_pence.*FROM subscription_plans.*WHERE is_active = true.*ORDER BY price_pence ASC`,
	).
		WillReturnRows(
			sqlmock.NewRows(
				planColumns(),
			).
				AddRow(
					planRow(
						11,
						"Solo Monthly",
						"cleaner",
						"solo",
						1799,
						"monthly",
					)...,
				).
				AddRow(
					planRow(
						12,
						"Solo Annual",
						"cleaner",
						"solo",
						17990,
						"annual",
					)...,
				),
		)

	plans, err := repository.ListPlans(
		context.Background(),
	)

	if err != nil {
		t.Fatalf(
			"unexpected error: %v",
			err,
		)
	}

	if len(plans) != 2 {
		t.Fatalf(
			"expected 2 plans got %d",
			len(plans),
		)
	}

	if plans[0].SubscriptionTier != "standard" {
		t.Fatalf("expected standard tier got %s", plans[0].SubscriptionTier)
	}

	if plans[0].PlanType != "solo" {
		t.Fatalf(
			"expected plan type solo got %s",
			plans[0].PlanType,
		)
	}

	if !plans[0].PostingIncluded {
		t.Fatal(
			"expected posting to be included",
		)
	}
}

func TestSQLRepository_ListPlans_QueryError(
	t *testing.T,
) {
	repository, mock :=
		newSubscriptionRepositoryTest(t)

	queryErr := errors.New("query failed")

	mock.ExpectQuery(
		`(?s)SELECT.*FROM subscription_plans`,
	).
		WillReturnError(queryErr)

	_, err := repository.ListPlans(
		context.Background(),
	)

	if !errors.Is(err, queryErr) {
		t.Fatalf(
			"expected query error got %v",
			err,
		)
	}
}

func TestSQLRepository_ListPlans_ScanError(
	t *testing.T,
) {
	repository, mock :=
		newSubscriptionRepositoryTest(t)

	row := planRow(
		1,
		"Solo Monthly",
		"cleaner",
		"solo",
		1799,
		"monthly",
	)

	// Force ID scan failure.
	row[0] = "bad-id"

	mock.ExpectQuery(
		`(?s)SELECT.*FROM subscription_plans`,
	).
		WillReturnRows(
			sqlmock.NewRows(
				planColumns(),
			).AddRow(row...),
		)

	_, err := repository.ListPlans(
		context.Background(),
	)

	if err == nil {
		t.Fatal("expected scan error")
	}
}

func TestSQLRepository_ListPlans_RowsError(
	t *testing.T,
) {
	repository, mock :=
		newSubscriptionRepositoryTest(t)

	rowsErr := errors.New("rows failed")

	rows := sqlmock.NewRows(
		planColumns(),
	).
		AddRow(
			planRow(
				11,
				"Solo Monthly",
				"cleaner",
				"solo",
				1799,
				"monthly",
			)...,
		).
		RowError(0, rowsErr)

	mock.ExpectQuery(
		`(?s)SELECT.*FROM subscription_plans`,
	).
		WillReturnRows(rows)

	_, err := repository.ListPlans(
		context.Background(),
	)

	if !errors.Is(err, rowsErr) {
		t.Fatalf(
			"expected rows error got %v",
			err,
		)
	}
}

func TestSQLRepository_GetPlanByID_Success(
	t *testing.T,
) {
	repository, mock :=
		newSubscriptionRepositoryTest(t)

	mock.ExpectQuery(
		`(?s)SELECT.*FROM subscription_plans.*WHERE id = \$1`,
	).
		WithArgs(uint(11)).
		WillReturnRows(
			sqlmock.NewRows(
				planColumns(),
			).AddRow(
				planRow(
					11,
					"Solo Monthly",
					"cleaner",
					"solo",
					1799,
					"monthly",
				)...,
			),
		)

	plan, err := repository.GetPlanByID(
		context.Background(),
		11,
	)

	if err != nil {
		t.Fatalf(
			"unexpected error: %v",
			err,
		)
	}

	if plan.ID != 11 {
		t.Fatalf(
			"expected ID 11 got %d",
			plan.ID,
		)
	}

	if plan.SubscriptionTier != "standard" {
		t.Fatalf("expected standard tier got %s", plan.SubscriptionTier)
	}

	if plan.PlanType != "solo" {
		t.Fatalf(
			"expected plan type solo got %s",
			plan.PlanType,
		)
	}

	if plan.PricePence != 1799 {
		t.Fatalf(
			"expected price 1799 got %d",
			plan.PricePence,
		)
	}

	if !plan.PostingIncluded {
		t.Fatal(
			"expected posting to be included",
		)
	}

	if !plan.AnalyticsEnabled {
		t.Fatal(
			"expected analytics to be enabled",
		)
	}
}

func TestSQLRepository_GetPlanByID_NotFound(
	t *testing.T,
) {
	repository, mock :=
		newSubscriptionRepositoryTest(t)

	mock.ExpectQuery(
		`(?s)SELECT.*FROM subscription_plans.*WHERE id = \$1`,
	).
		WithArgs(uint(999)).
		WillReturnError(sql.ErrNoRows)

	_, err := repository.GetPlanByID(
		context.Background(),
		999,
	)

	if !errors.Is(err, ErrPlanNotFound) {
		t.Fatalf(
			"expected ErrPlanNotFound got %v",
			err,
		)
	}
}

func TestSQLRepository_GetPlanByID_DatabaseError(
	t *testing.T,
) {
	repository, mock :=
		newSubscriptionRepositoryTest(t)

	databaseErr := errors.New(
		"database failed",
	)

	mock.ExpectQuery(
		`(?s)SELECT.*FROM subscription_plans.*WHERE id = \$1`,
	).
		WithArgs(uint(2)).
		WillReturnError(databaseErr)

	_, err := repository.GetPlanByID(
		context.Background(),
		2,
	)

	if !errors.Is(err, databaseErr) {
		t.Fatalf(
			"expected database error got %v",
			err,
		)
	}
}

func TestSQLRepository_CreateOrUpdateUserSubscription_BlocksTrial(t *testing.T) {
	repository, mock := newSubscriptionRepositoryTest(t)

	subscription, err := repository.CreateOrUpdateUserSubscription(
		context.Background(),
		10,
		2,
		"trial",
	)

	if subscription != nil {
		t.Fatal("unexpected subscription mutation")
	}

	if !errors.Is(err, ErrBillingManagedSubscription) {
		t.Fatalf("expected billing protection, got %v", err)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestSQLRepository_CreateOrUpdateUserSubscription_BlocksPaidActivation(t *testing.T) {
	repository, mock := newSubscriptionRepositoryTest(t)

	subscription, err := repository.CreateOrUpdateUserSubscription(
		context.Background(),
		10,
		2,
		"active",
	)

	if subscription != nil {
		t.Fatal("unexpected subscription mutation")
	}

	if !errors.Is(err, ErrBillingManagedSubscription) {
		t.Fatalf("expected billing protection, got %v", err)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestSQLRepository_CreateOrUpdateUserSubscription_BlocksPlanReplacement(t *testing.T) {
	repository, mock := newSubscriptionRepositoryTest(t)

	subscription, err := repository.CreateOrUpdateUserSubscription(
		context.Background(),
		10,
		17,
		"trial",
	)

	if subscription != nil {
		t.Fatal("unexpected subscription mutation")
	}

	if !errors.Is(err, ErrBillingManagedSubscription) {
		t.Fatalf("expected billing protection, got %v", err)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestSQLRepository_GetByUserID_Success(
	t *testing.T,
) {
	repository, mock :=
		newSubscriptionRepositoryTest(t)

	now := time.Now()
	cancelAt := now.Add(24 * time.Hour)

	// user_subscriptions has no plan_type column, so the query must
	// select exactly the columns that are scanned.
	mock.ExpectQuery(
		`(?s)SELECT\s+id,\s+user_id,\s+plan_id,\s+status,\s+trial_started_at,\s+trial_ends_at,\s+current_period_start,\s+current_period_end,\s+cancel_at,\s+created_at,\s+updated_at\s+FROM user_subscriptions.*WHERE user_id = \$1`,
	).
		WithArgs(uint(10)).
		WillReturnRows(
			sqlmock.NewRows(
				append(subscriptionColumns()[:8:8], "cancel_at", "created_at", "updated_at"),
			).AddRow(
				5,
				10,
				2,
				"active",
				now,
				nil,
				nil,
				nil,
				cancelAt,
				now,
				now,
			),
		)

	subscription, err := repository.GetByUserID(
		context.Background(),
		10,
	)

	if err != nil {
		t.Fatalf(
			"unexpected error: %v",
			err,
		)
	}

	if subscription.UserID != 10 {
		t.Fatalf(
			"expected user 10 got %d",
			subscription.UserID,
		)
	}

	if subscription.PlanID == nil ||
		*subscription.PlanID != 2 {
		t.Fatal("expected plan ID 2")
	}

	if subscription.CancelAt == nil ||
		!subscription.CancelAt.Equal(cancelAt) {
		t.Fatalf(
			"expected cancel_at %v got %v",
			cancelAt,
			subscription.CancelAt,
		)
	}
}

func TestSQLRepository_GetByUserID_NotFound(
	t *testing.T,
) {
	repository, mock :=
		newSubscriptionRepositoryTest(t)

	mock.ExpectQuery(
		`(?s)SELECT.*FROM user_subscriptions.*WHERE user_id = \$1`,
	).
		WithArgs(uint(999)).
		WillReturnError(sql.ErrNoRows)

	_, err := repository.GetByUserID(
		context.Background(),
		999,
	)

	if !errors.Is(
		err,
		ErrSubscriptionNotFound,
	) {
		t.Fatalf(
			"expected not found got %v",
			err,
		)
	}
}

func TestSQLRepository_GetByUserID_DatabaseError(
	t *testing.T,
) {
	repository, mock :=
		newSubscriptionRepositoryTest(t)

	databaseErr := errors.New(
		"database failed",
	)

	mock.ExpectQuery(
		`(?s)SELECT.*FROM user_subscriptions.*WHERE user_id = \$1`,
	).
		WithArgs(uint(10)).
		WillReturnError(databaseErr)

	_, err := repository.GetByUserID(
		context.Background(),
		10,
	)

	if !errors.Is(err, databaseErr) {
		t.Fatalf(
			"expected database error got %v",
			err,
		)
	}
}

func TestSQLRepository_UpdateStatus_BlocksActivation(t *testing.T) {
	repository, mock := newSubscriptionRepositoryTest(t)

	err := repository.UpdateStatus(
		context.Background(),
		10,
		"active",
	)

	if !errors.Is(err, ErrBillingManagedSubscription) {
		t.Fatalf("expected billing protection, got %v", err)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestSQLRepository_UpdateStatus_BlocksTrialReset(t *testing.T) {
	repository, mock := newSubscriptionRepositoryTest(t)

	err := repository.UpdateStatus(
		context.Background(),
		999,
		"trial",
	)

	if !errors.Is(err, ErrBillingManagedSubscription) {
		t.Fatalf("expected billing protection, got %v", err)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestSQLRepository_UpdateStatus_BlocksCancellation(t *testing.T) {
	repository, mock := newSubscriptionRepositoryTest(t)

	err := repository.UpdateStatus(
		context.Background(),
		10,
		"cancelled",
	)

	if !errors.Is(err, ErrBillingManagedSubscription) {
		t.Fatalf("expected billing protection, got %v", err)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

var _ Repository = (*SQLRepository)(nil)
