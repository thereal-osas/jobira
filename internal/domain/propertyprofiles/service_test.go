package propertyprofiles

import (
	"context"
	"errors"
	"testing"
)

type mockPropertyRepository struct {
	property      *Property
	companyOwner  uint
	createCalled  bool
	updateCalled  bool
	archiveCalled bool
}

func (m *mockPropertyRepository) Create(ctx context.Context, p *Property) error {
	m.createCalled = true
	return nil
}

func (m *mockPropertyRepository) GetByID(ctx context.Context, id uint) (*Property, error) {
	if m.property == nil || m.property.ID != id {
		return nil, ErrPropertyNotFound
	}
	return m.property, nil
}

func (m *mockPropertyRepository) GetAccessibleByID(
	ctx context.Context,
	requesterID uint,
	propertyID uint,
) (*Property, error) {
	if requesterID == 0 || propertyID == 0 {
		return nil, ErrInvalidInput
	}

	if m.property == nil || m.property.ID != propertyID {
		return nil, ErrPropertyNotFound
	}

	if m.property.CompanyID == nil {
		if m.property.OwnerUserID != requesterID {
			return nil, ErrPropertyNotFound
		}
	} else {
		if m.companyOwner == 0 ||
			m.companyOwner != requesterID {
			return nil, ErrPropertyNotFound
		}
	}

	return m.property, nil
}
func (m *mockPropertyRepository) ListByOwner(ctx context.Context, id uint) ([]Property, error) {
	return []Property{}, nil
}

func (m *mockPropertyRepository) ListByCompany(ctx context.Context, id uint) ([]Property, error) {
	return []Property{}, nil
}

func (m *mockPropertyRepository) Update(ctx context.Context, requesterID uint, p *Property) error {
	m.updateCalled = true
	return nil
}

func (m *mockPropertyRepository) Archive(ctx context.Context, requesterID uint, id uint) error {
	m.archiveCalled = true
	return nil
}

func (m *mockPropertyRepository) GetCompanyOwnerID(ctx context.Context, id uint) (uint, error) {
	if m.companyOwner == 0 {
		return 0, ErrCompanyNotFound
	}
	return m.companyOwner, nil
}

func TestGetByIDOwnership(t *testing.T) {
	ctx := context.Background()

	tests := []struct {
		name         string
		property     *Property
		requesterID  uint
		companyOwner uint
		wantErr      error
	}{
		{
			name: "personal owner allowed",
			property: &Property{
				ID: 1, OwnerUserID: 10, IsActive: true,
			},
			requesterID: 10,
		},
		{
			name: "other user denied",
			property: &Property{
				ID: 1, OwnerUserID: 10, IsActive: true,
			},
			requesterID: 20,
			wantErr:     ErrPropertyNotFound,
		},
		{
			name: "company owner allowed",
			property: &Property{
				ID: 1, OwnerUserID: 10, CompanyID: uintPtr(5), IsActive: true,
			},
			requesterID:  10,
			companyOwner: 10,
		},
		{
			name: "company outsider denied",
			property: &Property{
				ID: 1, OwnerUserID: 10, CompanyID: uintPtr(5), IsActive: true,
			},
			requesterID:  20,
			companyOwner: 10,
			wantErr:      ErrPropertyNotFound,
		},
		{
			name: "archived property denied",
			property: &Property{
				ID: 1, OwnerUserID: 10, IsActive: false,
			},
			requesterID: 10,
			wantErr:     ErrPropertyInactive,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &mockPropertyRepository{
				property:     tt.property,
				companyOwner: tt.companyOwner,
			}

			service := NewService(repo)

			_, err := service.GetByID(ctx, tt.requesterID, 1)

			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("expected %v, got %v", tt.wantErr, err)
			}
		})
	}
}

func TestUpdateUnauthorizedUser(t *testing.T) {
	repo := &mockPropertyRepository{
		property: &Property{
			ID: 1, OwnerUserID: 10, IsActive: true,
		},
	}

	service := NewService(repo)

	_, err := service.Update(
		context.Background(),
		20,
		1,
		UpdatePropertyRequest{},
	)

	if !errors.Is(err, ErrPropertyNotFound) {
		t.Fatalf("expected property not found, got %v", err)
	}

	if repo.updateCalled {
		t.Fatal("unauthorized update reached repository")
	}
}

func TestArchiveUnauthorizedUser(t *testing.T) {
	repo := &mockPropertyRepository{
		property: &Property{
			ID: 1, OwnerUserID: 10, IsActive: true,
		},
	}

	service := NewService(repo)

	err := service.Archive(context.Background(), 20, 1)

	if !errors.Is(err, ErrPropertyNotFound) {
		t.Fatalf("expected property not found, got %v", err)
	}

	if repo.archiveCalled {
		t.Fatal("unauthorized archive reached repository")
	}
}

func uintPtr(value uint) *uint {
	return &value
}

func (m *mockPropertyRepository) ListAccessibleByCompany(
	ctx context.Context,
	requesterID uint,
	companyID uint,
) ([]Property, error) {
	if requesterID == 0 || companyID == 0 {
		return nil, ErrInvalidInput
	}

	if requesterID != m.companyOwner {
		return []Property{}, nil
	}

	return m.ListByCompany(ctx, companyID)
}
