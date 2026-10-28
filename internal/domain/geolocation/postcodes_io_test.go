package geolocation

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func newTestPostcodesResolver(
	t *testing.T,
	handler http.HandlerFunc,
) *PostcodesIOResolver {
	t.Helper()

	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	resolver := NewPostcodesIOResolver(&http.Client{
		Timeout: 2 * time.Second,
	})
	resolver.baseURL = server.URL

	return resolver
}

func TestPostcodesIOResolver_ResolveSuccess(t *testing.T) {
	tests := []struct {
		name      string
		country   string
		postcode  string
		expected  string
		latitude  float64
		longitude float64
		district  string
	}{
		{
			name:      "Manchester",
			country:   "GB",
			postcode:  "m1 1ae",
			expected:  "M1 1AE",
			latitude:  53.4808,
			longitude: -2.2426,
			district:  "Manchester",
		},
		{
			name:      "London",
			country:   "UK",
			postcode:  "e14 5ab",
			expected:  "E14 5AB",
			latitude:  51.5074,
			longitude: -0.0194,
			district:  "Tower Hamlets",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resolver := newTestPostcodesResolver(
				t,
				func(w http.ResponseWriter, r *http.Request) {
					if r.Method != http.MethodGet {
						t.Errorf("expected GET, got %s", r.Method)
					}

					if !strings.HasPrefix(r.URL.Path, "/postcodes/") {
						t.Errorf("unexpected path: %s", r.URL.Path)
					}

					w.Header().Set("Content-Type", "application/json")

					fmt.Fprintf(
						w,
						`{
							"status": 200,
							"result": {
								"postcode": %q,
								"latitude": %f,
								"longitude": %f,
								"admin_district": %q
							}
						}`,
						tt.expected,
						tt.latitude,
						tt.longitude,
						tt.district,
					)
				},
			)

			location, err := resolver.Resolve(
				context.Background(),
				tt.country,
				tt.postcode,
			)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			if location.CountryCode != "GB" {
				t.Errorf("expected GB, got %s", location.CountryCode)
			}

			if location.PostalCode != tt.expected {
				t.Errorf(
					"expected postcode %s, got %s",
					tt.expected,
					location.PostalCode,
				)
			}

			if location.City != tt.district {
				t.Errorf(
					"expected district %s, got %s",
					tt.district,
					location.City,
				)
			}

			if location.Coordinates.Latitude != tt.latitude {
				t.Errorf("unexpected latitude")
			}

			if location.Coordinates.Longitude != tt.longitude {
				t.Errorf("unexpected longitude")
			}
		})
	}
}

func TestPostcodesIOResolver_NotFound(t *testing.T) {
	resolver := newTestPostcodesResolver(
		t,
		func(w http.ResponseWriter, r *http.Request) {
			http.Error(w, "not found", http.StatusNotFound)
		},
	)

	_, err := resolver.Resolve(
		context.Background(),
		"GB",
		"ZZ99 9ZZ",
	)

	if !errors.Is(err, ErrLocationNotFound) {
		t.Fatalf("expected ErrLocationNotFound, got %v", err)
	}
}

func TestPostcodesIOResolver_UnsupportedCountry(t *testing.T) {
	resolver := newTestPostcodesResolver(
		t,
		func(w http.ResponseWriter, r *http.Request) {
			t.Error("HTTP request should not be made")
		},
	)

	_, err := resolver.Resolve(
		context.Background(),
		"FR",
		"75015",
	)

	if !errors.Is(err, ErrUnsupportedCountry) {
		t.Fatalf("expected ErrUnsupportedCountry, got %v", err)
	}
}

func TestPostcodesIOResolver_EmptyPostcode(t *testing.T) {
	resolver := newTestPostcodesResolver(
		t,
		func(w http.ResponseWriter, r *http.Request) {
			t.Error("HTTP request should not be made")
		},
	)

	_, err := resolver.Resolve(
		context.Background(),
		"GB",
		"",
	)

	if !errors.Is(err, ErrInvalidPostalCode) {
		t.Fatalf("expected ErrInvalidPostalCode, got %v", err)
	}
}

