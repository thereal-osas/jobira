package companyaccounts

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/rodrigueghenda/jobira/internal/domain/subscriptionaccess"
)

func TestCompanyCapacityAcceptance(t *testing.T) {
	ctx := context.Background()

	start := time.Now().UTC().Add(48 * time.Hour)
	end := start.Add(2 * time.Hour)

	members := []CompanyWorkforceMember{
		{UserID: 1, Role: "owner"},
		{UserID: 2, Role: "cleaner"},
		{UserID: 3, Role: "cleaner"},
		{UserID: 4, Role: "admin"},
	}

	t.Run("01_internal_workforce_separation", func(t *testing.T) {
		result := companyInternalCapacityMembers(members)

		if len(result) != 2 ||
			result[0].UserID != 2 ||
			result[1].UserID != 3 {
			t.Fatalf("Incorrect internal workforce: %+v", result)
		}
	})

	t.Run("02_available_internal_cleaners", func(t *testing.T) {
		fixture := &duoEffectiveFixture{}

		result, err := EvaluateCompanyWorkforceCapacity(
			ctx, members, fixture, fixture, start, end, 2,
		)

		if err != nil ||
			result.ActiveMembers != 2 ||
			result.AvailableMembers != 2 ||
			!result.SufficientCapacity {
			t.Fatalf("Incorrect workforce capacity: %+v %v",
				result, err)
		}
	})

	t.Run("03_internal_booking_conflicts", func(t *testing.T) {
		fixture := &duoEffectiveFixture{
			conflicts: map[uint]bool{2: true},
		}

		result, err := EvaluateCompanyWorkforceCapacity(
			ctx, members, fixture, fixture, start, end, 2,
		)

		if err != nil ||
			result.AvailableMembers != 1 ||
			result.CapacityShortfall != 1 ||
			result.SufficientCapacity {
			t.Fatalf("Incorrect conflict handling: %+v %v",
				result, err)
		}
	})

	t.Run("04_no_internal_cleaners", func(t *testing.T) {
		fixture := &duoEffectiveFixture{}

		result, err := EvaluateCompanyWorkforceCapacity(
			ctx,
			[]CompanyWorkforceMember{
				{UserID: 1, Role: "owner"},
				{UserID: 4, Role: "admin"},
			},
			fixture, fixture, start, end, 1,
		)

		if err != nil ||
			result.ActiveMembers != 0 ||
			result.AvailableMembers != 0 ||
			result.CapacityShortfall != 1 ||
			result.SufficientCapacity {
			t.Fatalf("Incorrect empty workforce: %+v %v",
				result, err)
		}
	})

	t.Run("05_free_talent_pool", func(t *testing.T) {
		result := resolveCompanyTalentPoolIntelligence(
			CompanyTalentPoolIntelligence{},
			subscriptionaccess.ResolveTalentPoolAccess("free"),
		)

		if result.Capacity != 0 ||
			result.CanInvite ||
			result.BulkInvitationsAllowed {
			t.Fatalf("Free entitlement bypass: %+v", result)
		}
	})

	t.Run("06_standard_talent_pool", func(t *testing.T) {
		result := resolveCompanyTalentPoolIntelligence(
			CompanyTalentPoolIntelligence{
				Pending:   5,
				Accepted:  7,
				Declined:  3,
				Withdrawn: 2,
				Removed:   4,
			},
			subscriptionaccess.ResolveTalentPoolAccess("standard"),
		)

		if result.Capacity != 15 ||
			result.UsedCapacity != 12 ||
			result.RemainingCapacity != 3 ||
			!result.CanInvite ||
			result.BulkInvitationsAllowed {
			t.Fatalf("Incorrect Standard capacity: %+v", result)
		}
	})

	t.Run("07_premium_talent_pool", func(t *testing.T) {
		result := resolveCompanyTalentPoolIntelligence(
			CompanyTalentPoolIntelligence{
				Pending:  10,
				Accepted: 30,
			},
			subscriptionaccess.ResolveTalentPoolAccess("premium"),
		)

		if result.Capacity != 50 ||
			result.UsedCapacity != 40 ||
			result.RemainingCapacity != 10 ||
			!result.CanInvite ||
			!result.BulkInvitationsAllowed {
			t.Fatalf("Incorrect Premium capacity: %+v", result)
		}
	})

	t.Run("08_full_capacity_and_downgrade", func(t *testing.T) {
		full := resolveCompanyTalentPoolIntelligence(
			CompanyTalentPoolIntelligence{
				Pending:  10,
				Accepted: 40,
			},
			subscriptionaccess.ResolveTalentPoolAccess("premium"),
		)

		if full.RemainingCapacity != 0 ||
			full.CanInvite ||
			full.BulkInvitationsAllowed {
			t.Fatalf("Full capacity bypass: %+v", full)
		}

		downgraded := resolveCompanyTalentPoolIntelligence(
			CompanyTalentPoolIntelligence{
				Pending:  10,
				Accepted: 30,
			},
			subscriptionaccess.ResolveTalentPoolAccess("standard"),
		)

		if downgraded.UsedCapacity != 40 ||
			downgraded.OverCapacity != 25 ||
			downgraded.RemainingCapacity != 0 ||
			downgraded.CanInvite {
			t.Fatalf("Incorrect downgrade handling: %+v", downgraded)
		}
	})

	t.Run("09_expired_access_preserves_history", func(t *testing.T) {
		result := resolveCompanyTalentPoolIntelligence(
			CompanyTalentPoolIntelligence{
				Pending:   2,
				Accepted:  8,
				Declined:  4,
				Withdrawn: 3,
				Removed:   1,
			},
			subscriptionaccess.ResolveTalentPoolAccess("free"),
		)

		if result.UsedCapacity != 10 ||
			result.OverCapacity != 10 ||
			result.Accepted != 8 ||
			result.Declined != 4 ||
			result.Withdrawn != 3 ||
			result.Removed != 1 ||
			result.CanInvite ||
			result.BulkInvitationsAllowed {
			t.Fatalf("Relationship history lost: %+v", result)
		}
	})

	t.Run("10_talent_pool_owner_authorization", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()

		mock.ExpectBegin()

		mock.ExpectQuery(
			`(?s)SELECT c.owner_id.*c.owner_id = \$2.*c.account_type = 'company'.*cm.role = 'owner'`,
		).WithArgs(10, 2).
			WillReturnError(sql.ErrNoRows)

		mock.ExpectRollback()

		_, err = NewSQLRepository(db).
			GetCompanyTalentPoolIntelligence(ctx, 10, 2)

		if !errors.Is(err, ErrForbidden) {
			t.Fatalf("Unauthorized Talent Pool access: %v", err)
		}

		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}

		_, err = NewSQLRepository(nil).
			GetCompanyTalentPoolIntelligence(ctx, 0, 1)

		if !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("Invalid company accepted: %v", err)
		}
	})
}
