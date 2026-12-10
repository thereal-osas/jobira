package profilemedia

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/rodrigueghenda/jobira/internal/platform/mediaupload"
)

type FinalizeMediaRequest struct {
	ObjectKey string    `json:"object_key"`
	MediaType MediaType `json:"media_type"`
	Caption   string    `json:"caption"`
	SortOrder int       `json:"sort_order"`
}

type MediaVerifier interface {
	VerifyVersion(ctx context.Context, ownerType string, ownerID uint, objectKey string) (*mediaupload.VerifiedObject, error)
}

type MediaPromoter interface {
	PromoteVersion(ctx context.Context, ownerType string, ownerID uint, pendingKey string, verisionID string) (string, error)
	DeletePending(ctx context.Context, pendingKey string) error
	DeleteFinal(ctx context.Context, finalKey string) error
}

type FinalizationService struct {
	repo     Repository
	verifier MediaVerifier
	promoter MediaPromoter
	service  *Service
}

func NewFinalizationService(repo Repository, verifier MediaVerifier, promoter MediaPromoter) *FinalizationService {
	return &FinalizationService{
		repo:     repo,
		verifier: verifier,
		promoter: promoter,
		service:  NewService(repo),
	}
}

func (s *FinalizationService) ForUser(ctx context.Context, userID uint, req FinalizeMediaRequest) (*ProfileMedia, error) {
	if userID == 0 {
		return nil, ErrInvalidInput
	}

	if s.verifier == nil || s.promoter == nil {
		return nil, ErrUploadNotConfigured
	}

	if err := validateFinalizeRequest(req); err != nil {
		return nil, err
	}

	existing, err := s.existingUpload(
		ctx,
		"users",
		userID,
		req,
	)
	if err != nil {
		return nil, err
	}
	if existing != nil {
		return existing, nil
	}

	if !isValidUserMediaType(req.MediaType) {
		return nil, ErrInvalidMediaType
	}

	count, err := s.repo.CountByUserAndType(
		ctx,
		userID,
		req.MediaType,
	)
	if err != nil {
		return nil, err
	}

	if err := validateMediaLimit(req.MediaType, count); err != nil {
		return nil, err
	}

	verified, err := s.verifier.VerifyVersion(
		ctx, "users", userID, req.ObjectKey,
	)
	if err != nil {
		return nil, err
	}

	return s.finalize(
		ctx, "users", userID, nil, req, verified.VersionID)
}

func (s *FinalizationService) ForCompany(ctx context.Context, userID uint, companyID uint, req FinalizeMediaRequest) (*ProfileMedia, error) {
	if userID == 0 || companyID == 0 {
		return nil, ErrInvalidInput
	}

	if s.verifier == nil || s.promoter == nil {
		return nil, ErrUploadNotConfigured
	}

	if err := validateFinalizeRequest(req); err != nil {
		return nil, err
	}

	canManage, err := s.repo.CanManageCompany(ctx, userID, companyID)
	if err != nil {
		return nil, err
	}

	if !canManage {
		return nil, Errforbidden
	}

	if !isValidCompanyMediaType(req.MediaType) {
		return nil, ErrInvalidMediaType
	}

	existing, err := s.existingUpload(
		ctx,
		"companies",
		companyID,
		req,
	)
	if err != nil {
		return nil, err
	}
	if existing != nil {
		return existing, nil
	}

	count, err := s.repo.CountByCompanyAndType(
		ctx,
		companyID,
		req.MediaType,
	)
	if err != nil {
		return nil, err
	}

	if err := validateMediaLimit(req.MediaType, count); err != nil {
		return nil, err
	}

	verified, err := s.verifier.VerifyVersion(
		ctx, "companies", companyID, req.ObjectKey,
	)
	if err != nil {
		return nil, err
	}

	return s.finalize(ctx, "companies", companyID, &companyID, req, verified.VersionID)
}

func validateFinalizeRequest(req FinalizeMediaRequest) error {
	if strings.TrimSpace(req.ObjectKey) == "" || req.SortOrder < 0 {
		return ErrInvalidInput
	}

	switch req.MediaType {
	case MediaTypeProfilePhoto,
		MediaTypePortfolio,
		MediaTypePricing,
		MediaTypeCompanyLogo:
		return nil
	default:
		return ErrInvalidMediaType
	}
}

func (s *FinalizationService) finalize(ctx context.Context, ownerType string, ownerID uint, companyID *uint, req FinalizeMediaRequest, versionID string) (*ProfileMedia, error) {
	finalKey, err := s.promoter.PromoteVersion(
		ctx, ownerType, ownerID, req.ObjectKey, versionID,
	)
	if err != nil {
		return nil, err
	}

	media := &ProfileMedia{
		MediaType:       req.MediaType,
		URL:             "",
		StorageKey:      finalKey,
		SourceUploadKey: req.ObjectKey,
		Caption:         strings.TrimSpace(req.Caption),
		SortOrder:       req.SortOrder,
	}

	if companyID != nil {
		media.CompanyID = companyID
	} else {
		media.OwnerUserID = &ownerID
	}

	registrationRepo, ok := s.repo.(FinalizedMediaRepository)
	if !ok {
		cleanupErr := s.promoter.DeleteFinal(
			context.WithoutCancel(ctx),
			finalKey,
		)
		err := ErrUploadNotConfigured
		if cleanupErr != nil {
			return nil, errors.Join(err, cleanupErr)
		}
		return nil, err
	}

	registered, created, err := registrationRepo.RegisterFinalizedMedia(
		ctx,
		media,
	)

	if err != nil {
		cleanupErr := s.promoter.DeleteFinal(
			context.WithoutCancel(ctx),
			finalKey,
		)
		if cleanupErr != nil {
			return nil, errors.Join(
				err,
				fmt.Errorf("cleanup promoted object: %w", cleanupErr),
			)
		}
		return nil, err
	}

	if !created {
		// This request promoted a redundant copy.
		// Never delete the existing record's storage key.
		cleanupErr := s.promoter.DeleteFinal(
			context.WithoutCancel(ctx),
			finalKey,
		)
		if cleanupErr != nil {
			return nil, fmt.Errorf(
				"cleanup duplicate promoted object: %w",
				cleanupErr,
			)
		}

		return registered, nil
	}

	media = registered

	// pending cleanup failure does not invalidate a committed DB record.
	// A scheduled cleanup job should remove abandoned oending objects.
	_ = s.promoter.DeletePending(
		context.WithoutCancel(ctx),
		req.ObjectKey,
	)

	return media, nil
}

func (s *FinalizationService) existingUpload(ctx context.Context, ownerType string, ownerID uint, req FinalizeMediaRequest) (*ProfileMedia, error) {
	media, err := s.repo.GetBySourceUploadKey(ctx, req.ObjectKey)

	if errors.Is(err, ErrMediaNotFound) {
		return nil, nil
	}

	if err != nil {
		return nil, err
	}

	if media.MediaType != req.MediaType {
		return nil, ErrInvalidInput
	}

	switch ownerType {
	case "users":
		if media.OwnerUserID == nil || *media.OwnerUserID != ownerID {
			return nil, Errforbidden
		}

	case "companies":
		if media.CompanyID == nil || *media.CompanyID != ownerID {
			return nil, Errforbidden
		}
	default:
		return nil, ErrInvalidInput
	}

	return media, nil
}
