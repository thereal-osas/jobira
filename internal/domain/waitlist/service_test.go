package waitlist

import (
	"context"
	"errors"
	"strings"
	"testing"

	emaildomain "github.com/rodrigueghenda/jobira/internal/domain/email"
)

type mockRepository struct {
	signups   []Signup
	createErr error
}

func (m *mockRepository) Create(ctx context.Context, signup *Signup) error {
	if m.createErr != nil {
		err := m.createErr
		m.createErr = nil
		return err
	}

	for _, existing := range m.signups {
		if strings.EqualFold(existing.Email, signup.Email) {
			return ErrAlreadyJoined
		}
	}

	signup.ID = uint(len(m.signups) + 1)
	m.signups = append(m.signups, *signup)

	return nil
}

func (m *mockRepository) find(match func(Signup) bool) (*Signup, error) {
	for i := range m.signups {
		if match(m.signups[i]) {
			signup := m.signups[i]
			return &signup, nil
		}
	}

	return nil, ErrNotFound
}

func (m *mockRepository) GetByEmail(ctx context.Context, email string) (*Signup, error) {
	return m.find(func(s Signup) bool { return strings.EqualFold(s.Email, email) })
}

func (m *mockRepository) GetByReferralCode(ctx context.Context, code string) (*Signup, error) {
	return m.find(func(s Signup) bool { return s.ReferralCode == code })
}

func (m *mockRepository) GetStatus(ctx context.Context, signupID uint) (*Status, error) {
	signup, err := m.find(func(s Signup) bool { return s.ID == signupID })
	if err != nil {
		return nil, err
	}

	referrals := 0
	for _, s := range m.signups {
		if s.ReferredByID != nil && *s.ReferredByID == signupID {
			referrals++
		}
	}

	return &Status{
		ReferralCode:  signup.ReferralCode,
		Role:          signup.Role,
		Service:       signup.Service,
		Position:      int(signupID),
		Total:         len(m.signups),
		ReferralCount: referrals,
	}, nil
}

func (m *mockRepository) List(ctx context.Context, filters ListFilters) ([]Signup, int, error) {
	return m.signups, len(m.signups), nil
}

func (m *mockRepository) ListAll(ctx context.Context) ([]Signup, error) {
	return m.signups, nil
}

func (m *mockRepository) GetStats(ctx context.Context) (*Stats, error) {
	return &Stats{Total: len(m.signups), TopAreas: []AreaCount{}}, nil
}

func (m *mockRepository) Remove(ctx context.Context, signupID, adminID uint) error {
	for i, s := range m.signups {
		if s.ID == signupID {
			m.signups = append(m.signups[:i], m.signups[i+1:]...)
			return nil
		}
	}

	return ErrNotFound
}

func (m *mockRepository) StopMarketing(ctx context.Context, signupID, adminID uint) error {
	for i := range m.signups {
		if m.signups[i].ID == signupID {
			m.signups[i].MarketingConsent = false
			return nil
		}
	}

	return ErrNotFound
}

type mockEmail struct {
	sent []emaildomain.EmailMessage
}

func (m *mockEmail) Send(ctx context.Context, message emaildomain.EmailMessage) error {
	m.sent = append(m.sent, message)
	return nil
}

func newTestService(repo *mockRepository, email *mockEmail) *Service {
	service := NewService(repo, email, "https://jobira.test/")
	service.sendAsync = func(fn func()) { fn() }

	return service
}

func TestNormalisePostcodeArea(t *testing.T) {
	tests := map[string]string{
		"":           "",
		"m1 1ae":     "M1",
		"SW1A1AA":    "SW1A",
		" ec1v  9hx": "EC1V",
		"b33":        "B33",
	}

	for input, want := range tests {
		got, err := NormalisePostcodeArea(input)
		if err != nil || got != want {
			t.Fatalf("NormalisePostcodeArea(%q) = %q, %v; want %q", input, got, err, want)
		}
	}

	for _, input := range []string{"Manchester", "12345", "M1 1A"} {
		if _, err := NormalisePostcodeArea(input); !errors.Is(err, ErrInvalidPostcode) {
			t.Fatalf("NormalisePostcodeArea(%q) error = %v; want ErrInvalidPostcode", input, err)
		}
	}
}

func TestService_Join_Validation(t *testing.T) {
	service := newTestService(&mockRepository{}, &mockEmail{})

	tests := []struct {
		name string
		req  JoinRequest
		want error
	}{
		{name: "missing email", req: JoinRequest{Role: "client"}, want: ErrInvalidEmail},
		{name: "bad email", req: JoinRequest{Email: "not-an-email", Role: "client"}, want: ErrInvalidEmail},
		{name: "display-name email", req: JoinRequest{Email: "Ann <ann@example.com>", Role: "client"}, want: ErrInvalidEmail},
		{name: "admin role", req: JoinRequest{Email: "a@example.com", Role: "admin"}, want: ErrInvalidRole},
		{name: "bad postcode", req: JoinRequest{Email: "a@example.com", Role: "client", Postcode: "London"}, want: ErrInvalidPostcode},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := service.Join(context.Background(), tt.req); !errors.Is(err, tt.want) {
				t.Fatalf("expected %v, got %v", tt.want, err)
			}
		})
	}
}

