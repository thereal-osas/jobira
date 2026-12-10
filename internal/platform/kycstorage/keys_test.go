package kycstorage

import (
	"errors"
	"testing"
)

func TestValidateObjectKey(t *testing.T) {
	const documentID = "0123456789abcdef0123456789abcdef"

	tests := []struct {
		name      string
		ownerType string
		ownerID   uint
		objectKey string
		wantErr   bool
	}{
		{
			name:      "valid user PDF",
			ownerType: "users",
			ownerID:   5,
			objectKey: "kyc/users/5/" + documentID + ".pdf",
		},
		{
			name:      "valid company JPEG",
			ownerType: "companies",
			ownerID:   12,
			objectKey: "kyc/companies/12/" + documentID + ".jpg",
		},
		{
			name:      "valid user PNG",
			ownerType: "users",
			ownerID:   5,
			objectKey: "kyc/users/5/" + documentID + ".png",
		},
		{
			name:      "another user's document",
			ownerType: "users",
			ownerID:   5,
			objectKey: "kyc/users/99/" + documentID + ".pdf",
			wantErr:   true,
		},
		{
			name:      "another company's document",
			ownerType: "companies",
			ownerID:   12,
			objectKey: "kyc/companies/99/" + documentID + ".pdf",
			wantErr:   true,
		},
		{
			name:      "company document accessed as user",
			ownerType: "users",
			ownerID:   12,
			objectKey: "kyc/companies/12/" + documentID + ".pdf",
			wantErr:   true,
		},
		{
			name:      "path traversal",
			ownerType: "users",
			ownerID:   5,
			objectKey: "kyc/users/5/../99/" + documentID + ".pdf",
			wantErr:   true,
		},
		{
			name:      "unsupported extension",
			ownerType: "users",
			ownerID:   5,
			objectKey: "kyc/users/5/" + documentID + ".exe",
			wantErr:   true,
		},
		{
			name:      "invalid filename",
			ownerType: "users",
			ownerID:   5,
			objectKey: "kyc/users/5/passport.pdf",
			wantErr:   true,
		},
		{
			name:      "zero owner ID",
			ownerType: "users",
			ownerID:   0,
			objectKey: "kyc/users/0/" + documentID + ".pdf",
			wantErr:   true,
		},
		{
			name:      "invalid owner type",
			ownerType: "admins",
			ownerID:   5,
			objectKey: "kyc/admins/5/" + documentID + ".pdf",
			wantErr:   true,
		},
		{
			name:      "empty object key",
			ownerType: "users",
			ownerID:   5,
			objectKey: "",
			wantErr:   true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := ValidateObjectKey(
				tt.ownerType,
				tt.ownerID,
				tt.objectKey,
			)

			if tt.wantErr {
				if !errors.Is(err, ErrInvalidObjectKey) {
					t.Fatalf(
						"expected ErrInvalidObjectKey, got %v",
						err,
					)
				}
				return
			}

			if err != nil {
				t.Fatalf("expected valid object key, got %v", err)
			}
		})
	}
}
