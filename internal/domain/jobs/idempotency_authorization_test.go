package jobs

import (
	"context"
	"errors"
	"testing"

	propertyprofiles "github.com/rodrigueghenda/jobira/internal/domain/propertyprofiles"
)

type retryPropertyAuthorizer struct {
	property *propertyprofiles.Property
	err      error
	calls    int
}

func (m *retryPropertyAuthorizer) GetByID(
	ctx context.Context,
	requesterID uint,
	propertyID uint,
) (*propertyprofiles.Property, error) {
	m.calls++
	return m.property, m.err
}

func TestAuthorizeIdempotentRetryWithoutProperty(t *testing.T) {
	service := NewService(&MockRepository{}, nil, nil)

	err := service.authorizeIdempotentRetry(
		context.Background(),
		5,
		CreateJobRequest{JobPurpose: "personal_cleaning", JobType: "domestic", ListingType: "shift"},
	)

	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
}

func TestAuthorizeIdempotentRetryRejectsMissingPropertyAuthorizer(t *testing.T) {
	service := NewService(&MockRepository{}, nil, nil)
	propertyID := uint(10)

	err := service.authorizeIdempotentRetry(
		context.Background(),
		5,
		CreateJobRequest{JobPurpose: "personal_cleaning", JobType: "domestic", ListingType: "shift", PropertyID: &propertyID},
	)

	if !errors.Is(err, ErrForbidden) {
		t.Fatalf("expected ErrForbidden, got %v", err)
	}
}

func TestAuthorizeIdempotentRetryRejectsArchivedProperty(t *testing.T) {
	service := NewService(&MockRepository{}, nil, nil)
	propertyID := uint(10)

	authorizer := &retryPropertyAuthorizer{
		property: &propertyprofiles.Property{
			ID:       propertyID,
			IsActive: false,
		},
	}

	service.SetPropertyAuthorizer(authorizer)

	err := service.authorizeIdempotentRetry(
		context.Background(),
		5,
		CreateJobRequest{JobPurpose: "personal_cleaning", JobType: "domestic", ListingType: "shift", PropertyID: &propertyID},
	)

	if !errors.Is(err, ErrForbidden) {
		t.Fatalf("expected ErrForbidden, got %v", err)
	}
}

func TestAuthorizeIdempotentRetryRejectsRevokedPropertyAccess(t *testing.T) {
	service := NewService(&MockRepository{}, nil, nil)
	propertyID := uint(10)

	authorizer := &retryPropertyAuthorizer{
		err: propertyprofiles.ErrForbidden,
	}

	service.SetPropertyAuthorizer(authorizer)

	err := service.authorizeIdempotentRetry(
		context.Background(),
		5,
		CreateJobRequest{JobPurpose: "personal_cleaning", JobType: "domestic", ListingType: "shift", PropertyID: &propertyID},
	)

	if !errors.Is(err, ErrForbidden) {
		t.Fatalf("expected ErrForbidden, got %v", err)
	}

	if authorizer.calls != 1 {
		t.Fatalf("expected one property check, got %d", authorizer.calls)
	}
}

func TestAuthorizeIdempotentRetryRejectsCompanyPropertyMismatch(t *testing.T) {
	service := NewService(&MockRepository{}, nil, nil)

	companyID := uint(7)
	otherCompanyID := uint(8)
	propertyID := uint(10)

	service.CompanyAuthorizer = &MockCompanyAuthorizer{
		CanManageCompanyFunc: func(
			ctx context.Context,
			companyID uint,
			userID uint,
		) (bool, error) {
			return true, nil
		},
	}

	service.SetPropertyAuthorizer(&retryPropertyAuthorizer{
		property: &propertyprofiles.Property{
			ID:        propertyID,
			CompanyID: &otherCompanyID,
			IsActive:  true,
		},
	})

	err := service.authorizeIdempotentRetry(
		context.Background(),
		5,
		CreateJobRequest{JobPurpose: "personal_cleaning", JobType: "domestic", ListingType: "shift",
			CompanyID:  &companyID,
			PropertyID: &propertyID,
		},
	)

	if !errors.Is(err, ErrForbidden) {
		t.Fatalf("expected ErrForbidden, got %v", err)
	}
}

func TestAuthorizeIdempotentRetryRejectsRevokedCompanyAccess(t *testing.T) {
	service := NewService(&MockRepository{}, nil, nil)
	companyID := uint(7)

	service.CompanyAuthorizer = &MockCompanyAuthorizer{
		CanManageCompanyFunc: func(
			ctx context.Context,
			companyID uint,
			userID uint,
		) (bool, error) {
			return false, nil
		},
	}

	err := service.authorizeIdempotentRetry(
		context.Background(),
		5,
		CreateJobRequest{JobPurpose: "personal_cleaning", JobType: "domestic", ListingType: "shift", CompanyID: &companyID},
	)

	if !errors.Is(err, ErrForbidden) {
		t.Fatalf("expected ErrForbidden, got %v", err)
	}
}
