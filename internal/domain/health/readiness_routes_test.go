package health

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/go-chi/chi/v5"
)

func TestReadinessHTTPRoutes(t *testing.T) {
	db, mock, err := sqlmock.New(
		sqlmock.MonitorPingsOption(true),
	)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	router := chi.NewRouter()

	RegisterRoutes(router, NewHandler())
	RegisterReadinessRoutes(router, NewReadinessHandler(db))

	cases := []struct {
		name          string
		method        string
		path          string
		databaseCheck bool
		dirty         bool
		want          int
	}{
		{
			name:   "public_liveness",
			method: http.MethodGet,
			path:   "/health",
			want:   http.StatusOK,
		},
		{
			name:          "public_readiness",
			method:        http.MethodGet,
			path:          "/ready",
			databaseCheck: true,
			want:          http.StatusOK,
		},
		{
			name:          "unavailable_readiness",
			method:        http.MethodGet,
			path:          "/ready",
			databaseCheck: true,
			dirty:         true,
			want:          http.StatusServiceUnavailable,
		},
		{
			name:   "liveness_remains_available",
			method: http.MethodGet,
			path:   "/health",
			want:   http.StatusOK,
		},
		{
			name:   "readiness_rejects_post",
			method: http.MethodPost,
			path:   "/ready",
			want:   http.StatusMethodNotAllowed,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if tc.databaseCheck {
				mock.ExpectPing()
				mock.ExpectQuery(
					`SELECT version, dirty FROM public[.]schema_migrations`,
				).WillReturnRows(
					sqlmock.NewRows([]string{"version", "dirty"}).
						AddRow(expectedMigrationVersion, tc.dirty),
				)
			}

			recorder := httptest.NewRecorder()
			request := httptest.NewRequest(tc.method, tc.path, nil)

			router.ServeHTTP(recorder, request)

			if recorder.Code != tc.want {
				t.Fatalf(
					"%s %s returned %d, want %d",
					tc.method, tc.path, recorder.Code, tc.want,
				)
			}

			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}
