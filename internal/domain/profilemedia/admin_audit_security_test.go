package profilemedia

import (
	"context"
	"errors"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestMediaAdministrativeAuditSecurity(t *testing.T) {
	databaseErr := errors.New("database operation failed")
	reviewerID := uint(99)

	tests := []struct {
		name     string
		status   ModerationStatus
		reviewer *uint
		failure  string
	}{
		{
			"manual_approval",
			ModerationApproved,
			&reviewerID,
			"",
		},
		{
			"manual_rejection",
			ModerationRejected,
			&reviewerID,
			"",
		},
		{
			"automated_moderation",
			ModerationApproved,
			nil,
			"",
		},
		{
			"audit_insert_failure",
			ModerationApproved,
			&reviewerID,
			"audit",
		},
		{
			"moderation_event_failure",
			ModerationRejected,
			&reviewerID,
			"event",
		},
		{
			"xp_lookup_failure",
			ModerationApproved,
			&reviewerID,
			"xp",
		},
		{
			"commit_failure",
			ModerationApproved,
			&reviewerID,
			"commit",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()

			repo := NewSQLRepository(db)

			decision := ModerationDecision{
				Status:   tt.status,
				Provider: "manual",
				Reason:   "review completed",
			}

			if tt.reviewer == nil {
				decision.Provider = "automated"
			}

			mock.ExpectBegin()

			mock.ExpectQuery(
				"SELECT moderation_status FROM profile_media",
			).
				WithArgs(uint(30)).
				WillReturnRows(
					sqlmock.NewRows(
						[]string{"moderation_status"},
					).AddRow("pending"),
				)

			mock.ExpectExec("UPDATE profile_media").
				WithArgs(
					uint(30),
					tt.status,
					decision.Provider,
					decision.Reason,
					nil,
					tt.reviewer,
				).
				WillReturnResult(sqlmock.NewResult(0, 1))

			event := mock.ExpectExec(
				"INSERT INTO profile_media_moderation_events",
			).WithArgs(
				uint(30),
				ModerationPending,
				tt.status,
				decision.Provider,
				decision.Reason,
				nil,
				tt.reviewer,
			)

			if tt.failure == "event" {
				event.WillReturnError(databaseErr)
			} else {
				event.WillReturnResult(
					sqlmock.NewResult(1, 1),
				)

				if tt.reviewer != nil {
					action := "media.approve"

					if tt.status == ModerationRejected {
						action = "media.reject"
					}

					audit := mock.ExpectExec(
						"INSERT INTO admin_audit_logs",
					).WithArgs(
						reviewerID,
						action,
						"profile_media",
						uint(30),
						decision.Reason,
						`{"moderation_status":"pending"}`,
						`{"moderation_status":"`+
							string(tt.status)+`"}`,
					)

					if tt.failure == "audit" {
						audit.WillReturnError(databaseErr)
					} else {
						audit.WillReturnResult(
							sqlmock.NewResult(1, 1),
						)
					}
				}
			}

			if tt.failure != "event" && tt.failure != "audit" {
				lookup := mock.ExpectQuery(
					`SELECT p[.]user_id FROM passport_portfolio_media m JOIN passport_portfolio_projects p ON p[.]id = m[.]project_id WHERE m[.]media_id = [$]1`,
				).WithArgs(uint(30))

				if tt.failure == "xp" {
					lookup.WillReturnError(databaseErr)
				} else {
					lookup.WillReturnRows(
						sqlmock.NewRows([]string{"user_id"}),
					)
				}
			}

			switch tt.failure {
			case "event", "audit", "xp":
				mock.ExpectRollback()
			case "commit":
				mock.ExpectCommit().
					WillReturnError(databaseErr)
			default:
				mock.ExpectCommit()
			}

			err = repo.ApplyModerationDecision(
				context.Background(),
				30,
				ModerationPending,
				decision,
				tt.reviewer,
			)

			if tt.failure != "" {
				if !errors.Is(err, databaseErr) {
					t.Fatalf(
						"expected database error, got %v",
						err,
					)
				}
			} else if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}