func TestService_Join_NewSignup(t *testing.T) {
	repo := &mockRepository{}
	email := &mockEmail{}
	service := newTestService(repo, email)

	status, err := service.Join(context.Background(), JoinRequest{
		Email:    " Ann@Example.com ",
		FullName: "Ann Smith",
		Role:     "Cleaner",
		Service:  "  Housekeeping ",
		Postcode: "m1 1ae",
		Source:   "Facebook",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if status.AlreadyJoined || status.Position != 1 || len(status.ReferralCode) != referralCodeLength {
		t.Fatalf("unexpected status: %+v", status)
	}

	saved := repo.signups[0]
	if saved.Email != "ann@example.com" || saved.Role != "cleaner" || saved.Service != "housekeeping" || saved.Postcode != "M1" || saved.Source != "facebook" {
		t.Fatalf("signup not normalised: %+v", saved)
	}

	if len(email.sent) != 1 {
		t.Fatalf("expected one welcome email, got %d", len(email.sent))
	}

	body := email.sent[0].Body
	if !strings.Contains(body, "Hi Ann") || !strings.Contains(body, "https://jobira.test/coming-soon?ref="+status.ReferralCode) {
		t.Fatalf("unexpected email body: %s", body)
	}

	if !strings.Contains(body, "housekeeping professionals") || strings.Contains(body, "cleaners") {
		t.Fatalf("email should speak to the person's own profession: %s", body)
	}
}

func TestNormaliseService(t *testing.T) {
	tests := map[string]string{
		"":                       "",
		"property_agent":         "property_agent",
		"  Dog   Walking ":       "dog walking",
		strings.Repeat("a", 100): strings.Repeat("a", maxServiceLength),
	}

	for input, want := range tests {
		if got := NormaliseService(input); got != want {
			t.Fatalf("NormaliseService(%q) = %q; want %q", input, got, want)
		}
	}
}

func TestWelcomeEmail_UsesOwnWordsForUnlistedService(t *testing.T) {
	message := WelcomeEmail("a@example.com", "", &Status{Role: "client", Service: "dog walking", Position: 1, Total: 1, ReferralCode: "ABCD2345"}, "")

	if !strings.Contains(message.Body, "opens for dog walking in your area") {
		t.Fatalf("unexpected email body: %s", message.Body)
	}
}

func TestService_Join_ExistingEmailReturnsStatusWithoutEmail(t *testing.T) {
	repo := &mockRepository{}
	email := &mockEmail{}
	service := newTestService(repo, email)

	first, err := service.Join(context.Background(), JoinRequest{Email: "ann@example.com", Role: "client"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	again, err := service.Join(context.Background(), JoinRequest{Email: "ANN@example.com", Role: "cleaner"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if !again.AlreadyJoined || again.ReferralCode != first.ReferralCode {
		t.Fatalf("expected the original entry, got %+v", again)
	}

	if len(repo.signups) != 1 || len(email.sent) != 1 {
		t.Fatalf("expected one signup and one email, got %d and %d", len(repo.signups), len(email.sent))
	}
}

func TestService_Join_Referral(t *testing.T) {
	repo := &mockRepository{}
	service := newTestService(repo, &mockEmail{})

	referrer, err := service.Join(context.Background(), JoinRequest{Email: "ann@example.com", Role: "client"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if _, err := service.Join(context.Background(), JoinRequest{
		Email:        "bob@example.com",
		Role:         "client",
		ReferralCode: strings.ToLower(referrer.ReferralCode),
	}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if repo.signups[1].ReferredByID == nil || *repo.signups[1].ReferredByID != repo.signups[0].ID {
		t.Fatalf("expected referral to be recorded: %+v", repo.signups[1])
	}

	status, err := service.StatusByReferralCode(context.Background(), referrer.ReferralCode)
	if err != nil || status.ReferralCount != 1 {
		t.Fatalf("expected one referral, got %+v, %v", status, err)
	}
}

func TestService_Join_UnknownReferralCodeIsIgnored(t *testing.T) {
	repo := &mockRepository{}
	service := newTestService(repo, &mockEmail{})

	if _, err := service.Join(context.Background(), JoinRequest{Email: "bob@example.com", Role: "client", ReferralCode: "NOPE1234"}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if repo.signups[0].ReferredByID != nil {
		t.Fatalf("expected no referrer")
	}
}

func TestService_Join_RetriesReferralCodeCollision(t *testing.T) {
	repo := &mockRepository{
		createErr: errors.New(`pq: duplicate key value violates unique constraint "idx_waitlist_signups_referral_code"`),
	}
	service := newTestService(repo, &mockEmail{})

	if _, err := service.Join(context.Background(), JoinRequest{Email: "bob@example.com", Role: "client"}); err != nil {
		t.Fatalf("expected retry to succeed, got %v", err)
	}
}

func TestService_List_ClampsLimitAndValidatesRole(t *testing.T) {
	service := newTestService(&mockRepository{}, &mockEmail{})

	result, err := service.List(context.Background(), ListFilters{Limit: 10000, Offset: -5})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if result.Limit != maxListLimit || result.Offset != 0 {
		t.Fatalf("expected clamped paging, got limit %d offset %d", result.Limit, result.Offset)
	}

	if _, err := service.List(context.Background(), ListFilters{Role: "admin"}); !errors.Is(err, ErrInvalidRole) {
		t.Fatalf("expected ErrInvalidRole, got %v", err)
	}
}
