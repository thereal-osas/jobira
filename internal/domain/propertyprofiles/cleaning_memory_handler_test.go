package propertyprofiles

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
)

func TestCleaningMemoryAPIAcceptance(t *testing.T) {
	router := chi.NewRouter()

	RegisterCleaningMemoryRoutes(
		router,
		NewCleaningMemoryHandler(nil),
		func(next http.Handler) http.Handler {
			return next
		},
	)

	request := func(method, path, body string) *httptest.ResponseRecorder {
		recorder := httptest.NewRecorder()

		router.ServeHTTP(
			recorder,
			httptest.NewRequest(
				method, path, strings.NewReader(body),
			),
		)

		return recorder
	}

	base := "/household-cleaning-memory/10"

	t.Run("01_memory_authentication", func(t *testing.T) {
		result := request(http.MethodGet, base+"/", "")

		if result.Code != 401 {
			t.Fatalf("Expected 401, got %d", result.Code)
		}
	})

	t.Run("02_update_authentication", func(t *testing.T) {
		result := request(
			http.MethodPut,
			base+"/preferences",
			`{"cleaning_instructions":"Kitchen first"}`,
		)

		if result.Code != 401 {
			t.Fatalf("Expected 401, got %d", result.Code)
		}
	})

	t.Run("03_history_authentication", func(t *testing.T) {
		result := request(http.MethodGet, base+"/history", "")

		if result.Code != 401 {
			t.Fatalf("Expected 401, got %d", result.Code)
		}
	})

	t.Run("04_repeat_authentication", func(t *testing.T) {
		result := request(http.MethodGet, base+"/repeat/101", "")

		if result.Code != 401 {
			t.Fatalf("Expected 401, got %d", result.Code)
		}
	})

	t.Run("05_private_cache_policy", func(t *testing.T) {
		for _, item := range []struct {
			method string
			path   string
		}{
			{http.MethodGet, "/"},
			{http.MethodPut, "/preferences"},
			{http.MethodGet, "/history"},
			{http.MethodGet, "/repeat/101"},
		} {
			result := request(item.method, base+item.path, "")

			if result.Header().Get("Cache-Control") != "no-store" {
				t.Fatalf("Missing cache protection: %s", item.path)
			}
		}
	})

	t.Run("06_identifier_validation", func(t *testing.T) {
		for _, value := range []string{
			"", "0", "-1", "abc", "18446744073709551616",
		} {
			if _, err := cleaningMemoryID(value); !errors.Is(err, ErrInvalidInput) {
				t.Fatalf("Invalid identifier accepted: %s", value)
			}
		}

		if id, err := cleaningMemoryID("101"); err != nil || id != 101 {
			t.Fatalf("Valid identifier rejected: %d %v", id, err)
		}
	})

	decode := func(body string) (CleaningPreferenceRequest, error) {
		recorder := httptest.NewRecorder()

		return decodeCleaningPreferences(
			recorder,
			httptest.NewRequest(
				http.MethodPut,
				base+"/preferences",
				strings.NewReader(body),
			),
		)
	}

	t.Run("07_preference_update_and_explicit_clear", func(t *testing.T) {
		for _, item := range []struct {
			body     string
			expected string
		}{
			{`{"cleaning_instructions":" Kitchen first "}`, "Kitchen first"},
			{`{"cleaning_instructions":""}`, ""},
		} {
			result, err := decode(item.body)

			if err != nil || result.CleaningInstructions != item.expected {
				t.Fatalf("Incorrect update: %+v %v", result, err)
			}
		}
	})

	t.Run("08_invalid_and_missing_preference_payloads", func(t *testing.T) {
		for _, body := range []string{
			`{}`,
			`null`,
			`{"cleaning_instructions":null}`,
			`{"cleaning_instructions":12}`,
			`{"access_instructions":"Private code"}`,
			`{"cleaning_instructions":"Kitchen","owner_id":2}`,
			`{"cleaning_instructions":"Kitchen"} {}`,
			`{"cleaning_instructions":`,
		} {
			if _, err := decode(body); !errors.Is(err, ErrInvalidInput) {
				t.Fatalf("Invalid payload accepted: %s", body)
			}
		}
	})

	t.Run("09_request_size_and_preference_limits", func(t *testing.T) {
		for _, size := range []int{4001, 70000} {
			body := `{"cleaning_instructions":"` +
				strings.Repeat("x", size) + `"}`

			if _, err := decode(body); !errors.Is(err, ErrInvalidInput) {
				t.Fatalf("Oversized request accepted: %d", size)
			}
		}
	})

	t.Run("10_error_privacy_and_read_only_history", func(t *testing.T) {
		for _, item := range []struct {
			err  error
			code int
		}{
			{ErrInvalidInput, 400},
			{ErrPropertyNotFound, 404},
			{errors.New("private database diagnostic"), 500},
		} {
			recorder := httptest.NewRecorder()

			cleaningMemoryError(recorder, item.err)

			if recorder.Code != item.code ||
				strings.Contains(
					recorder.Body.String(),
					"private database diagnostic",
				) {
				t.Fatalf("Incorrect error response: %d", recorder.Code)
			}
		}

		for _, path := range []string{"/history", "/repeat/101"} {
			result := request(http.MethodPost, base+path, "")

			if result.Code != 405 {
				t.Fatalf("Unexpected mutation route: %s %d", path, result.Code)
			}
		}
	})
}
