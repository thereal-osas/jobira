package profilemedia

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
)

func newModerationTestRepository(t *testing.T) (
	*SQLRepository,
	sqlmock.Sqlmock,
) {
	t.Helper()

	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("create sqlmock: %v", err)
	}

	t.Cleanup(func() {
		// Register the expected database close operation.
		mock.ExpectClose()

		if err := db.Close(); err != nil {
			t.Errorf("close database: %v", err)
		}

		if err := mock.ExpectationsWereMet(); err != nil {
			t.Errorf("unmet SQL expectations: %v", err)
		}
	})

	return NewSQLRepository(db), mock
}

func expectModerationUpdate(
	mock sqlmock.Sqlmock,
	mediaID uint,
	status ModerationStatus,
	provider string,
	reason string,
	score interface{},
	reviewer interface{},
) {
	mock.ExpectExec("UPDATE profile_media").
		WithArgs(
			mediaID,
			status,
			provider,
			reason,
			score,
			reviewer,
		).
		WillReturnResult(sqlmock.NewResult(0, 1))
}

func expectModerationAudit(
	mock sqlmock.Sqlmock,
	mediaID uint,
	previous ModerationStatus,
	next ModerationStatus,
	provider string,
	reason string,
	score interface{},
	reviewer interface{},
) {
	mock.ExpectExec("INSERT INTO profile_media_moderation_events").
		WithArgs(
			mediaID,
			previous,
			next,
			provider,
			reason,
			score,
			reviewer,
		).
		WillReturnResult(sqlmock.NewResult(1, 1))
}

func TestApplyModerationDecision_Approve(t *testing.T) {
	repo, mock := newModerationTestRepository(t)

	score := 98.5

	mock.ExpectBegin()

	mock.ExpectQuery("SELECT moderation_status").
		WithArgs(uint(10)).
		WillReturnRows(
			sqlmock.NewRows([]string{"moderation_status"}).
				AddRow("pending"),
		)

	expectModerationUpdate(
		mock,
		10,
		ModerationApproved,
		"aws-rekognition",
		"safe image",
		score,
		nil,
	)

	expectModerationAudit(
		mock,
		10,
		ModerationPending,
		ModerationApproved,
		"aws-rekognition",
		"safe image",
		score,
		nil,
	)

	mock.ExpectQuery("SELECT p.user_id").
		WithArgs(10).
		WillReturnRows(sqlmock.NewRows([]string{"user_id"}))

	mock.ExpectCommit()

	err := repo.ApplyModerationDecision(
		context.Background(),
		10,
		ModerationPending,
		ModerationDecision{
			Status:   ModerationApproved,
			Provider: "aws-rekognition",
			Reason:   "safe image",
			Score:    &score,
		},
		nil,
	)
	if err != nil {
		t.Fatalf("approve photo: %v", err)
	}
}

func TestApplyModerationDecision_Reject(t *testing.T) {
	repo, mock := newModerationTestRepository(t)

	mock.ExpectBegin()

	mock.ExpectQuery("SELECT moderation_status").
		WithArgs(uint(20)).
		WillReturnRows(
			sqlmock.NewRows([]string{"moderation_status"}).
				AddRow("pending"),
		)

	expectModerationUpdate(
		mock,
		20,
		ModerationRejected,
		"aws-rekognition",
		"inappropriate content",
		nil,
		nil,
	)

	expectModerationAudit(
		mock,
		20,
		ModerationPending,
		ModerationRejected,
		"aws-rekognition",
		"inappropriate content",
		nil,
		nil,
	)

	mock.ExpectQuery("SELECT p.user_id").
		WithArgs(20).
		WillReturnRows(sqlmock.NewRows([]string{"user_id"}))

	mock.ExpectCommit()

	err := repo.ApplyModerationDecision(
		context.Background(),
		20,
		ModerationPending,
		ModerationDecision{
			Status:   ModerationRejected,
			Provider: "aws-rekognition",
			Reason:   "inappropriate content",
		},
		nil,
	)
	if err != nil {
		t.Fatalf("reject photo: %v", err)
	}
}

