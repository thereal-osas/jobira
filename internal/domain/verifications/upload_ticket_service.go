package verifications

import (
	"context"
	"errors"
	"net/url"
	"strings"
	"time"

	"github.com/rodrigueghenda/jobira/internal/platform/kycstorage"
)

var ErrKYCUploadNotConfigured = errors.New("KYC upload service not configured")

type KYCUploadTicketIssuer interface {
	CreateUploadTicket(
		ctx context.Context,
		req kycstorage.UploadRequest,
	) (*kycstorage.UploadTicket, error)
}

type KYCPendingUploadRepository interface {
	CreatePending(ctx context.Context, record *kycstorage.UploadRecord) error
}

type KYCUploadTicketResult struct {
	UploadID    uint      `json:"upload_id"`
	UploadURL   string    `json:"upload_url"`
	ContentType string    `json:"content_type"`
	ExpiresAt   time.Time `json:"expires_at"`
}

type KYCUploadTicketService struct {
	issuer            KYCUploadTicketIssuer
	repo              KYCPendingUploadRepository
	companyAuthorizer CompnayVerificationAuthorizer
}

func NewKYCUploadTicketService(
	issuer KYCUploadTicketIssuer,
	repo KYCPendingUploadRepository,
	authorizer CompnayVerificationAuthorizer,
) *KYCUploadTicketService {
	return &KYCUploadTicketService{
		issuer:            issuer,
		repo:              repo,
		companyAuthorizer: authorizer,
	}
}

func (s *KYCUploadTicketService) CreateMine(
	ctx context.Context,
	userID uint,
	contentType string,
	sizeBytes int64,
) (*KYCUploadTicketResult, error) {
	if userID == 0 {
		return nil, ErrInvalidInput
	}

	return s.create(
		ctx,
		"users",
		userID,
		userID,
		contentType,
		sizeBytes,
	)
}

func (s *KYCUploadTicketService) CreateForCompany(
	ctx context.Context,
	companyID uint,
	submittedBy uint,
	contentType string,
	sizeBytes int64,
) (*KYCUploadTicketResult, error) {
	if companyID == 0 || submittedBy == 0 {
		return nil, ErrInvalidInput
	}

	if s == nil || s.companyAuthorizer == nil {
		return nil, ErrForbidden
	}

	allowed, err := s.companyAuthorizer.CanManageCompany(
		ctx,
		companyID,
		submittedBy,
	)
	if err != nil {
		return nil, err
	}
	if !allowed {
		return nil, ErrForbidden
	}

	return s.create(
		ctx,
		"companies",
		companyID,
		submittedBy,
		contentType,
		sizeBytes,
	)
}

func (s *KYCUploadTicketService) create(
	ctx context.Context,
	ownerType string,
	ownerID uint,
	requestedBy uint,
	contentType string,
	sizeBytes int64,
) (*KYCUploadTicketResult, error) {
	if s == nil || s.issuer == nil || s.repo == nil {
		return nil, ErrKYCUploadNotConfigured
	}

	req := kycstorage.UploadRequest{
		OwnerType:   ownerType,
		OwnerID:     ownerID,
		ContentType: strings.ToLower(strings.TrimSpace(contentType)),
		SizeBytes:   sizeBytes,
	}

	if err := kycstorage.ValidateUploadRequest(req); err != nil {
		return nil, err
	}

	ticket, err := s.issuer.CreateUploadTicket(ctx, req)
	if err != nil {
		return nil, err
	}
	if ticket == nil {
		return nil, kycstorage.ErrInvalidDocument
	}

	parsedURL, err := url.Parse(ticket.UploadURL)
	if err != nil ||
		parsedURL.Scheme != "https" ||
		parsedURL.Host == "" ||
		parsedURL.User != nil {
		return nil, kycstorage.ErrInvalidDocument
	}

	now := time.Now()
	if ticket.ContentType != req.ContentType ||
		!ticket.ExpiresAt.After(now) ||
		ticket.ExpiresAt.After(now.Add(kycstorage.UploadURLTTL+time.Second)) {
		return nil, kycstorage.ErrInvalidDocument
	}

	if err := kycstorage.ValidateObjectKey(
		ownerType,
		ownerID,
		ticket.ObjectKey,
	); err != nil {
		return nil, err
	}

	record := &kycstorage.UploadRecord{
		OwnerType:   ownerType,
		OwnerID:     ownerID,
		RequestedBy: requestedBy,
		ObjectKey:   ticket.ObjectKey,
		ContentType: req.ContentType,
		SizeBytes:   sizeBytes,
		Status:      kycstorage.UploadStatusPending,
		ExpiresAt:   ticket.ExpiresAt,
	}

	if err := s.repo.CreatePending(ctx, record); err != nil {
		return nil, err
	}

	if record.ID == 0 {
		return nil, kycstorage.ErrInvalidUploadRecord
	}

	return &KYCUploadTicketResult{
		UploadID:    record.ID,
		UploadURL:   ticket.UploadURL,
		ContentType: req.ContentType,
		ExpiresAt:   ticket.ExpiresAt,
	}, nil
}
