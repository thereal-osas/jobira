package jobs

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestPublicJobHidesTheAddress(t *testing.T) {
	lat, lng := 53.480759, -2.242631
	original := Job{ID: 1, Location: "Flat 2, 10 High Street, M1 1AE", Latitude: &lat, Longitude: &lng}

	body, err := json.Marshal(publicJobs([]Job{original}))
	if err != nil {
		t.Fatal(err)
	}

	for _, secret := range []string{"High Street", "1AE", "53.480759", "2.242631"} {
		if strings.Contains(string(body), secret) {
			t.Errorf("public job shows %q: %s", secret, body)
		}
	}

	if original.Location != "Flat 2, 10 High Street, M1 1AE" || *original.Latitude != 53.480759 {
		t.Fatal("the original job was changed")
	}
}

type publicReader struct{ MockRepository }

func (publicReader) GetPublicByID(_ context.Context, id uint) (*Job, error) {
	return &Job{ID: id, Title: "Clean", Location: "Flat 2, 10 High Street, M1 1AE"}, nil
}

func TestOpeningOneJobHidesTheAddress(t *testing.T) {
	rec := httptest.NewRecorder()
	NewHandler(NewService(&publicReader{}, nil, nil)).
		GetPublicByID(rec, requestWithURLParam(http.MethodGet, "/jobs/12", "", "id", "12"))

	body := rec.Body.String()
	if rec.Code != http.StatusOK || strings.Contains(body, "High Street") || !strings.Contains(body, `"location":"M1"`) {
		t.Fatalf("got %d: %s", rec.Code, body)
	}
}
