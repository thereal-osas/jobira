package verifications

import (
	"context"
	"database/sql"
	"errors"
	"log"
	"net/http"
	"time"

	"github.com/rodrigueghenda/jobira/internal/adminaudit"
	"github.com/rodrigueghenda/jobira/internal/platform/kycstorage"
	"github.com/rodrigueghenda/jobira/internal/security/identity"
	"github.com/rodrigueghenda/jobira/internal/transport/http/response"
)

// DocumentLinker makes a short-lived link to a stored document.
type DocumentLinker interface {
	CreateDownloadLink(
		ctx context.Context,
		record kycstorage.UploadRecord,
	) (string, time.Time, error)
}

type documentOpener interface {
	RecordDocumentView(
		ctx context.Context,
		requestID uint,
		adminID uint,
	) (*kycstorage.UploadRecord, error)
}

type DocumentLink struct {
	URL         string    `json:"url"`
	ContentType string    `json:"content_type"`
	ExpiresAt   time.Time `json:"expires_at"`
}

func (s *Service) SetDocumentLinker(linker DocumentLinker) {
	s.documentLinker = linker
}

// OpenDocument gives a reviewing admin a link to the document behind a
// request. Every view is written to the admin audit log first.
func (s *Service) OpenDocument(
	ctx context.Context,
	requestID uint,
	adminID uint,
) (*DocumentLink, error) {
	if requestID == 0 || adminID == 0 {
		return nil, ErrInvalidInput
	}

	opener, ok := s.repo.(documentOpener)
	if !ok || s.documentLinker == nil {
		return nil, ErrDocumentStorageUnavailable
	}

	record, err := opener.RecordDocumentView(ctx, requestID, adminID)
	if err != nil {
		return nil, err
	}

	link, expiresAt, err := s.documentLinker.CreateDownloadLink(ctx, *record)
	if err != nil {
		return nil, err
	}

	return &DocumentLink{
		URL:         link,
		ContentType: record.ContentType,
		ExpiresAt:   expiresAt,
	}, nil
}

// RecordDocumentView finds the stored document for a request and records who
// opened it, in one transaction.
func (r *SQLRepository) RecordDocumentView(
	ctx context.Context,
	requestID uint,
	adminID uint,
) (*kycstorage.UploadRecord, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	var verificationType string
	var uploadID sql.NullInt64

	err = tx.QueryRowContext(ctx, `
        SELECT verification_type, kyc_upload_id
        FROM verification_requests
        WHERE id = $1
    `, requestID).Scan(&verificationType, &uploadID)

	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrVerificationNotFound
	}
	if err != nil {
		return nil, err
	}
	if !uploadID.Valid {
		return nil, ErrDocumentUnavailable
	}

	var record kycstorage.UploadRecord

	err = tx.QueryRowContext(ctx, `
        SELECT id, owner_type, owner_id, requested_by,
               object_key, content_type, size_bytes,
               COALESCE(version_id, ''), status, expires_at, created_at
        FROM kyc_uploads
        WHERE id = $1
    `, uploadID.Int64).Scan(
		&record.ID,
		&record.OwnerType,
		&record.OwnerID,
		&record.RequestedBy,
		&record.ObjectKey,
		&record.ContentType,
		&record.SizeBytes,
		&record.VersionID,
		&record.Status,
		&record.ExpiresAt,
		&record.CreatedAt,
	)
	if err != nil {
		return nil, err
	}

	err = adminaudit.Record(ctx, tx, adminaudit.Entry{
		AdminUserID: adminID,
		Action:      "verification.document_view",
		TargetType:  "verification_request",
		TargetID:    requestID,
		NewState: map[string]string{
			"verification_type": verificationType,
		},
	})
	if err != nil {
		return nil, err
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}

	return &record, nil
}

func (h *Handler) OpenDocument(w http.ResponseWriter, r *http.Request) {
	currentUser, err := identity.FromContext(r.Context())
	if err != nil {
		response.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	requestID, err := parseIDParam(r, "requestID")
	if err != nil {
		response.Error(w, http.StatusBadRequest, "invalid verification request id")
		return
	}

	link, err := h.service.OpenDocument(r.Context(), requestID, currentUser.UserID)

	switch {
	case errors.Is(err, ErrVerificationNotFound),
		errors.Is(err, ErrDocumentUnavailable):
		response.Error(w, http.StatusNotFound, err.Error())

	case errors.Is(err, ErrDocumentStorageUnavailable):
		response.Error(w, http.StatusServiceUnavailable, err.Error())

	case err != nil:
		log.Printf("open verification document %d: %v", requestID, err)
		response.Error(w, http.StatusInternalServerError, "could not open the document")

	default:
		w.Header().Set("Cache-Control", "no-store")
		response.JSON(w, http.StatusOK, link)
	}
}
