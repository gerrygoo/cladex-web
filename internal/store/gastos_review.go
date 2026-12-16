package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/gerrygoo/cladex-web/internal/money"
)

// Gasto history event kinds (gasto_eventos.kind).
const (
	EventoSubido        = "subido"
	EventoBloqueado     = "bloqueado"
	EventoPorConfirmar  = "por_confirmar"
	EventoSinRefacturar = "sin_refacturar"
	EventoRefacturacion = "refacturacion"
	EventoFormaDistinta = "forma_distinta"
	EventoReemplazado   = "reemplazado"
	EventoAprobado      = "aprobado"
	EventoRechazado     = "rechazado"
	EventoCorregido     = "corregido"
	EventoEliminado     = "eliminado"
	EventoReembolsado   = "reembolsado"
)

// GastoEvento is one line of the gastos' history (#96 §8).
type GastoEvento struct {
	ID         int64
	GastoID    int64
	Kind       string
	Detail     string
	Month      string
	AfterClose bool
	UserName   string
	CreatedAt  string
}

// gastoEvent adds a line to the history, for gasto gastoID and/or intento intentoID (0 for
// none), of month (YYYY-MM): after_close says whether it was already closed on today.
func gastoEvent(ctx context.Context, tx *sql.Tx, gastoID, intentoID int64, kind, detail, month, today string, userID int64) error {
	var g, i any
	if gastoID != 0 {
		g = gastoID
	}
	if intentoID != 0 {
		i = intentoID
	}
	_, err := tx.ExecContext(ctx, `
		INSERT INTO gasto_eventos (gasto_id, intento_id, kind, detail, month, after_close, user_id) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		g, i, kind, detail, month, MonthClosed(month, today), userID)
	return err
}

// gastoName names a gasto in the history: "GASOLINERA QRO, $580.00 MXN del 10/12/2026".
func gastoName(emisor string, total money.Centavos, moneda, issued string) string {
	return fmt.Sprintf("%s, %s %s del %s", emisor, total.String(), moneda, dayText(issued))
}

// GastoEventos is the history: of gasto id (0 for every gasto), or of month (YYYY-MM, ""
// for every month), oldest first.
func (s *Store) GastoEventos(ctx context.Context, gastoID int64, month string) ([]GastoEvento, error) {
	where, args := "1 = 1", []any{}
	if gastoID != 0 {
		where += " AND (e.gasto_id = ? OR e.intento_id IN (SELECT id FROM gasto_intentos WHERE gasto_id = ? OR resolved_gasto_id = ?))"
		args = append(args, gastoID, gastoID, gastoID)
	}
	if month != "" {
		where += " AND e.month = ?"
		args = append(args, month)
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT e.id, COALESCE(e.gasto_id, 0), e.kind, e.detail, e.month, e.after_close, u.name, e.created_at
		FROM gasto_eventos e JOIN users u ON u.id = e.user_id
		WHERE `+where+` ORDER BY e.id`, args...)
	if err != nil {
		return nil, fmt.Errorf("store: gasto eventos: %w", err)
	}
	defer rows.Close()
	var out []GastoEvento
	for rows.Next() {
		var e GastoEvento
		if err := rows.Scan(&e.ID, &e.GastoID, &e.Kind, &e.Detail, &e.Month, &e.AfterClose, &e.UserName, &e.CreatedAt); err != nil {
			return nil, fmt.Errorf("store: gasto eventos: %w", err)
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// gastoForUpdate reads what the actions check of gasto id, in tx; ErrBadTransition if it
// is gone (deleted or replaced included).
func gastoForUpdate(ctx context.Context, tx *sql.Tx, id int64) (g Gasto, err error) {
	var reembolsado sql.NullString
	err = tx.QueryRowContext(ctx, `
		SELECT id, status, pagado_con, COALESCE(forma_pago, ''), categoria, COALESCE(comentario, ''), emisor_nombre, total,
			moneda, issued_on, reembolsado_on, created_by
		FROM gastos WHERE id = ? AND deleted_at IS NULL AND replaced_by IS NULL`, id).
		Scan(&g.ID, &g.Status, &g.PagadoCon, &g.FormaPago, &g.Categoria, &g.Comentario, &g.EmisorNombre, &g.Total,
			&g.Moneda, &g.IssuedOn, &reembolsado, &g.CreatedBy)
	if errors.Is(err, sql.ErrNoRows) {
		return g, ErrBadTransition
	}
	g.ReembolsadoOn = reembolsado.String
	return g, err
}

// ApproveGasto approves gasto id, pendiente or rechazado, as userID (who has the gastos
// permission). ErrBadTransition if it is already approved or gone.
func (s *Store) ApproveGasto(ctx context.Context, id, userID int64) error {
	return s.inTx(ctx, "approve gasto", func(tx *sql.Tx) error {
		g, err := gastoForUpdate(ctx, tx, id)
		if err != nil {
			return err
		}
		if g.Status == GastoAprobado {
			return ErrBadTransition
		}
		if _, err := tx.ExecContext(ctx, `
			UPDATE gastos SET status = ?, reviewed_by = ?, reviewed_at = strftime('%Y-%m-%dT%H:%M:%fZ', 'now'), rechazo_motivo = NULL
			WHERE id = ?`, GastoAprobado, userID, id); err != nil {
			return err
		}
		return gastoEvent(ctx, tx, id, 0, EventoAprobado, "Aprobó el gasto de "+gastoName(g.EmisorNombre, g.Total, g.Moneda, g.IssuedOn)+".",
			g.Month(), MexicoCityToday(), userID)
	})
}

// RejectGasto rejects gasto id, pendiente or aprobado and not reembolsado, with motivo.
func (s *Store) RejectGasto(ctx context.Context, id, userID int64, motivo string) error {
	motivo = strings.TrimSpace(motivo)
	if motivo == "" || len([]rune(motivo)) > MaxGastoComment {
		return manualErr("Escribe por qué se rechaza (hasta %d caracteres).", MaxGastoComment)
	}
	return s.inTx(ctx, "reject gasto", func(tx *sql.Tx) error {
		g, err := gastoForUpdate(ctx, tx, id)
		if err != nil {
			return err
		}
		if g.Status == GastoRechazado || g.ReembolsadoOn != "" {
			return ErrBadTransition
		}
		if _, err := tx.ExecContext(ctx, `
			UPDATE gastos SET status = ?, reviewed_by = ?, reviewed_at = strftime('%Y-%m-%dT%H:%M:%fZ', 'now'), rechazo_motivo = ?
			WHERE id = ?`, GastoRechazado, userID, motivo, id); err != nil {
			return err
		}
		return gastoEvent(ctx, tx, id, 0, EventoRechazado, "Rechazó el gasto de "+gastoName(g.EmisorNombre, g.Total, g.Moneda, g.IssuedOn)+": "+motivo,
			g.Month(), MexicoCityToday(), userID)
	})
}

// MarkReembolsado records that gasto id's uploader was paid back on day, with its
// comprobante (optional). Only an approved gasto paid with their own money, once.
func (s *Store) MarkReembolsado(ctx context.Context, id, userID int64, day string, file *NewFile) error {
	if _, err := time.Parse("2006-01-02", day); err != nil {
		return manualErr("Escribe la fecha del reembolso.")
	}
	if day > MexicoCityToday() {
		return manualErr("La fecha del reembolso no puede ser futura.")
	}
	return s.inTx(ctx, "mark reembolsado", func(tx *sql.Tx) error {
		g, err := gastoForUpdate(ctx, tx, id)
		if err != nil {
			return err
		}
		if !g.OwnMoney() || g.Status != GastoAprobado || g.ReembolsadoOn != "" {
			return ErrBadTransition
		}
		var name, data any
		if file != nil && len(file.Data) > 0 {
			name, data = file.Filename, file.Data
		}
		if _, err := tx.ExecContext(ctx, `
			UPDATE gastos SET reembolsado_on = ?, reembolso_by = ?, reembolso_file_name = ?, reembolso_file = ? WHERE id = ?`,
			day, userID, name, data, id); err != nil {
			return err
		}
		var who string
		if err := tx.QueryRowContext(ctx, `SELECT name FROM users WHERE id = ?`, g.CreatedBy).Scan(&who); err != nil {
			return err
		}
		return gastoEvent(ctx, tx, id, 0, EventoReembolsado, fmt.Sprintf("Marcó como reembolsado a %s el gasto de %s; pagado el %s.",
			who, gastoName(g.EmisorNombre, g.Total, g.Moneda, g.IssuedOn), dayText(day)), g.Month(), MexicoCityToday(), userID)
	})
}

// CorrectGasto changes what was typed of gasto id: its categoría, how it was paid and its
// comment (the factura's amounts never change). A new answer to "¿Cómo pagaste?" is
// compared with the factura again: matching now completes its refacturación, not matching
// opens one. Not once reembolsado.
func (s *Store) CorrectGasto(ctx context.Context, id, userID int64, categoria, pagadoCon, comentario string) error {
	if _, ok := GastoCategoriaLabels[categoria]; !ok {
		return manualErr("Elige la categoría del gasto.")
	}
	if _, ok := GastoPagoLabels[pagadoCon]; !ok {
		return manualErr("Elige cómo se pagó.")
	}
	comentario = strings.TrimSpace(comentario)
	if len([]rune(comentario)) > MaxGastoComment {
		return manualErr("El comentario puede tener hasta %d caracteres.", MaxGastoComment)
	}
	return s.inTx(ctx, "correct gasto", func(tx *sql.Tx) error {
		g, err := gastoForUpdate(ctx, tx, id)
		if err != nil {
			return err
		}
		if g.ReembolsadoOn != "" {
			return ErrBadTransition
		}
		var changes []string
		if categoria != g.Categoria {
			changes = append(changes, fmt.Sprintf("categoría de %s a %s", GastoCategoriaLabels[g.Categoria], GastoCategoriaLabels[categoria]))
		}
		if pagadoCon != g.PagadoCon {
			changes = append(changes, fmt.Sprintf("cómo se pagó de %s a %s", strings.ToLower(GastoPagoLabels[g.PagadoCon]),
				strings.ToLower(GastoPagoLabels[pagadoCon])))
		}
		if comentario != g.Comentario {
			changes = append(changes, "comentario")
		}
		if len(changes) == 0 {
			return nil
		}
		if _, err := tx.ExecContext(ctx, `UPDATE gastos SET categoria = ?, pagado_con = ?, comentario = ? WHERE id = ?`,
			categoria, pagadoCon, nullIfEmpty(comentario), id); err != nil {
			return err
		}
		today := MexicoCityToday()
		if err := gastoEvent(ctx, tx, id, 0, EventoCorregido, "Corrigió el gasto de "+gastoName(g.EmisorNombre, g.Total, g.Moneda, g.IssuedOn)+
			": "+strings.Join(changes, "; ")+".", g.Month(), today, userID); err != nil {
			return err
		}
		if pagadoCon == g.PagadoCon {
			return nil
		}
		return recheckForma(ctx, tx, id, g, pagadoCon, today, userID)
	})
}

// recheckForma compares gasto g's factura with its new answer pagadoCon: an open
// refacturación for it that no longer applies is completed, and a new mismatch opens one
// for the gasto's uploader.
func recheckForma(ctx context.Context, tx *sql.Tx, id int64, g Gasto, pagadoCon, today string, userID int64) error {
	var open int64
	err := tx.QueryRowContext(ctx, `SELECT id FROM gasto_intentos WHERE gasto_id = ? AND state = ? ORDER BY id DESC LIMIT 1`,
		id, IntentoPedirRefacturacion).Scan(&open)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	motivo := formaMotivo(g.FormaPago, pagadoCon)
	if open != 0 {
		if _, err := tx.ExecContext(ctx, `
			UPDATE gasto_intentos SET state = ?, resolved_gasto_id = ?, resolved_at = strftime('%Y-%m-%dT%H:%M:%fZ', 'now') WHERE id = ?`,
			IntentoResuelto, id, open); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `
			UPDATE pendientes SET completed_at = strftime('%Y-%m-%dT%H:%M:%fZ', 'now') WHERE gasto_intento_id = ? AND completed_at IS NULL`, open); err != nil {
			return err
		}
	}
	if motivo == "" {
		return nil
	}
	var in intento
	var xmlDoc string
	var comentario sql.NullString
	if err := tx.QueryRowContext(ctx, `SELECT uuid, emisor_rfc, emisor_nombre, issued_on, moneda, total, categoria, comentario, xml
		FROM gastos WHERE id = ?`, id).Scan(&in.uuid, &in.emisorRFC, &in.emisorNombre, &in.issuedOn, &in.moneda, &in.total,
		&in.g.Categoria, &comentario, &xmlDoc); err != nil {
		return err
	}
	in.g.PagadoCon, in.g.Comentario, in.g.XML, in.userID = pagadoCon, comentario.String, []byte(xmlDoc), g.CreatedBy
	iid, err := in.insert(ctx, tx, IntentoPedirRefacturacion, motivo, id)
	if err != nil {
		return err
	}
	return gastoEvent(ctx, tx, id, iid, EventoFormaDistinta, motivo, g.Month(), today, userID)
}

// DeleteGasto deletes gasto id with motivo: it leaves every list and total and keeps its
// history. Its open refacturación, if any, is completed. Not once reembolsado.
func (s *Store) DeleteGasto(ctx context.Context, id, userID int64, motivo string) error {
	motivo = strings.TrimSpace(motivo)
	if motivo == "" || len([]rune(motivo)) > MaxGastoComment {
		return manualErr("Escribe por qué se elimina (hasta %d caracteres).", MaxGastoComment)
	}
	return s.inTx(ctx, "delete gasto", func(tx *sql.Tx) error {
		g, err := gastoForUpdate(ctx, tx, id)
		if err != nil {
			return err
		}
		if g.ReembolsadoOn != "" {
			return ErrBadTransition
		}
		if _, err := tx.ExecContext(ctx, `
			UPDATE gastos SET deleted_at = strftime('%Y-%m-%dT%H:%M:%fZ', 'now'), deleted_by = ?, delete_motivo = ? WHERE id = ?`,
			userID, motivo, id); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `
			UPDATE pendientes SET completed_at = strftime('%Y-%m-%dT%H:%M:%fZ', 'now')
			WHERE completed_at IS NULL AND gasto_intento_id IN (SELECT id FROM gasto_intentos WHERE gasto_id = ? AND state = ?)`,
			id, IntentoPedirRefacturacion); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE gasto_intentos SET state = ?, resolved_at = strftime('%Y-%m-%dT%H:%M:%fZ', 'now')
			WHERE gasto_id = ? AND state = ?`, IntentoResuelto, id, IntentoPedirRefacturacion); err != nil {
			return err
		}
		return gastoEvent(ctx, tx, id, 0, EventoEliminado, "Eliminó el gasto de "+gastoName(g.EmisorNombre, g.Total, g.Moneda, g.IssuedOn)+": "+motivo,
			g.Month(), MexicoCityToday(), userID)
	})
}

// GastosPorAprobar is every gasto waiting for approval, of any month, oldest first.
func (s *Store) GastosPorAprobar(ctx context.Context) ([]Gasto, error) {
	return s.gastos(ctx, `g.status = 'pendiente' AND g.deleted_at IS NULL AND g.replaced_by IS NULL ORDER BY g.issued_on, g.id`)
}

// ReembolsoPendiente is what is owed back to one person in one moneda: their approved
// gastos paid with their own money and not yet reembolsados.
type ReembolsoPendiente struct {
	UserID int64
	Name   string
	Moneda string
	Total  money.Centavos
	Gastos int
}

// ReembolsosPendientes is what is owed back to each person, by name, pesos first.
func (s *Store) ReembolsosPendientes(ctx context.Context) ([]ReembolsoPendiente, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT g.created_by, u.name, g.moneda, SUM(g.total), COUNT(*)
		FROM gastos g JOIN users u ON u.id = g.created_by
		WHERE g.status = 'aprobado' AND g.reembolsado_on IS NULL AND g.deleted_at IS NULL AND g.replaced_by IS NULL
			AND g.pagado_con IN ('efectivo', 'debito_personal', 'credito_personal')
		GROUP BY g.created_by, u.name, g.moneda
		ORDER BY u.name COLLATE NOCASE, g.moneda = 'USD'`)
	if err != nil {
		return nil, fmt.Errorf("store: reembolsos pendientes: %w", err)
	}
	defer rows.Close()
	var out []ReembolsoPendiente
	for rows.Next() {
		var r ReembolsoPendiente
		if err := rows.Scan(&r.UserID, &r.Name, &r.Moneda, &r.Total, &r.Gastos); err != nil {
			return nil, fmt.Errorf("store: reembolsos pendientes: %w", err)
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// gastos lists the gastos matching where (with its ORDER BY).
func (s *Store) gastos(ctx context.Context, where string, args ...any) ([]Gasto, error) {
	rows, err := s.db.QueryContext(ctx, gastoSelect+` WHERE `+where, args...)
	if err != nil {
		return nil, fmt.Errorf("store: gastos: %w", err)
	}
	defer rows.Close()
	var out []Gasto
	for rows.Next() {
		g, err := scanGasto(rows)
		if err != nil {
			return nil, fmt.Errorf("store: gastos: %w", err)
		}
		out = append(out, *g)
	}
	return out, rows.Err()
}
