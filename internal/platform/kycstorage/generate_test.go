package kycstorage

import (
	"errors"
	"strings"
	"testing"
)

func TestGenerateObjectKey_Valid(t *testing.T) {
	tests := []struct {
		name      string
		ownerType string
		ownerID   uint
		extension string
	}{
		{"user PDF", "users", 5, ".pdf"},
		{"user JPEG", "users", 5, ".jpg"},
		{"company PNG", "companies", 12, ".png"},
		{"company JPEG", "companies", 12, ".jpeg"},
		{"uppercase extension", "users", 5, ".PDF"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			key, err := GenerateObjectKey(
				tt.ownerType,
				tt.ownerID,
				tt.extension,
			)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			if err := ValidateObjectKey(
				tt.ownerType,
				tt.ownerID,
				key,
			); err != nil {
				t.Fatalf("generated invalid key: %v", err)
			}

			if !strings.HasSuffix(
				key,
				strings.ToLower(tt.extension),
			) {
				t.Fatalf("unexpected extension in key: %s", key)
			}
		})
	}
}

func TestGenerateObjectKey_InvalidInput(t *testing.T) {
	tests := []struct {
		name      string
		ownerType string
		ownerID   uint
		extension string
	}{
		{"zero owner", "users", 0, ".pdf"},
		{"invalid owner type", "admins", 5, ".pdf"},
		{"unsupported extension", "users", 5, ".exe"},
		{"empty extension", "users", 5, ""},
		{"unsupported SVG", "companies", 12, ".svg"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			key, err := GenerateObjectKey(
				tt.ownerType,
				tt.ownerID,
				tt.extension,
			)

			if !errors.Is(err, ErrInvalidObjectKey) {
				t.Fatalf("expected ErrInvalidObjectKey, got %v", err)
			}

			if key != "" {
				t.Fatalf("expected empty key, got %q", key)
			}
		})
	}
}

func TestGenerateObjectKey_Unique(t *testing.T) {
	const count = 100

	seen := make(map[string]bool)

	for i := 0; i < count; i++ {
		key, err := GenerateObjectKey("users", 5, ".pdf")
		if err != nil {
			t.Fatalf("generation failed: %v", err)
		}

		if seen[key] {
			t.Fatalf("duplicate key generated: %s", key)
		}

		seen[key] = true
	}

	if len(seen) != count {
		t.Fatalf("expected %d unique keys, got %d", count, len(seen))
	}
}
