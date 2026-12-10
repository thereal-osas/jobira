package kycstorage

import (
	"context"
	"errors"
	"testing"
)

type mockDocumentInspector struct {
	result *VerifiedObject
	err    error
	called bool
}

func (m *mockDocumentInspector) InspectDocument(
	ctx context.Context,
	req UploadRequest,
	objectKey string,
) (*VerifiedObject, error) {
	m.called = true
	return m.result, m.err
}

type mockVersionHeaderValidator struct {
	err       error
	called    bool
	objectKey string
	versionID string
}

func (m *mockVersionHeaderValidator) ValidateDocumentVersionHeader(
	ctx context.Context,
	req UploadRequest,
	objectKey string,
	versionID string,
) error {
	m.called = true
	m.objectKey = objectKey
	m.versionID = versionID
	return m.err
}

func TestDocumentVerifier_Verify(t *testing.T) {
	const documentID = "0123456789abcdef0123456789abcdef"

	key := "kyc/users/5/" + documentID + ".pdf"

	validRequest := UploadRequest{
		OwnerType:   "users",
		OwnerID:     5,
		ContentType: "application/pdf",
		SizeBytes:   1024,
	}

	tests := []struct {
		name          string
		request       UploadRequest
		key           string
		inspected     *VerifiedObject
		inspectErr    error
		headerErr     error
		wantErr       error
		inspectCalled bool
		headerCalled  bool
	}{
		{
			name:    "valid verified document",
			request: validRequest,
			key:     key,
			inspected: &VerifiedObject{
				ObjectKey: key,
				VersionID: "version-123",
			},
			inspectCalled: true,
			headerCalled:  true,
		},
		{
			name:          "metadata inspection fails",
			request:       validRequest,
			key:           key,
			inspectErr:    ErrDocumentNotVerified,
			wantErr:       ErrDocumentNotVerified,
			inspectCalled: true,
		},
		{
			name:          "inspector returns nil",
			request:       validRequest,
			key:           key,
			wantErr:       ErrDocumentNotVerified,
			inspectCalled: true,
		},
		{
			name:    "inspector returns different key",
			request: validRequest,
			key:     key,
			inspected: &VerifiedObject{
				ObjectKey: "kyc/users/5/" +
					"ffffffffffffffffffffffffffffffff.pdf",
				VersionID: "version-123",
			},
			wantErr:       ErrDocumentNotVerified,
			inspectCalled: true,
		},
		{
			name:    "missing version ID",
			request: validRequest,
			key:     key,
			inspected: &VerifiedObject{
				ObjectKey: key,
			},
			wantErr:       ErrDocumentNotVerified,
			inspectCalled: true,
		},
		{
			name:    "null version ID",
			request: validRequest,
			key:     key,
			inspected: &VerifiedObject{
				ObjectKey: key,
				VersionID: "null",
			},
			wantErr:       ErrDocumentNotVerified,
			inspectCalled: true,
		},
		{
			name:    "invalid file signature",
			request: validRequest,
			key:     key,
			inspected: &VerifiedObject{
				ObjectKey: key,
				VersionID: "version-123",
			},
			headerErr:     ErrInvalidFileSignature,
			wantErr:       ErrDocumentNotVerified,
			inspectCalled: true,
			headerCalled:  true,
		},
		{
			name:    "S3 header read fails",
			request: validRequest,
			key:     key,
			inspected: &VerifiedObject{
				ObjectKey: key,
				VersionID: "version-123",
			},
			headerErr:     errors.New("S3 unavailable"),
			wantErr:       ErrDocumentNotVerified,
			inspectCalled: true,
			headerCalled:  true,
		},
		{
			name:    "another user's document",
			request: validRequest,
			key: "kyc/users/99/" +
				documentID + ".pdf",
			wantErr: ErrInvalidObjectKey,
		},
		{
			name: "invalid upload request",
			request: UploadRequest{
				OwnerType:   "users",
				OwnerID:     5,
				ContentType: "text/html",
				SizeBytes:   1024,
			},
			key:     key,
			wantErr: ErrInvalidDocument,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			inspector := &mockDocumentInspector{
				result: tt.inspected,
				err:    tt.inspectErr,
			}

			reader := &mockVersionHeaderValidator{
				err: tt.headerErr,
			}

			verifier, err := NewDocumentVerifier(
				inspector,
				reader,
			)
			if err != nil {
				t.Fatal(err)
			}

			result, err := verifier.Verify(
				context.Background(),
				tt.request,
				tt.key,
			)

			if tt.wantErr != nil {
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf(
						"expected %v, got %v",
						tt.wantErr,
						err,
					)
				}

				if result != nil {
					t.Fatal("expected nil verified object")
				}
			} else {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}

				if result == nil {
					t.Fatal("expected verified object")
				}

				if result.ObjectKey != tt.key ||
					result.VersionID != "version-123" {
					t.Fatal("incorrect verified object")
				}
			}

			if inspector.called != tt.inspectCalled {
				t.Fatalf(
					"inspector called=%v, expected %v",
					inspector.called,
					tt.inspectCalled,
				)
			}

			if reader.called != tt.headerCalled {
				t.Fatalf(
					"header reader called=%v, expected %v",
					reader.called,
					tt.headerCalled,
				)
			}

			if reader.called {
				if reader.objectKey != tt.key {
					t.Fatal("incorrect header object key")
				}

				if reader.versionID != "version-123" {
					t.Fatal("incorrect header version ID")
				}
			}
		})
	}
}

func TestNewDocumentVerifier_InvalidConfiguration(t *testing.T) {
	tests := []struct {
		name      string
		inspector DocumentInspector
		reader    VersionHeaderValidator
	}{
		{
			name:   "missing inspector",
			reader: &mockVersionHeaderValidator{},
		},
		{
			name:      "missing header reader",
			inspector: &mockDocumentInspector{},
		},
		{
			name: "both missing",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			verifier, err := NewDocumentVerifier(
				tt.inspector,
				tt.reader,
			)

			if !errors.Is(err, ErrNotConfigured) {
				t.Fatalf(
					"expected ErrNotConfigured, got %v",
					err,
				)
			}

			if verifier != nil {
				t.Fatal("expected nil verifier")
			}
		})
	}
}