func TestApplyModerationDecision_AdminOverride(t *testing.T) {
	repo, mock := newModerationTestRepository(t)

	reviewerID := uint(99)

	mock.ExpectBegin()

	mock.ExpectQuery("SELECT moderation_status").
		WithArgs(uint(30)).
		WillReturnRows(
			sqlmock.NewRows([]string{"moderation_status"}).
				AddRow("rejected"),
		)

	expectModerationUpdate(
		mock,
		30,
		ModerationApproved,
		"admin",
		"manual review passed",
		nil,
		reviewerID,
	)

	expectModerationAudit(
		mock,
		30,
		ModerationRejected,
		ModerationApproved,
		"admin",
		"manual review passed",
		nil,
		reviewerID,
	)

	mock.ExpectExec("INSERT INTO admin_audit_logs").
		WithArgs(
			uint(99),
			"media.approve",
			"profile_media",
			uint(30),
			"manual review passed",
			`{"moderation_status":"rejected"}`,
			`{"moderation_status":"approved"}`,
		).
		WillReturnResult(sqlmock.NewResult(1, 1))

	mock.ExpectQuery("SELECT p.user_id").
		WithArgs(30).
		WillReturnRows(sqlmock.NewRows([]string{"user_id"}))

	mock.ExpectCommit()

	err := repo.ApplyModerationDecision(
		context.Background(),
		30,
		ModerationRejected,
		ModerationDecision{
			Status:   ModerationApproved,
			Provider: "admin",
			Reason:   "manual review passed",
		},
		&reviewerID,
	)
	if err != nil {
		t.Fatalf("admin override: %v", err)
	}
}

func TestApplyModerationDecision_Conflict(t *testing.T) {
	repo, mock := newModerationTestRepository(t)

	mock.ExpectBegin()

	mock.ExpectQuery("SELECT moderation_status").
		WithArgs(uint(40)).
		WillReturnRows(
			sqlmock.NewRows([]string{"moderation_status"}).
				AddRow("approved"),
		)

	mock.ExpectRollback()

	err := repo.ApplyModerationDecision(
		context.Background(),
		40,
		ModerationPending,
		ModerationDecision{
			Status:   ModerationRejected,
			Provider: "aws-rekognition",
		},
		nil,
	)

	if !errors.Is(err, ErrModerationConflict) {
		t.Fatalf(
			"expected ErrModerationConflict, got %v",
			err,
		)
	}
}

func TestApplyModerationDecision_MissingMedia(t *testing.T) {
	repo, mock := newModerationTestRepository(t)

	mock.ExpectBegin()

	mock.ExpectQuery("SELECT moderation_status").
		WithArgs(uint(50)).
		WillReturnError(sql.ErrNoRows)

	mock.ExpectRollback()

	err := repo.ApplyModerationDecision(
		context.Background(),
		50,
		ModerationPending,
		ModerationDecision{
			Status:   ModerationApproved,
			Provider: "admin",
		},
		nil,
	)

	if !errors.Is(err, ErrMediaNotFound) {
		t.Fatalf(
			"expected ErrMediaNotFound, got %v",
			err,
		)
	}
}

func TestApplyModerationDecision_AuditFailureRollsBack(t *testing.T) {
	repo, mock := newModerationTestRepository(t)

	databaseErr := errors.New("audit insert failed")

	mock.ExpectBegin()

	mock.ExpectQuery("SELECT moderation_status").
		WithArgs(uint(60)).
		WillReturnRows(
			sqlmock.NewRows([]string{"moderation_status"}).
				AddRow("pending"),
		)

	expectModerationUpdate(
		mock,
		60,
		ModerationApproved,
		"admin",
		"approved",
		nil,
		nil,
	)

	mock.ExpectExec("INSERT INTO profile_media_moderation_events").
		WithArgs(
			uint(60),
			ModerationPending,
			ModerationApproved,
			"admin",
			"approved",
			nil,
			nil,
		).
		WillReturnError(databaseErr)

	mock.ExpectRollback()

	err := repo.ApplyModerationDecision(
		context.Background(),
		60,
		ModerationPending,
		ModerationDecision{
			Status:   ModerationApproved,
			Provider: "admin",
			Reason:   "approved",
		},
		nil,
	)

	if !errors.Is(err, databaseErr) {
		t.Fatalf(
			"expected audit error, got %v",
			err,
		)
	}
}

