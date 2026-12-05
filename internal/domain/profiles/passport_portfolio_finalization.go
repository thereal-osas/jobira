package profiles

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/rodrigueghenda/jobira/internal/platform/mediaupload"
)

type PassportPortfolioVerifier interface {
	VerifyPortfolioVersion(
		context.Context,
		string,
		uint,
		string,
		mediaupload.PortfolioVideoInspector,
	) (*mediaupload.VerifiedPortfolioObject, error)
}

type PassportPortfolioPromoter interface {
	PromotePortfolioVersion(
		context.Context,
		string,
		uint,
		*mediaupload.VerifiedPortfolioObject,
	) (string, error)

	DeletePortfolioFinal(
		context.Context,
		string,
		uint,
		string,
	) error

	DeletePortfolioPendingVersion(
		context.Context,
		string,
		uint,
		*mediaupload.VerifiedPortfolioObject,
	) error
}

type PassportPortfolioRegistrar interface {
	RegisterPromotedPortfolioMedia(
		context.Context,
		uint,
		uint,
		*mediaupload.VerifiedPortfolioObject,
		string,
		string,
	) (uint, error)
}

type PassportPortfolioFinalizer struct {
	repository PassportPortfolioRegistrar
	verifier   PassportPortfolioVerifier
	promoter   PassportPortfolioPromoter
	inspector  mediaupload.PortfolioVideoInspector
}

type PassportPortfolioFinalizeResult struct {
	MediaID         uint   `json:"media_id"`
	Format          string `json:"format"`
	DurationSeconds int    `json:"duration_seconds"`
	CleanupPending  bool   `json:"-"`
}

func NewPassportPortfolioFinalizer(
	repository PassportPortfolioRegistrar,
	verifier PassportPortfolioVerifier,
	promoter PassportPortfolioPromoter,
	inspector mediaupload.PortfolioVideoInspector,
) *PassportPortfolioFinalizer {
	return &PassportPortfolioFinalizer{
		repository: repository,
		verifier:   verifier,
		promoter:   promoter,
		inspector:  inspector,
	}
}

func (s *PassportPortfolioFinalizer) Finalize(
	ctx context.Context,
	ownerID, projectID uint,
	objectKey, aiUsage string,
) (PassportPortfolioFinalizeResult, error) {
	var result PassportPortfolioFinalizeResult

	if ownerID == 0 || projectID == 0 {
		return result, ErrPassportForbidden
	}

	if objectKey == "" {
		return result, ErrPassportMediaMetadata
	}

	if aiUsage != "none" &&
		aiUsage != "assisted_editing" &&
		aiUsage != "generated" {
		return result, ErrPassportPortfolioInvalid
	}

	if s.repository == nil ||
		s.verifier == nil ||
		s.promoter == nil {
		return result, errors.New(
			"portfolio storage unavailable",
		)
	}

	verified, err := s.verifier.VerifyPortfolioVersion(
		ctx,
		"users",
		ownerID,
		objectKey,
		s.inspector,
	)

	if err != nil {
		return result, err
	}

	if verified == nil ||
		verified.ObjectKey != objectKey {
		return result, ErrPassportMediaMetadata
	}

	finalKey, err := s.promoter.PromotePortfolioVersion(
		ctx,
		"users",
		ownerID,
		verified,
	)

	if err != nil {
		return result, err
	}

	mediaID, err :=
		s.repository.RegisterPromotedPortfolioMedia(
			ctx,
			ownerID,
			projectID,
			verified,
			finalKey,
			aiUsage,
		)

	if err != nil {
		// Known validation failures occur before commit.
		// Unexpected database errors may have an ambiguous
		// commit outcome and require storage reconciliation.
		safeToDelete :=
			errors.Is(err, ErrPassportForbidden) ||
				errors.Is(err, ErrPassportNotFound) ||
				errors.Is(err, ErrPassportPortfolioInvalid) ||
				errors.Is(err, ErrPassportMediaDuplicate) ||
				errors.Is(err, ErrPassportMediaOwnership) ||
				errors.Is(err, ErrPassportMediaMetadata) ||
				errors.Is(err, ErrPassportMediaLimit)

		if safeToDelete {
			cleanupCtx, cancel := context.WithTimeout(
				context.Background(),
				10*time.Second,
			)
			defer cancel()

			cleanupErr := s.promoter.DeletePortfolioFinal(
				cleanupCtx,
				"users",
				ownerID,
				finalKey,
			)

			if cleanupErr != nil {
				return result, errors.Join(
					err,
					fmt.Errorf(
						"portfolio cleanup failed: %w",
						cleanupErr,
					),
				)
			}
		}

		return result, err
	}

	result.MediaID = mediaID
	result.Format = verified.Metadata.Format
	result.DurationSeconds =
		verified.Metadata.DurationSeconds

	cleanupCtx, cancel := context.WithTimeout(
		context.Background(),
		10*time.Second,
	)
	defer cancel()

	if err := s.promoter.DeletePortfolioPendingVersion(
		cleanupCtx,
		"users",
		ownerID,
		verified,
	); err != nil {
		result.CleanupPending = true
	}

	return result, nil
}
