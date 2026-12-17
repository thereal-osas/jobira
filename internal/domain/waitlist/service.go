package waitlist

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"log"
	"math/big"
	"net/mail"
	"regexp"
	"strings"
	"time"

	emaildomain "github.com/rodrigueghenda/jobira/internal/domain/email"
)

type EmailSender interface {
	Send(ctx context.Context, message emaildomain.EmailMessage) error
}

type Service struct {
	repo        Repository
	email       EmailSender
	frontendURL string

	// sendAsync runs the welcome email off the request path. Tests replace
	// it to run synchronously.
	sendAsync func(func())
}

func NewService(repo Repository, email EmailSender, frontendURL string) *Service {
	return &Service{
		repo:        repo,
		email:       email,
		frontendURL: strings.TrimRight(frontendURL, "/"),
		sendAsync:   func(fn func()) { go fn() },
	}
}

const (
	referralCodeLength   = 8
	referralCodeAlphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	maxNameLength        = 255
	maxSourceLength      = 100
	maxServiceLength     = 60
	defaultListLimit     = 50
	maxListLimit         = 200
)

var (
	fullPostcodePattern    = regexp.MustCompile(`^([A-Z]{1,2}[0-9][A-Z0-9]?) ?[0-9][A-Z]{2}$`)
	outwardPostcodePattern = regexp.MustCompile(`^[A-Z]{1,2}[0-9][A-Z0-9]?$`)
)

// NormalisePostcodeArea returns the outward code ("M1" from "m1 1ae").
// Only the area is stored: it is enough to plan a launch by region and
// keeps a full address out of the waitlist.
func NormalisePostcodeArea(raw string) (string, error) {
	postcode := strings.ToUpper(strings.Join(strings.Fields(raw), " "))
	if postcode == "" {
		return "", nil
	}

	if match := fullPostcodePattern.FindStringSubmatch(postcode); match != nil {
		return match[1], nil
	}

	if outwardPostcodePattern.MatchString(postcode) {
		return postcode, nil
	}

	return "", ErrInvalidPostcode
}

func isAllowedRole(role string) bool {
	return role == "client" || role == "cleaner" || role == "company"
}

// NormaliseService tidies the free-text service ("  Dog Walking " ->
// "dog walking"). Any profession is accepted so that people whose work
// isn't listed yet can still say what they do.
func NormaliseService(raw string) string {
	return truncate(strings.ToLower(strings.Join(strings.Fields(raw), " ")), maxServiceLength)
}

// plainWordsPattern is what may be quoted back in an email. Anyone can enter
// any address, so links or odd characters must not reach someone else's inbox
// under Jobira's name.
var plainWordsPattern = regexp.MustCompile(`^[\p{L}\p{M}][\p{L}\p{M}0-9 '’&-]{0,39}$`)

// serviceLabels turns the service keys the frontend sends into words for
// emails. Anything else is the person's own wording and is used as is.
var serviceLabels = map[string]string{
	"cleaning":            "cleaning",
	"housekeeping":        "housekeeping",
	"property_agent":      "estate and letting",
	"property_management": "property management",
	"handyman":            "handyman and repairs",
	"gardening":           "gardening",
	"laundry":             "laundry and ironing",
	"home_care":           "home help and care",
	"childcare":           "childcare",
}

func serviceLabel(service string) string {
	if label, ok := serviceLabels[service]; ok {
		return label
	}

	label := strings.ReplaceAll(service, "_", " ")
	if !plainWordsPattern.MatchString(label) {
		return ""
	}

	return label
}

func truncate(value string, max int) string {
	runes := []rune(value)
	if len(runes) > max {
		return string(runes[:max])
	}

	return value
}

func (s *Service) Join(ctx context.Context, req JoinRequest) (*Status, error) {
	email := strings.ToLower(strings.TrimSpace(req.Email))

	address, err := mail.ParseAddress(email)
	if err != nil || address.Address != email || len(email) > 254 {
		return nil, ErrInvalidEmail
	}

	role := strings.ToLower(strings.TrimSpace(req.Role))
	if !isAllowedRole(role) {
		return nil, ErrInvalidRole
	}

	postcode, err := NormalisePostcodeArea(req.Postcode)
	if err != nil {
		return nil, err
	}

	signup := &Signup{
		Email:            email,
		FullName:         truncate(strings.TrimSpace(req.FullName), maxNameLength),
		Role:             role,
		Service:          NormaliseService(req.Service),
		Postcode:         postcode,
		Source:           truncate(strings.ToLower(strings.TrimSpace(req.Source)), maxSourceLength),
		MarketingConsent: req.MarketingConsent,
	}

	// An unknown referral code is ignored rather than rejected, so a
	// mistyped link never stops someone joining.
	if code := strings.ToUpper(strings.TrimSpace(req.ReferralCode)); code != "" {
		referrer, err := s.repo.GetByReferralCode(ctx, code)
		if err == nil {
			signup.ReferredByID = &referrer.ID
		} else if !errors.Is(err, ErrNotFound) {
			return nil, err
		}
	}

	if err := s.create(ctx, signup); err != nil {
		if !errors.Is(err, ErrAlreadyJoined) {
			return nil, err
		}

		existing, err := s.repo.GetByEmail(ctx, email)
		if err != nil {
			return nil, err
		}

		status, err := s.repo.GetStatus(ctx, existing.ID)
		if err != nil {
			return nil, err
		}

		status.AlreadyJoined = true

		return status, nil
	}

	status, err := s.repo.GetStatus(ctx, signup.ID)
	if err != nil {
		return nil, err
	}

	s.sendWelcome(signup, status)

	return status, nil
}

