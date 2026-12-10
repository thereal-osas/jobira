package bookings

import (
	"context"
	"errors"
	"testing"

	"github.com/rodrigueghenda/jobira/internal/domain/companyaccounts"
	"github.com/rodrigueghenda/jobira/internal/domain/jobs"
)

// Embed the production interfaces so tests only need
// to implement the methods exercised by this adapter.

type attributionJobRepository struct {
	jobs.Repository
	getByIDFn func(context.Context, uint) (*jobs.Job, error)
}

func (m *attributionJobRepository) GetByID(
	ctx context.Context,
	id uint,
) (*jobs.Job, error) {
	if m.getByIDFn != nil {
		return m.getByIDFn(ctx, id)
	}
	return nil, nil
}

type attributionCompanyRepository struct {
	companyaccounts.Repository

	getByIDFn   func(context.Context, uint) (*companyaccounts.Company, error)
	getMemberFn func(context.Context, uint, uint) (*companyaccounts.CompanyMember, error)
}

func (m *attributionCompanyRepository) GetByID(
	ctx context.Context,
	id uint,
) (*companyaccounts.Company, error) {
	if m.getByIDFn != nil {
		return m.getByIDFn(ctx, id)
	}
	return nil, nil
}

func (m *attributionCompanyRepository) GetMember(
	ctx context.Context,
	companyID uint,
	userID uint,
) (*companyaccounts.CompanyMember, error) {
	if m.getMemberFn != nil {
		return m.getMemberFn(ctx, companyID, userID)
	}
	return nil, nil
}

func TestCompanyAttribution_HiringCompany(t *testing.T) {
	companyID := uint(25)

	repo := &attributionJobRepository{
		getByIDFn: func(_ context.Context, id uint) (*jobs.Job, error) {
			if id != 10 {
				t.Fatalf("unexpected job ID: %d", id)
			}

			return &jobs.Job{
				ID:        10,
				ClientID:  20,
				CompanyID: &companyID,
			}, nil
		},
	}

	adapter := NewCompanyAttributionAdapter(
		repo,
		&attributionCompanyRepository{},
	)

	got, err := adapter.GetHiringCompanyID(
		context.Background(), 10, 20,
	)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got == nil || *got != companyID {
		t.Fatalf("expected company %d, got %v", companyID, got)
	}
}

func TestCompanyAttribution_PersonalJob(t *testing.T) {
	repo := &attributionJobRepository{
		getByIDFn: func(_ context.Context, _ uint) (*jobs.Job, error) {
			return &jobs.Job{
				ID:       10,
				ClientID: 20,
			}, nil
		},
	}

	adapter := NewCompanyAttributionAdapter(
		repo,
		&attributionCompanyRepository{},
	)

	got, err := adapter.GetHiringCompanyID(
		context.Background(), 10, 20,
	)

	if err != nil || got != nil {
		t.Fatalf("expected nil company and no error, got %v, %v", got, err)
	}
}

func TestCompanyAttribution_WrongJobOwner(t *testing.T) {
	companyID := uint(25)

	repo := &attributionJobRepository{
		getByIDFn: func(_ context.Context, _ uint) (*jobs.Job, error) {
			return &jobs.Job{
				ID:        10,
				ClientID:  20,
				CompanyID: &companyID,
			}, nil
		},
	}

	adapter := NewCompanyAttributionAdapter(
		repo,
		&attributionCompanyRepository{},
	)

	_, err := adapter.GetHiringCompanyID(
		context.Background(), 10, 99,
	)

	if !errors.Is(err, ErrForbidden) {
		t.Fatalf("expected ErrForbidden, got %v", err)
	}
}

func TestCompanyAttribution_InvalidHiringIDs(t *testing.T) {
	adapter := NewCompanyAttributionAdapter(
		&attributionJobRepository{},
		&attributionCompanyRepository{},
	)

	for _, tc := range []struct {
		jobID    uint
		clientID uint
	}{
		{0, 20},
		{10, 0},
		{0, 0},
	} {
		_, err := adapter.GetHiringCompanyID(
			context.Background(), tc.jobID, tc.clientID,
		)

		if !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("expected ErrInvalidInput, got %v", err)
		}
	}
}

func TestCompanyAttribution_CompanyOwner(t *testing.T) {
	repo := &attributionCompanyRepository{
		getByIDFn: func(_ context.Context, id uint) (*companyaccounts.Company, error) {
			return &companyaccounts.Company{
				ID:      id,
				OwnerID: 30,
			}, nil
		},
		getMemberFn: func(_ context.Context, _, _ uint) (*companyaccounts.CompanyMember, error) {
			t.Fatal("owner must not require membership lookup")
			return nil, nil
		},
	}

	adapter := NewCompanyAttributionAdapter(
		&attributionJobRepository{},
		repo,
	)

	err := adapter.ValidateProviderCompany(
		context.Background(), 25, 30,
	)

	if err != nil {
		t.Fatalf("expected owner to be authorised, got %v", err)
	}
}

