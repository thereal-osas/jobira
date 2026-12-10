package jobs

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestService_List_PageDefaultsAndClamp(t *testing.T) {
	var got Page

	repo := &MockRepository{
		ListFunc: func(ctx context.Context, page Page) ([]Job, error) {
			got = page
			return []Job{}, nil
		},
	}
	service := NewService(repo, nil, nil)

	if _, err := service.List(context.Background(), Page{}); err != nil || got.Limit != DefaultPageLimit {
		t.Fatalf("expected default limit, got %+v (%v)", got, err)
	}

	if _, err := service.List(context.Background(), Page{Limit: 5000, Offset: 20}); err != nil || got.Limit != MaxPageLimit || got.Offset != 20 {
		t.Fatalf("expected clamped limit, got %+v (%v)", got, err)
	}

	if _, err := service.List(context.Background(), Page{Offset: -1}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput for negative offset, got %v", err)
	}
}

func TestHandler_List_Paging(t *testing.T) {
	var got Page

	repo := &MockRepository{
		ListFunc: func(ctx context.Context, page Page) ([]Job, error) {
			got = page
			return []Job{}, nil
		},
	}
	handler := NewHandler(NewService(repo, nil, nil))

	rec := httptest.NewRecorder()
	handler.List(rec, httptest.NewRequest(http.MethodGet, "/jobs?limit=10&offset=30", nil))

	if rec.Code != http.StatusOK || got.Limit != 10 || got.Offset != 30 {
		t.Fatalf("expected limit 10 offset 30, got %d %+v", rec.Code, got)
	}

	for _, query := range []string{"?limit=abc", "?offset=-5"} {
		rec := httptest.NewRecorder()
		handler.List(rec, httptest.NewRequest(http.MethodGet, "/jobs"+query, nil))

		if rec.Code != http.StatusBadRequest {
			t.Fatalf("expected 400 for %s, got %d", query, rec.Code)
		}
	}
}