// create retries with a fresh referral code if one collides.
func (s *Service) create(ctx context.Context, signup *Signup) error {
	var err error

	for attempt := 0; attempt < 3; attempt++ {
		signup.ReferralCode, err = newReferralCode()
		if err != nil {
			return err
		}

		err = s.repo.Create(ctx, signup)
		if err == nil || !strings.Contains(err.Error(), "idx_waitlist_signups_referral_code") {
			return err
		}
	}

	return err
}

func newReferralCode() (string, error) {
	var builder strings.Builder

	max := big.NewInt(int64(len(referralCodeAlphabet)))

	for i := 0; i < referralCodeLength; i++ {
		n, err := rand.Int(rand.Reader, max)
		if err != nil {
			return "", err
		}

		builder.WriteByte(referralCodeAlphabet[n.Int64()])
	}

	return builder.String(), nil
}

func (s *Service) StatusByReferralCode(ctx context.Context, code string) (*Status, error) {
	code = strings.ToUpper(strings.TrimSpace(code))
	if code == "" {
		return nil, ErrInvalidInput
	}

	signup, err := s.repo.GetByReferralCode(ctx, code)
	if err != nil {
		return nil, err
	}

	return s.repo.GetStatus(ctx, signup.ID)
}

func (s *Service) List(ctx context.Context, filters ListFilters) (*ListResponse, error) {
	filters.Role = strings.ToLower(strings.TrimSpace(filters.Role))
	filters.Search = strings.TrimSpace(filters.Search)
	filters.Service = NormaliseService(filters.Service)

	if filters.Role != "" && !isAllowedRole(filters.Role) {
		return nil, ErrInvalidRole
	}

	if filters.Limit <= 0 {
		filters.Limit = defaultListLimit
	}

	if filters.Limit > maxListLimit {
		filters.Limit = maxListLimit
	}

	if filters.Offset < 0 {
		filters.Offset = 0
	}

	signups, total, err := s.repo.List(ctx, filters)
	if err != nil {
		return nil, err
	}

	stats, err := s.repo.GetStats(ctx)
	if err != nil {
		return nil, err
	}

	return &ListResponse{
		Signups: signups,
		Total:   total,
		Limit:   filters.Limit,
		Offset:  filters.Offset,
		Stats:   *stats,
	}, nil
}

func (s *Service) ListAll(ctx context.Context) ([]Signup, error) {
	return s.repo.ListAll(ctx)
}

func (s *Service) ShareURL(code string) string {
	if s.frontendURL == "" {
		return ""
	}

	return fmt.Sprintf("%s/coming-soon?ref=%s", s.frontendURL, code)
}

func (s *Service) sendWelcome(signup *Signup, status *Status) {
	if s.email == nil {
		return
	}

	message := WelcomeEmail(signup.Email, signup.FullName, status, s.ShareURL(status.ReferralCode))

	s.sendAsync(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()

		if err := s.email.Send(ctx, message); err != nil {
			log.Printf("waitlist: welcome email to signup %d failed: %v", signup.ID, err)
		}
	})
}

func WelcomeEmail(to string, fullName string, status *Status, shareURL string) emaildomain.EmailMessage {
	greeting := "Hi"
	if name := strings.Fields(fullName); len(name) > 0 && plainWordsPattern.MatchString(name[0]) {
		greeting = "Hi " + name[0]
	}

	var body strings.Builder

	fmt.Fprintf(&body, "%s,\n\nYou're on the Jobira waitlist. You're number %d of %d.\n\n", greeting, status.Position, status.Total)

	switch status.Role {
	case "cleaner":
		if label := serviceLabel(status.Service); label != "" {
			fmt.Fprintf(&body, "We'll email you as soon as Jobira opens for %s professionals in your area, so you can set up your profile before clients arrive.\n\n", label)
		} else {
			body.WriteString("We'll email you as soon as Jobira opens for professionals in your area, so you can set up your profile before clients arrive.\n\n")
		}
	case "company":
		body.WriteString("We'll email you as soon as business accounts open, so you can set up your team before launch.\n\n")
	default:
		if label := serviceLabel(status.Service); label != "" {
			fmt.Fprintf(&body, "We'll email you as soon as Jobira opens for %s in your area, so you can post your first job straight away.\n\n", label)
		} else {
			body.WriteString("We'll email you as soon as Jobira opens in your area, so you can post your first job straight away.\n\n")
		}
	}

	if shareURL != "" {
		fmt.Fprintf(&body, "Want an earlier spot? Each friend who joins with your link moves you up the list:\n%s\n\n", shareURL)
	} else {
		fmt.Fprintf(&body, "Want an earlier spot? Share your referral code %s. Each friend who joins with it moves you up the list.\n\n", status.ReferralCode)
	}

	body.WriteString("The Jobira team")

	return emaildomain.EmailMessage{
		To:      to,
		Subject: "You're on the Jobira waitlist",
		Body:    body.String(),
	}
}
