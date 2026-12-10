package jobs

import (
	"errors"

	"github.com/lib/pq"
)

var ErrJobPaymentHistoryProtected = errors.New(
	"job cannot be deleted because it has payment history",
)

func classifyJobDeletionError(err error) error {
	if err == nil {
		return nil
	}

	var pgErr *pq.Error

	if !errors.As(err, &pgErr) {
		return err
	}

	switch string(pgErr.Code) {
	case "23001", "23503":
		if pgErr.Constraint == "job_posting_payments_job_id_fkey" {
			return ErrJobPaymentHistoryProtected
		}
	}

	return err
}
