package verifications

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/rodrigueghenda/jobira/internal/platform/kycstorage"
)

type confirmationLookupMock struct {
	record      *kycstorage.UploadRecord
	err         error
	called      bool
	ownerType   string
	ownerID     uint
	requestedBy uint
}

func (m *confirmationLookupMock) GetPendingUpload(
	ctx context.Context, uploadID uint, ownerType string,
	ownerID uint, requestedBy uint,
) (*kycstorage.UploadRecord, error) {
	m.called = true
	m.ownerType = ownerType
	m.ownerID = ownerID
	m.requestedBy = requestedBy
	return m.record, m.err
}

type confirmationVerifierMock struct {
	result *kycstorage.VerifiedObject
	err    error
	called bool
}

func (m *confirmationVerifierMock) Verify(
	ctx context.Context,
	req kycstorage.UploadRequest,
	key string,
) (*kycstorage.VerifiedObject, error) {
	m.called = true
	return m.result, m.err
}

type confirmationWriterMock struct {
	err         error
	called      bool
	requestedBy uint
	versionID   string
}

func (m *confirmationWriterMock) MarkVerified(
	ctx context.Context,
	id uint,
	ownerType string,
	ownerID uint,
	requestedBy uint,
	key string,
	versionID string,
) error {
	m.called = true
	m.requestedBy = requestedBy
	m.versionID = versionID
	return m.err
}
func validPendingConfirmationRecord() *kycstorage.UploadRecord {
	now := time.Now()
	return &kycstorage.UploadRecord{
		ID:          7,
		OwnerType:   "users",
		OwnerID:     12,
		RequestedBy: 12,
		ObjectKey:   "kyc/users/12/0123456789abcdef0123456789abcdef.pdf",
		ContentType: "application/pdf",
		SizeBytes:   2048,
		Status:      kycstorage.UploadStatusPending,
		CreatedAt:   now.Add(-time.Minute),
		ExpiresAt:   now.Add(4 * time.Minute),
	}
}

func TestKYCConfirmation_PersonalSuccess(t *testing.T) {
	record := validPendingConfirmationRecord()
	lookup := &confirmationLookupMock{record: record}
	verifier := &confirmationVerifierMock{
		result: &kycstorage.VerifiedObject{
			ObjectKey: record.ObjectKey,
			VersionID: "version-123",
		},
	}
	writer := &confirmationWriterMock{}

	service := NewKYCUploadConfirmationService(
		lookup, verifier, writer, nil,
	)

	if err := service.ConfirmMine(context.Background(), 12, 7); err != nil {
		t.Fatal(err)
	}

	if !lookup.called || !verifier.called || !writer.called {
		t.Fatal("expected lookup, S3 verification and database update")
	}
	if lookup.ownerType != "users" ||
		lookup.ownerID != 12 ||
		lookup.requestedBy != 12 {
		t.Fatal("incorrect ownership parameters")
	}
	if writer.versionID != "version-123" {
		t.Fatal("S3 version ID was not persisted")
	}
}

func TestKYCConfirmation_RejectWrongOwner(t *testing.T) {
	record := validPendingConfirmationRecord()
	lookup := &confirmationLookupMock{record: record}
	verifier := &confirmationVerifierMock{}
	writer := &confirmationWriterMock{}

	service := NewKYCUploadConfirmationService(
		lookup, verifier, writer, nil,
	)

	err := service.ConfirmMine(context.Background(), 99, 7)

	if !errors.Is(err, kycstorage.ErrInvalidUploadRecord) {
		t.Fatalf("expected ownership rejection, got %v", err)
	}
	if verifier.called || writer.called {
		t.Fatal("unauthorised upload reached S3 or database transition")
	}
}

func TestKYCConfirmation_RejectFailedS3Verification(t *testing.T) {
	lookup := &confirmationLookupMock{
		record: validPendingConfirmationRecord(),
	}
	verifier := &confirmationVerifierMock{
		err: kycstorage.ErrDocumentNotVerified,
	}
	writer := &confirmationWriterMock{}

	service := NewKYCUploadConfirmationService(
		lookup, verifier, writer, nil,
	)

	err := service.ConfirmMine(context.Background(), 12, 7)

	if !errors.Is(err, kycstorage.ErrDocumentNotVerified) {
		t.Fatalf("expected S3 verification failure, got %v", err)
	}
	if writer.called {
		t.Fatal("unverified document was marked verified")
	}
}

func TestKYCConfirmation_RejectWrongS3Object(t *testing.T) {
	record := validPendingConfirmationRecord()
	lookup := &confirmationLookupMock{record: record}
	verifier := &confirmationVerifierMock{
		result: &kycstorage.VerifiedObject{
			ObjectKey: "kyc/users/12/other.pdf",
			VersionID: "version-123",
		},
	}
	writer := &confirmationWriterMock{}

	service := NewKYCUploadConfirmationService(
		lookup, verifier, writer, nil,
	)

	err := service.ConfirmMine(context.Background(), 12, 7)

	if !errors.Is(err, kycstorage.ErrDocumentNotVerified) {
		t.Fatalf("expected object mismatch rejection, got %v", err)
	}
	if writer.called {
		t.Fatal("wrong S3 object was marked verified")
	}
}

func TestKYCConfirmation_RejectDatabaseTransition(t *testing.T) {
	record := validPendingConfirmationRecord()
	lookup := &confirmationLookupMock{record: record}
	verifier := &confirmationVerifierMock{
		result: &kycstorage.VerifiedObject{
			ObjectKey: record.ObjectKey,
			VersionID: "version-123",
		},
	}
	writer := &confirmationWriterMock{
		err: kycstorage.ErrUploadTransition,
	}

	service := NewKYCUploadConfirmationService(
		lookup, verifier, writer, nil,
	)

	err := service.ConfirmMine(context.Background(), 12, 7)

	if !errors.Is(err, kycstorage.ErrUploadTransition) {
		t.Fatalf("expected transition rejection, got %v", err)
	}
}

func TestKYCConfirmation_RejectCompanyWithoutAuthorizer(t *testing.T) {
	lookup := &confirmationLookupMock{}
	verifier := &confirmationVerifierMock{}
	writer := &confirmationWriterMock{}

	service := NewKYCUploadConfirmationService(
		lookup, verifier, writer, nil,
	)

	err := service.ConfirmForCompany(
		context.Background(), 20, 12, 7,
	)

	if !errors.Is(err, ErrForbidden) {
		t.Fatalf("expected forbidden, got %v", err)
	}
	if lookup.called || verifier.called || writer.called {
		t.Fatal("company upload accessed without authorisation")
	}
}

func TestKYCConfirmation_RejectCompanyWithoutPermission(t *testing.T) {
	authorizer := &MockCompanyVerificationAuthorizer{
		allowed: false,
	}
	lookup := &confirmationLookupMock{}
	verifier := &confirmationVerifierMock{}
	writer := &confirmationWriterMock{}

	service := NewKYCUploadConfirmationService(
		lookup, verifier, writer, authorizer,
	)

	err := service.ConfirmForCompany(
		context.Background(), 20, 12, 7,
	)

	if !errors.Is(err, ErrForbidden) {
		t.Fatalf("expected forbidden, got %v", err)
	}
	if !authorizer.called ||
		authorizer.lastCompanyID != 20 ||
		authorizer.lastUserID != 12 {
		t.Fatal("company authorisation was not checked correctly")
	}
	if lookup.called || verifier.called || writer.called {
		t.Fatal("unauthorised company upload reached confirmation")
	}
}
