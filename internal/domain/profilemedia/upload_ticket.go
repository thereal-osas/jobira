package profilemedia

import (
	"context"
	"errors"

	"github.com/rodrigueghenda/jobira/internal/platform/mediaupload"
)

var ErrUploadNotConfigured = errors.New("media uploads not configured")

type UploadTicketIssuer interface {
	CreateUploadTicket(
		ctx context.Context,
		req mediaupload.UploadRequest,
	) (*mediaupload.UploadTicket, error)
}

type CreateUploadTicketRequest struct {
	ContentType string `json:"content-type"`
	SizeBytes   int64  `json:"size_bytes"`
}

type UploadTicketsService struct {
	repo   Repository
	issuer UploadTicketIssuer
}

func NewUploadTicketService(
	repo Repository,
	issuer UploadTicketIssuer,
) *UploadTicketsService {
	return &UploadTicketsService{
		repo:   repo,
		issuer: issuer,
	}
}
func (s *UploadTicketsService) ForUser(
	ctx context.Context,
	userID uint,
	req CreateUploadTicketRequest,
) (*mediaupload.UploadTicket, error) {
	if userID == 0 {
		return nil, ErrInvalidInput
	}

	if s.issuer == nil {
		return nil, ErrUploadNotConfigured
	}

	return s.issuer.CreateUploadTicket(
		ctx,
		mediaupload.UploadRequest{
			OwnerType:   "users",
			OwnerID:     userID,
			ContentType: req.ContentType,
			SizeBytes:   req.SizeBytes,
		},
	)
}

func (s *UploadTicketsService) ForCompany(
	ctx context.Context,
	userID uint,
	companyID uint,
	req CreateUploadTicketRequest,
) (*mediaupload.UploadTicket, error) {
	if userID == 0 || companyID == 0 {
		return nil, ErrInvalidInput
	}

	canManage, err := s.repo.CanManageCompany(
		ctx,
		userID,
		companyID,
	)
	if err != nil {
		return nil, err
	}
	if !canManage {
		return nil, Errforbidden
	}
	if s.issuer == nil {
		return nil, ErrUploadNotConfigured
	}

	return s.issuer.CreateUploadTicket(
		ctx,
		mediaupload.UploadRequest{
			OwnerType:   "companies",
			OwnerID:     companyID,
			ContentType: req.ContentType,
			SizeBytes:   req.SizeBytes,
		},
	)
}
