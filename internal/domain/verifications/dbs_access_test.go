package verifications

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestDBSAccessSummary(t *testing.T) {
	cases := []struct {
		name     string
		allowed  bool
		approved bool
	}{
		{"authorized_verified", true, true},
		{"authorized_unverified", true, false},
		{"unrelated_client_denied", false, false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()

			repo := NewSQLRepository(db)

			mock.ExpectBegin()

			mock.ExpectQuery("SELECT EXISTS").
				WithArgs(uint(20), uint(10), uint(30)).
				WillReturnRows(
					sqlmock.NewRows([]string{"allowed"}).
						AddRow(tc.allowed),
				)

			if !tc.allowed {
				mock.ExpectRollback()
			} else {
				query := mock.ExpectQuery("SELECT\\s+v.reviewed_at").
					WithArgs(uint(30))

				if tc.approved {
					query.WillReturnRows(
						sqlmock.NewRows([]string{
							"reviewed_at", "expires_at",
						}).AddRow(time.Now().UTC(), nil),
					)
				} else {
					query.WillReturnError(sql.ErrNoRows)
				}

				mock.ExpectCommit()
			}

			result, err := repo.GetJobDBSSummary(
				context.Background(), 10, 20, 30,
			)

			if !tc.allowed {
				if !errors.Is(err, ErrForbidden) || result != nil {
					t.Fatalf("unauthorized result: %v %v", result, err)
				}
			} else {
				if err != nil || result == nil ||
					result.Verified != tc.approved {
					t.Fatalf("unexpected summary: %v %v", result, err)
				}
			}

			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}

	t.Run("invalid_ids", func(t *testing.T) {
		repo := NewSQLRepository(nil)

		_, err := repo.GetJobDBSSummary(
			context.Background(), 0, 20, 30,
		)

		if !errors.Is(err, ErrInvalidInput) {
			t.Fatal(err)
		}
	})

	t.Run("no_sensitive_fields", func(t *testing.T) {
		data, err := json.Marshal(DBSAccessSummary{
			CleanerID: 30,
			JobID:     20,
			Verified:  true,
		})

		if err != nil {
			t.Fatal(err)
		}

		for _, field := range []string{
			"document_url",
			"object_key",
			"version_id",
			"admin_notes",
			"evidence_reference",
			"reviewed_by",
		} {
			if strings.Contains(string(data), field) {
				t.Fatalf("sensitive field exposed: %s", field)
			}
		}
	})
}
