package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"
)

// ErrEFOSDismissal: a dismissal without a motivo (or one over 500 characters), or of a
// status that isn't presunto or definitivo.
var ErrEFOSDismissal = errors.New("store: efos dismissal needs a motivo and a risky status")

// EFOSDismissals are the lista negra lines dismissed on projectID (#100 A.8), keyed by
// EFOSDismissalKey.
func (s *Store) EFOSDismissals(ctx context.Context, projectID int64) (map[string]bool, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT rfc, efos_status FROM efos_dismissals WHERE project_id = ?`, projectID)
	if err != nil {
		return nil, fmt.Errorf("store: efos dismissals of project %d: %w", projectID, err)
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var rfc, status string
		if err := rows.Scan(&rfc, &status); err != nil {
			return nil, err
		}
		out[EFOSDismissalKey(rfc, status)] = true
	}
	return out, rows.Err()
}

// EFOSDismissalKey identifies a dismissal: the RFC (any case) at an EFOS status.
func EFOSDismissalKey(rfc, status string) string {
	return strings.ToUpper(strings.TrimSpace(rfc)) + "|" + status
}

// DismissEFOS dismisses the lista negra line of rfc at status on projectID with its
// motivo, and notes it in the proyecto's history. Dismissing it twice is a no-op.
func (s *Store) DismissEFOS(ctx context.Context, projectID int64, rfc, status, reason string, userID int64) error {
	reason = strings.TrimSpace(reason)
	rfc = strings.ToUpper(strings.TrimSpace(rfc))
	if reason == "" || utf8.RuneCountInString(reason) > 500 || rfc == "" || (status != EFOSPresunto && status != EFOSDefinitivo) {
		return ErrEFOSDismissal
	}
	return s.inTx(ctx, "dismiss efos", func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO efos_dismissals (project_id, rfc, efos_status, reason, created_by)
			VALUES (?, ?, ?, ?, ?)`, projectID, rfc, status, reason, userID)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return nil
		}
		var who string
		if err := tx.QueryRowContext(ctx, `SELECT name FROM users WHERE id = ?`, userID).Scan(&who); err != nil {
			return err
		}
		note := fmt.Sprintf("Se descartó el aviso de lista negra del SAT de %s (%s), por %s.\nMotivo: %s", rfc, status, who, reason)
		return projectHistory(ctx, tx, projectID, userID, note)
	})
}
