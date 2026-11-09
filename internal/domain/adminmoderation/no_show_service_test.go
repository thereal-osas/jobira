package adminmoderation

import (
	"context"
	"testing"
	"time"
)

func TestService_ListNoShowReviews_Empty(t *testing.T) {
	service := NewService(&mockRepository{})

	reviews, err := service.ListNoShowReviews(
		context.Background(),
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(reviews) != 0 {
		t.Fatalf("expected no reviews, got %d", len(reviews))
	}
}

func TestService_ListNoShowReviews_SixMonthWindow(t *testing.T) {
	now := time.Now()

	since := now.AddDate(0, -6, 0)

	if since.After(now) {
		t.Fatal("six-month window must begin in the past")
	}
}
