package chat

import (
	"context"
	"errors"
	"testing"
	"time"
)

type countingProvider struct{ calls int }

func (p *countingProvider) Name() string { return "test" }
func (p *countingProvider) Translate(context.Context, string, string) (string, error) {
	p.calls++
	return "ok", nil
}

func TestDailyCapProvider(t *testing.T) {
	next := &countingProvider{}
	capped := NewDailyCapProvider(next, 10)
	now := time.Date(2026, 12, 17, 23, 0, 0, 0, time.UTC)
	capped.now = func() time.Time { return now }

	if _, err := capped.Translate(context.Background(), "12345678", "fr"); err != nil {
		t.Fatal(err)
	}
	if _, err := capped.Translate(context.Background(), "123", "fr"); !errors.Is(err, errDailyTranslationCap) || next.calls != 1 {
		t.Fatalf("expected the cap to stop the paid call: %v, calls %d", err, next.calls)
	}

	now = now.Add(2 * time.Hour)
	if _, err := capped.Translate(context.Background(), "123", "fr"); err != nil {
		t.Fatalf("expected a fresh allowance the next day: %v", err)
	}
}
