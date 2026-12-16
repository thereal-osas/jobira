package adminaccess

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestOperationalQueryAcceptance(t *testing.T) {
	queries := []struct {
		name     string
		query    string
		required string
	}{
		{"users", operationalUsersSQL, "account_status"},
		{"jobs", operationalJobsSQL, "job_type"},
		{"applications", operationalApplicationsSQL, "cleaner_name"},
		{"bookings", operationalBookingsSQL, "cleaner_id"},
		{"reports", operationalReportsSQL, "report_type"},
		{"analytics", operationalAnalyticsSQL, "registered_users"},
	}

	forbidden := []string{
		"password_hash",
		"stripe",
		"revenue",
		"payment_amount",
		"billing_customer",
		"identity_document",
		"document_url",
		"proposed_rate",
		"budget",
		"refund",
		"SELECT *",
		"to_jsonb(",
	}

	for _, tc := range queries {
		t.Run(tc.name, func(t *testing.T) {
			query := strings.ToLower(tc.query)

			if !strings.Contains(query, tc.required) {
				t.Fatal("required operational field missing")
			}

			for _, field := range forbidden {
				if strings.Contains(
					query, strings.ToLower(field),
				) {
					t.Fatalf("forbidden query field: %s", field)
				}
			}
		})
	}
}

func TestOperationalPaginationAcceptance(t *testing.T) {
	cases := []struct {
		name   string
		query  string
		limit  int
		offset int
		valid  bool
	}{
		{"defaults", "", 50, 0, true},
		{"minimum", "?limit=1", 1, 0, true},
		{"maximum", "?limit=100&offset=50", 100, 50, true},
		{"excessive_limit", "?limit=101", 0, 0, false},
		{"negative_offset", "?offset=-1", 0, 0, false},
		{"invalid_limit", "?limit=invalid", 0, 0, false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(
				"GET", "/admin/operations/users"+tc.query, nil,
			)

			limit, offset, valid := operationsPagination(req)

			if limit != tc.limit ||
				offset != tc.offset ||
				valid != tc.valid {
				t.Fatal("unexpected pagination result")
			}
		})
	}
}
