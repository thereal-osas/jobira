package adminaudit

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestRecord(t *testing.T) {
	databaseErr := errors.New("audit insert failed")

	tests := []struct {
		name        string
		change      func(*Entry)
		invalid     bool
		insertError bool
	}{
		{"success", nil, false, false},
		{"missing_actor", func(e *Entry) {
			e.AdminUserID = 0
		}, true, false},
		{"missing_target", func(e *Entry) {
			e.TargetID = 0
		}, true, false},
		{"missing_action", func(e *Entry) {
			e.Action = " "
		}, true, false},
		{"missing_target_type", func(e *Entry) {
			e.TargetType = " "
		}, true, false},
		{"reason_too_long", func(e *Entry) {
			e.Reason = strings.Repeat("x", 2001)
		}, true, false},
		{"empty_states", func(e *Entry) {
			e.PreviousState = nil
			e.NewState = nil
		}, false, false},
		{"insert_failure", nil, false, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()

			entry := Entry{
				AdminUserID: 1,
				Action:      "user.suspend",
				TargetType:  "user",
				TargetID:    10,
				Reason:      "Repeated no-shows",
				PreviousState: map[string]string{
					"account_status": "active",
				},
				NewState: map[string]string{
					"account_status": "suspended",
				},
			}

			if tt.change != nil {
				tt.change(&entry)
			}

			mock.ExpectBegin()

			tx, err := db.Begin()
			if err != nil {
				t.Fatal(err)
			}

			if !tt.invalid {
				previous := `{"account_status":"active"}`
				next := `{"account_status":"suspended"}`

				if tt.name == "empty_states" {
					previous = "{}"
					next = "{}"
				}

				expectation := mock.ExpectExec(
					"INSERT INTO admin_audit_logs",
				).WithArgs(
					entry.AdminUserID,
					entry.Action,
					entry.TargetType,
					entry.TargetID,
					entry.Reason,
					previous,
					next,
				)

				if tt.insertError {
					expectation.WillReturnError(databaseErr)
				} else {
					expectation.WillReturnResult(
						sqlmock.NewResult(1, 1),
					)
				}
			}

			err = Record(context.Background(), tx, entry)

			switch {
			case tt.invalid:
				if !errors.Is(err, ErrInvalidEntry) {
					t.Fatalf("expected invalid entry, got %v", err)
				}
			case tt.insertError:
				if !errors.Is(err, databaseErr) {
					t.Fatalf("expected database error, got %v", err)
				}
			default:
				if err != nil {
					t.Fatal(err)
				}
			}

			if tt.invalid || tt.insertError {
				mock.ExpectRollback()
				if err := tx.Rollback(); err != nil {
					t.Fatal(err)
				}
			} else {
				mock.ExpectCommit()
				if err := tx.Commit(); err != nil {
					t.Fatal(err)
				}
			}

			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}
