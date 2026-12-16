package health

import (
	"database/sql"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestDatabaseReadiness(t *testing.T) {
	cases := []struct {
		name       string
		pingError  bool
		queryError bool
		noRows     bool
		timeout    bool
		version    int
		dirty      bool
		want       int
	}{
		{name: "ready", version: 84, want: 200},
		{name: "database_unavailable", pingError: true, want: 503},
		{name: "migration_query_failure", queryError: true, want: 503},
		{name: "missing_migration", noRows: true, want: 503},
		{name: "dirty_migration", version: 84, dirty: true, want: 503},
		{name: "older_migration", version: 83, want: 503},
		{name: "newer_migration", version: 85, want: 503},
		{name: "database_timeout", timeout: true, want: 503},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			db, mock, err := sqlmock.New(
				sqlmock.MonitorPingsOption(true),
			)
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()

			h := NewReadinessHandler(db)

			switch {
			case tc.pingError:
				mock.ExpectPing().WillReturnError(
					errors.New("private database failure"),
				)
			case tc.timeout:
				h.timeout = 20 * time.Millisecond
				mock.ExpectPing().WillDelayFor(
					200 * time.Millisecond,
				)
			default:
				mock.ExpectPing()

				query := mock.ExpectQuery(
					`SELECT version, dirty FROM public[.]schema_migrations`,
				)

				switch {
				case tc.queryError:
					query.WillReturnError(
						errors.New("private migration failure"),
					)
				case tc.noRows:
					query.WillReturnRows(
						sqlmock.NewRows([]string{"version", "dirty"}),
					)
				default:
					query.WillReturnRows(
						sqlmock.NewRows([]string{"version", "dirty"}).
							AddRow(tc.version, tc.dirty),
					)
				}
			}

			recorder := httptest.NewRecorder()
			request := httptest.NewRequest(http.MethodGet, "/ready", nil)

			h.Ready(recorder, request)

			if recorder.Code != tc.want {
				t.Fatalf("status = %d, want %d", recorder.Code, tc.want)
			}

			body := recorder.Body.String()

			if strings.Contains(body, "private") ||
				strings.Contains(body, "schema_migrations") {
				t.Fatal("internal database information exposed")
			}

			if tc.want == 503 && !strings.Contains(body, "unavailable") {
				t.Fatal("missing unavailable status")
			}

			if tc.want == 200 && !strings.Contains(body, "ok") {
				t.Fatal("missing ready status")
			}

			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestDatabaseReadinessMissingConnection(t *testing.T) {
	var db *sql.DB

	h := NewReadinessHandler(db)

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/ready", nil)

	h.Ready(recorder, request)

	if recorder.Code != http.StatusServiceUnavailable {
		t.Fatalf("unexpected status: %d", recorder.Code)
	}
}

func TestLivenessRemainsIndependent(t *testing.T) {
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/health", nil)

	NewHandler().HealthCheck(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("unexpected liveness status: %d", recorder.Code)
	}
}