func TestPostcodesIOResolver_InvalidCoordinates(t *testing.T) {
	resolver := newTestPostcodesResolver(
		t,
		func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprint(w, `{
				"status": 200,
				"result": {
					"postcode": "M1 1AE",
					"latitude": 200,
					"longitude": -2.24
				}
			}`)
		},
	)

	_, err := resolver.Resolve(
		context.Background(),
		"GB",
		"M1 1AE",
	)

	if !errors.Is(err, ErrInvalidCoordinates) {
		t.Fatalf("expected ErrInvalidCoordinates, got %v", err)
	}
}

func TestPostcodesIOResolver_MissingCoordinates(t *testing.T) {
	resolver := newTestPostcodesResolver(
		t,
		func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprint(w, `{
				"status": 200,
				"result": {
					"postcode": "M1 1AE",
					"latitude": null,
					"longitude": null
				}
			}`)
		},
	)

	_, err := resolver.Resolve(
		context.Background(),
		"GB",
		"M1 1AE",
	)

	if !errors.Is(err, ErrLocationNotFound) {
		t.Fatalf("expected ErrLocationNotFound, got %v", err)
	}
}

func TestPostcodesIOResolver_ServerError(t *testing.T) {
	resolver := newTestPostcodesResolver(
		t,
		func(w http.ResponseWriter, r *http.Request) {
			http.Error(
				w,
				"service unavailable",
				http.StatusServiceUnavailable,
			)
		},
	)

	_, err := resolver.Resolve(
		context.Background(),
		"GB",
		"M1 1AE",
	)

	if err == nil {
		t.Fatal("expected an error")
	}

	if !strings.Contains(err.Error(), "503") {
		t.Fatalf("expected HTTP 503 error, got %v", err)
	}
}

func TestPostcodesIOResolver_InvalidJSON(t *testing.T) {
	resolver := newTestPostcodesResolver(
		t,
		func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprint(w, `{invalid-json`)
		},
	)

	_, err := resolver.Resolve(
		context.Background(),
		"GB",
		"M1 1AE",
	)

	if err == nil {
		t.Fatal("expected JSON decoding error")
	}
}

func TestPostcodesIOResolver_ContextCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	resolver := newTestPostcodesResolver(
		t,
		func(w http.ResponseWriter, r *http.Request) {
			t.Error("HTTP request should not be made")
		},
	)

	_, err := resolver.Resolve(ctx, "GB", "M1 1AE")

	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}
}

func TestPostcodesIOResolver_OutwardCodes(t *testing.T) {
	tests := []struct {
		name      string
		input     string
		expected  string
		latitude  float64
		longitude float64
	}{
		{
			name:      "Manchester M1",
			input:     "m1",
			expected:  "M1",
			latitude:  53.4808,
			longitude: -2.2426,
		},
		{
			name:      "London E14",
			input:     "e14",
			expected:  "E14",
			latitude:  51.5074,
			longitude: -0.0194,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resolver := newTestPostcodesResolver(
				t,
				func(w http.ResponseWriter, r *http.Request) {
					expectedPath := "/outcodes/" + tt.expected

					if r.URL.Path != expectedPath {
						t.Errorf(
							"expected path %s, got %s",
							expectedPath,
							r.URL.Path,
						)
					}

					w.Header().Set("Content-Type", "application/json")

					fmt.Fprintf(
						w,
						`{
							"status": 200,
							"result": {
								"outcode": %q,
								"latitude": %f,
								"longitude": %f
							}
						}`,
						tt.expected,
						tt.latitude,
						tt.longitude,
					)
				},
			)

			location, err := resolver.Resolve(
				context.Background(),
				"GB",
				tt.input,
			)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			if location.PostalCode != tt.expected {
				t.Errorf(
					"expected %s, got %s",
					tt.expected,
					location.PostalCode,
				)
			}

			if location.Coordinates.Latitude != tt.latitude {
				t.Errorf("unexpected latitude")
			}

			if location.Coordinates.Longitude != tt.longitude {
				t.Errorf("unexpected longitude")
			}
		})
	}
}
