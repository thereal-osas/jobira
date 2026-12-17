package chat

import (
	"context"
	"errors"
	"sync"
	"time"
	"unicode/utf8"
)

var errDailyTranslationCap = errors.New("daily translation limit reached")

// DailyCapProvider stops paid translation once a day's character allowance is
// spent. Messages still arrive, just untranslated, until midnight UTC.
type DailyCapProvider struct {
	next  TranslationProvider
	limit int
	now   func() time.Time

	mu   sync.Mutex
	day  string
	used int
}

var _ TranslationProvider = (*DailyCapProvider)(nil)

func NewDailyCapProvider(next TranslationProvider, limit int) *DailyCapProvider {
	return &DailyCapProvider{next: next, limit: limit, now: time.Now}
}

func (p *DailyCapProvider) Name() string { return p.next.Name() }

func (p *DailyCapProvider) Translate(ctx context.Context, content, targetLanguage string) (string, error) {
	if !p.spend(utf8.RuneCountInString(content)) {
		return "", errDailyTranslationCap
	}

	return p.next.Translate(ctx, content, targetLanguage)
}

func (p *DailyCapProvider) spend(characters int) bool {
	p.mu.Lock()
	defer p.mu.Unlock()

	if day := p.now().UTC().Format(time.DateOnly); day != p.day {
		p.day, p.used = day, 0
	}

	if p.used+characters > p.limit {
		return false
	}

	p.used += characters
	return true
}
