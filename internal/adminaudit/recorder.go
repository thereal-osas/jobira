package adminaudit

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"
)

var ErrInvalidEntry = errors.New("invalid audit entry")

type Entry struct {
	AdminUserID   uint
	Action        string
	TargetType    string
	TargetID      uint
	Reason        string
	PreviousState map[string]string
	NewState      map[string]string
}

func Record(ctx context.Context, tx *sql.Tx, entry Entry) error {
	entry.Action = strings.TrimSpace(entry.Action)
	entry.TargetType = strings.TrimSpace(entry.TargetType)
	entry.Reason = strings.TrimSpace(entry.Reason)

	if tx == nil ||
		entry.AdminUserID == 0 ||
		entry.TargetID == 0 ||
		entry.Action == "" ||
		entry.TargetType == "" ||
		utf8.RuneCountInString(entry.Reason) > 2000 {
		return ErrInvalidEntry
	}

	previous, err := encodeState(entry.PreviousState)
	if err != nil {
		return err
	}

	next, err := encodeState(entry.NewState)
	if err != nil {
		return err
	}

	_, err = tx.ExecContext(
		ctx,
		`
        INSERT INTO admin_audit_logs (
            admin_user_id,
            action,
            target_type,
            target_id,
            reason,
            previous_state,
            new_state
        )
        VALUES ($1, $2, $3, $4, $5, $6::jsonb, $7::jsonb)
        `,
		entry.AdminUserID,
		entry.Action,
		entry.TargetType,
		entry.TargetID,
		entry.Reason,
		previous,
		next,
	)
	if err != nil {
		return fmt.Errorf("record administrative audit: %w", err)
	}

	return nil
}

func encodeState(state map[string]string) (string, error) {
	if state == nil {
		return "{}", nil
	}

	data, err := json.Marshal(state)
	if err != nil {
		return "", fmt.Errorf("encode audit state: %w", err)
	}

	return string(data), nil
}