func TestApplyModerationDecision_InvalidInputs(t *testing.T) {
	tests := []struct {
		name     string
		mediaID  uint
		expected ModerationStatus
		decision ModerationDecision
		reviewer *uint
		wantErr  error
	}{
		{
			name:     "zero media ID",
			mediaID:  0,
			expected: ModerationPending,
			decision: ModerationDecision{
				Status:   ModerationApproved,
				Provider: "admin",
			},
			wantErr: ErrInvalidInput,
		},
		{
			name:     "invalid expected status",
			mediaID:  1,
			expected: "unknown",
			decision: ModerationDecision{
				Status:   ModerationApproved,
				Provider: "admin",
			},
			wantErr: ErrInvalidModerationDecision,
		},
		{
			name:     "pending is not a final decision",
			mediaID:  1,
			expected: ModerationPending,
			decision: ModerationDecision{
				Status:   ModerationPending,
				Provider: "admin",
			},
			wantErr: ErrInvalidModerationDecision,
		},
		{
			name:     "missing provider",
			mediaID:  1,
			expected: ModerationPending,
			decision: ModerationDecision{
				Status: ModerationApproved,
			},
			wantErr: ErrInvalidModerationDecision,
		},
		{
			name:     "zero reviewer",
			mediaID:  1,
			expected: ModerationPending,
			decision: ModerationDecision{
				Status:   ModerationApproved,
				Provider: "admin",
			},
			reviewer: func() *uint {
				id := uint(0)
				return &id
			}(),
			wantErr: ErrInvalidModerationDecision,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo, _ := newModerationTestRepository(t)

			err := repo.ApplyModerationDecision(
				context.Background(),
				tt.mediaID,
				tt.expected,
				tt.decision,
				tt.reviewer,
			)

			if !errors.Is(err, tt.wantErr) {
				t.Fatalf(
					"expected %v, got %v",
					tt.wantErr,
					err,
				)
			}
		})
	}
}

func TestListModerationEvents_Success(t *testing.T) {
	repo, mock := newModerationTestRepository(t)

	now := time.Now()
	score := 97.0

	mock.ExpectQuery("FROM profile_media_moderation_events").
		WithArgs(uint(70)).
		WillReturnRows(
			sqlmock.NewRows([]string{
				"id",
				"media_id",
				"previous_status",
				"new_status",
				"provider",
				"reason",
				"score",
				"reviewed_by",
				"created_at",
			}).
				AddRow(
					1,
					70,
					"pending",
					"approved",
					"aws-rekognition",
					"safe image",
					score,
					nil,
					now,
				).
				AddRow(
					2,
					70,
					"approved",
					"rejected",
					"admin",
					"manual override",
					nil,
					99,
					now,
				),
		)

	events, err := repo.ListModerationEvents(
		context.Background(),
		70,
	)
	if err != nil {
		t.Fatalf("list moderation events: %v", err)
	}

	if len(events) != 2 {
		t.Fatalf(
			"expected 2 events, got %d",
			len(events),
		)
	}

	if events[0].NewStatus != ModerationApproved {
		t.Fatalf(
			"expected approved, got %s",
			events[0].NewStatus,
		)
	}

	if events[0].Score == nil ||
		*events[0].Score != score {
		t.Fatal("expected moderation score 97")
	}

	if events[1].ReviewedBy == nil ||
		*events[1].ReviewedBy != 99 {
		t.Fatal("expected admin reviewer ID 99")
	}
}

func TestListModerationEvents_InvalidID(t *testing.T) {
	repo, _ := newModerationTestRepository(t)

	_, err := repo.ListModerationEvents(
		context.Background(),
		0,
	)

	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf(
			"expected ErrInvalidInput, got %v",
			err,
		)
	}
}
