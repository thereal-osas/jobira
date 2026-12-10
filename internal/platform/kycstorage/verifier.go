package kycstorage

import (
	"context"
	"errors"
)

type DocumentInspector interface {
	InspectDocument(
		ctx context.Context,
		req UploadRequest,
		objectKey string,
	) (*VerifiedObject, error)
}

type VersionHeaderValidator interface {
	ValidateDocumentVersionHeader(
		ctx context.Context,
		req UploadRequest,
		objectKey string,
		versionID string,
	) error
}

type DocumentVerifier struct {
	inspector DocumentInspector
	reader    VersionHeaderValidator
}

func NewDocumentVerifier(
	inspector DocumentInspector,
	reader VersionHeaderValidator,
) (*DocumentVerifier, error) {
	if inspector == nil || reader == nil {
		return nil, ErrNotConfigured
	}

	return &DocumentVerifier{
		inspector: inspector,
		reader:    reader,
	}, nil
}

func (v *DocumentVerifier) Verify(
	ctx context.Context,
	req UploadRequest,
	objectKey string,
) (*VerifiedObject, error) {
	if err := ValidateUploadRequest(req); err != nil {
		return nil, err
	}

	if err := ValidateObjectKey(
		req.OwnerType,
		req.OwnerID,
		objectKey,
	); err != nil {
		return nil, err
	}

	verified, err := v.inspector.InspectDocument(
		ctx,
		req,
		objectKey,
	)
	if err != nil {
		return nil, err
	}

	if verified == nil ||
		verified.ObjectKey != objectKey ||
		verified.VersionID == "" ||
		verified.VersionID == "null" {
		return nil, ErrDocumentNotVerified
	}

	if err := v.reader.ValidateDocumentVersionHeader(
		ctx,
		req,
		verified.ObjectKey,
		verified.VersionID,
	); err != nil {
		return nil, errors.Join(
			ErrDocumentNotVerified,
			err,
		)
	}

	return verified, nil
}
