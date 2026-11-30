package bookings

import (
	"context"
	"database/sql"
	"errors"
)

var ErrRateAgreementNotFound = errors.New("booking rate agreement not found")
var ErrRateAgreementConflict = errors.New("booking rate agreement conflict")

type RateAgreementRepository interface {
	GetByBookingID(ctx context.Context, bookingID uint) (*RateAgreement, error)
	Upsert(ctx context.Context, bookingID uint, userID uint, expectedVersion int, req UpsertRateAgreementRequest) (*RateAgreement, error)
	Approve(ctx context.Context, bookingID uint, userID uint, expectedVersion int) (*RateAgreement, error)
}

type SQLRateAgreementRepository struct {
	db *sql.DB
}

func NewSQLRateAgreementRepository(db *sql.DB) *SQLRateAgreementRepository {
	return &SQLRateAgreementRepository{db: db}
}