func TestCompanyAttribution_ActiveMember(t *testing.T) {
	repo := &attributionCompanyRepository{
		getByIDFn: func(_ context.Context, id uint) (*companyaccounts.Company, error) {
			return &companyaccounts.Company{
				ID:      id,
				OwnerID: 99,
			}, nil
		},
		getMemberFn: func(_ context.Context, companyID, userID uint) (*companyaccounts.CompanyMember, error) {
			return &companyaccounts.CompanyMember{
				CompanyID: companyID,
				UserID:    userID,
				Status:    "active",
			}, nil
		},
	}

	adapter := NewCompanyAttributionAdapter(
		&attributionJobRepository{},
		repo,
	)

	err := adapter.ValidateProviderCompany(
		context.Background(), 25, 30,
	)

	if err != nil {
		t.Fatalf("expected active member to be authorised, got %v", err)
	}
}

func TestCompanyAttribution_InactiveMember(t *testing.T) {
	repo := &attributionCompanyRepository{
		getByIDFn: func(_ context.Context, id uint) (*companyaccounts.Company, error) {
			return &companyaccounts.Company{
				ID:      id,
				OwnerID: 99,
			}, nil
		},
		getMemberFn: func(_ context.Context, companyID, userID uint) (*companyaccounts.CompanyMember, error) {
			return &companyaccounts.CompanyMember{
				CompanyID: companyID,
				UserID:    userID,
				Status:    "inactive",
			}, nil
		},
	}

	adapter := NewCompanyAttributionAdapter(
		&attributionJobRepository{},
		repo,
	)

	err := adapter.ValidateProviderCompany(
		context.Background(), 25, 30,
	)

	if !errors.Is(err, ErrForbidden) {
		t.Fatalf("expected ErrForbidden, got %v", err)
	}
}

func TestCompanyAttribution_UnrelatedCleaner(t *testing.T) {
	repo := &attributionCompanyRepository{
		getByIDFn: func(_ context.Context, id uint) (*companyaccounts.Company, error) {
			return &companyaccounts.Company{
				ID:      id,
				OwnerID: 99,
			}, nil
		},
		getMemberFn: func(_ context.Context, _, _ uint) (*companyaccounts.CompanyMember, error) {
			return nil, nil
		},
	}

	adapter := NewCompanyAttributionAdapter(
		&attributionJobRepository{},
		repo,
	)

	err := adapter.ValidateProviderCompany(
		context.Background(), 25, 30,
	)

	if !errors.Is(err, ErrForbidden) {
		t.Fatalf("expected ErrForbidden, got %v", err)
	}
}

func TestCompanyAttribution_InvalidProviderIDs(t *testing.T) {
	adapter := NewCompanyAttributionAdapter(
		&attributionJobRepository{},
		&attributionCompanyRepository{},
	)

	for _, tc := range []struct {
		companyID uint
		cleanerID uint
	}{
		{0, 30},
		{25, 0},
		{0, 0},
	} {
		err := adapter.ValidateProviderCompany(
			context.Background(), tc.companyID, tc.cleanerID,
		)

		if !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("expected ErrInvalidInput, got %v", err)
		}
	}
}

func TestCompanyAttribution_RepositoryErrors(t *testing.T) {
	expected := errors.New("database unavailable")

	t.Run("job lookup", func(t *testing.T) {
		adapter := NewCompanyAttributionAdapter(
			&attributionJobRepository{
				getByIDFn: func(context.Context, uint) (*jobs.Job, error) {
					return nil, expected
				},
			},
			&attributionCompanyRepository{},
		)

		_, err := adapter.GetHiringCompanyID(
			context.Background(), 10, 20,
		)

		if !errors.Is(err, expected) {
			t.Fatalf("expected database error, got %v", err)
		}
	})

	t.Run("company lookup", func(t *testing.T) {
		adapter := NewCompanyAttributionAdapter(
			&attributionJobRepository{},
			&attributionCompanyRepository{
				getByIDFn: func(context.Context, uint) (*companyaccounts.Company, error) {
					return nil, expected
				},
			},
		)

		err := adapter.ValidateProviderCompany(
			context.Background(), 25, 30,
		)

		if !errors.Is(err, expected) {
			t.Fatalf("expected database error, got %v", err)
		}
	})

	t.Run("membership lookup", func(t *testing.T) {
		adapter := NewCompanyAttributionAdapter(
			&attributionJobRepository{},
			&attributionCompanyRepository{
				getByIDFn: func(_ context.Context, id uint) (*companyaccounts.Company, error) {
					return &companyaccounts.Company{
						ID:      id,
						OwnerID: 99,
					}, nil
				},
				getMemberFn: func(context.Context, uint, uint) (*companyaccounts.CompanyMember, error) {
					return nil, expected
				},
			},
		)

		err := adapter.ValidateProviderCompany(
			context.Background(), 25, 30,
		)

		if !errors.Is(err, expected) {
			t.Fatalf("expected database error, got %v", err)
		}
	})
}
