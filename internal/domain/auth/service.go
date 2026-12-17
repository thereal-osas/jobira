package auth

import (
	"context"
	"errors"
	"net/mail"
	"strings"
	"unicode"
	"unicode/utf8"

	jwtsecurity "github.com/rodrigueghenda/jobira/internal/security/jwt"
	"github.com/rodrigueghenda/jobira/internal/security/password"
)

type Service struct {
	repo   Repository
	issuer *jwtsecurity.Issuer
}

func NewService(repo Repository, issuer *jwtsecurity.Issuer) *Service {
	return &Service{
		repo:   repo,
		issuer: issuer,
	}
}

func (s *Service) Register(ctx context.Context, req RegisterRequest) (*AuthResponse, error) {
	req.FullName = strings.TrimSpace(req.FullName)
	req.Email = strings.TrimSpace(strings.ToLower(req.Email))
	req.Password = strings.TrimSpace(req.Password)

	if req.FullName == "" || req.Email == "" || req.Password == "" {
		return nil, ErrInvalidInput
	}

	if address, err := mail.ParseAddress(req.Email); err != nil ||
		address.Address != req.Email ||
		len(req.Email) > 254 {
		return nil, ErrInvalidEmail
	}

	if utf8.RuneCountInString(req.FullName) > 100 || strings.ContainsFunc(req.FullName, unicode.IsControl) {
		return nil, ErrInvalidName
	}

	// bcrypt can't use more than 72 bytes.
	if utf8.RuneCountInString(req.Password) < 8 || len(req.Password) > 72 {
		return nil, ErrPasswordLength
	}

	family, role, err := resolveRegistrationFamily(req.AccountFamily)
	if err != nil {
		return nil, err
	}

	hashedPassword, err := password.Hash(req.Password)
	if err != nil {
		return nil, err
	}

	user := &User{
		FullName:      req.FullName,
		Email:         req.Email,
		PasswordHash:  hashedPassword,
		Role:          role,
		AccountFamily: family,
	}

	if err := s.repo.CreateUser(ctx, user); err != nil {
		return nil, err
	}

	token, err := s.issuer.Generate(user.ID, user.Email, user.Role)
	if err != nil {
		return nil, err
	}

	return &AuthResponse{
		Token: token,
		User: UserPayload{
			ID:            user.ID,
			FullName:      user.FullName,
			Email:         user.Email,
			Role:          user.Role,
			AccountFamily: user.AccountFamily,
			PublicCode:    user.PublicCode,
		},
	}, nil
}

func (s *Service) Login(ctx context.Context, req LoginRequest) (*AuthResponse, error) {
	req.Email = strings.TrimSpace(strings.ToLower(req.Email))
	req.Password = strings.TrimSpace(req.Password)

	if req.Email == "" || req.Password == "" {
		return nil, ErrInvalidInput
	}

	user, err := s.repo.GetUserByEmail(ctx, req.Email)
	if errors.Is(err, ErrInvalidCredentials) {
		// Take as long as a wrong password would, so response times don't
		// reveal which emails have an account.
		password.CompareDummy(req.Password)
	}
	if err != nil {
		return nil, err
	}

	if err := password.Compare(user.PasswordHash, req.Password); err != nil {
		return nil, ErrInvalidCredentials
	}

	if !accountCanAuthenticate(user.AccountStatus) {
		return nil, ErrAccountSuspended
	}

	if req.AccountFamily != "" {
		family, role, err :=
			validateLegacyFamilySelection(user, req.AccountFamily)
		if err != nil {
			return nil, err
		}

		selector, ok := s.repo.(legacyFamilySelector)
		if !ok {
			return nil, ErrAccountFamilyConflict
		}

		if err := selector.SelectLegacyAccountFamily(
			ctx, user.ID, role, family,
		); err != nil {
			return nil, err
		}

		user.AccountFamily = family
		user.Role = role
	}

	token, err := s.issuer.Generate(user.ID, user.Email, user.Role)
	if err != nil {
		return nil, err
	}

	return &AuthResponse{
		Token: token,
		User: UserPayload{
			ID:            user.ID,
			FullName:      user.FullName,
			Email:         user.Email,
			Role:          user.Role,
			AccountFamily: user.AccountFamily,
			PublicCode:    user.PublicCode,
		},
	}, nil
}

func accountCanAuthenticate(status string) bool {
	return status == "active" || status == "closing"
}
