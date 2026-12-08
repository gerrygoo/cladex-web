package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

// MaxCreditDays is the most days of credit a proyecto takes (ten years), to catch a typo.
const MaxCreditDays = 3650

// ErrProjectPaid is returned when changing the condiciones de pago of a proyecto that is
// already Pagado.
var ErrProjectPaid = errors.New("store: project is already paid")

// SetCreditTerms sets an en curso proyecto's condiciones de pago (#91): days of credit, or
// 0 for Contado. The history says what changed, who did it and when; saving what it
// already has writes nothing. Who may do it (the admins, #92) is the caller's decision. A proyecto already Pagado is ErrProjectPaid; any other stage, or a number of
// days out of range, ErrBadTransition.
func (s *Store) SetCreditTerms(ctx context.Context, projectID, userID int64, days int) error {
	if days < 0 || days > MaxCreditDays {
		return ErrBadTransition
	}
	return s.inTx(ctx, "set credit terms", func(tx *sql.Tx) error {
		var old int
		var cobro string
		err := tx.QueryRowContext(ctx, `
			SELECT COALESCE(p.credit_days, 0), ps.cobro FROM projects p
			JOIN project_states ps ON ps.project_id = p.id
			WHERE p.id = ? AND p.status = 'en_curso'`, projectID).Scan(&old, &cobro)
		if err == sql.ErrNoRows {
			return ErrBadTransition
		}
		if err != nil {
			return err
		}
		if cobro == CobroPagado {
			return ErrProjectPaid
		}
		if days == old {
			return nil
		}
		if _, err := tx.ExecContext(ctx, `UPDATE projects SET credit_days = NULLIF(?, 0) WHERE id = ?`, days, projectID); err != nil {
			return err
		}
		// A factura already validated carries the old terms in its frozen request (#92):
		// it goes back to borrador, as when its draft is edited.
		if _, err := tx.ExecContext(ctx, `
			UPDATE comprobantes SET status = 'borrador', request = NULL, request_sha256 = NULL,
				updated_at = strftime('%Y-%m-%dT%H:%M:%fZ', 'now')
			WHERE project_id = ? AND tipo = 'factura' AND status IN ('lista', 'rechazada')`, projectID); err != nil {
			return err
		}
		var name string
		if err := tx.QueryRowContext(ctx, `SELECT name FROM users WHERE id = ?`, userID).Scan(&name); err != nil {
			return err
		}
		quoteID, _, err := currentQuote(ctx, tx, projectID)
		if err != nil {
			return err
		}
		terms := "contado"
		if days > 0 {
			terms = "crédito " + DaysText(days)
		}
		return addProjectComment(ctx, tx, quoteID, userID, fmt.Sprintf("Condiciones de pago: %s, registrado por %s el %s.",
			terms, name, dayText(time.Now().In(mexicoCity).Format("2006-01-02"))))
	})
}

// DaysText is a number of days in words: "1 día", "30 días".
func DaysText(days int) string {
	if days == 1 {
		return "1 día"
	}
	return fmt.Sprintf("%d días", days)
}

// MaxCondicionesComerciales is how long a factura's condiciones comerciales may be, in
// characters (#92): with the credit terms before it, the CFDI's CondicionesDePago stays
// under the SAT's 1,000.
const MaxCondicionesComerciales = 500

// CleanCondiciones is text as it may go in a CFDI attribute: one line, its spaces
// collapsed, and without "|", which the SAT doesn't allow in CondicionesDePago.
func CleanCondiciones(s string) string {
	return strings.Join(strings.Fields(strings.ReplaceAll(s, "|", " ")), " ")
}
