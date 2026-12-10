package subscriptionaccess

import (
	"context"
	"database/sql"
)

type transactionExecutor interface {
	ExecContext(
		context.Context,
		string,
		...any,
	) (sql.Result, error)

	QueryRowContext(
		context.Context,
		string,
		...any,
	) *sql.Row
}

var _ transactionExecutor = (*sql.DB)(nil)
var _ transactionExecutor = (*sql.Tx)(nil)

func NewTransactionalSQLRepository(tx *sql.Tx) *SQLRepository {
	return &SQLRepository{db: tx}
}

func EnsureApplicationAccessInTransaction(
	ctx context.Context,
	tx *sql.Tx,
	userID uint,
) error {
	if tx == nil || userID == 0 {
		return ErrInvalidInput
	}

	if err := ctx.Err(); err != nil {
		return err
	}

	repo := NewTransactionalSQLRepository(tx)

	status, err := repo.GetCleanerAccessStatus(ctx, userID)
	if err != nil {
		return err
	}

	return classifyApplicationAllowance(status)
}
