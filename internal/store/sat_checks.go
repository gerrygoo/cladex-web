package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
)

// What the SAT says of the suppliers' CFDIs and RFCs (#94, phase C;
// migrations/0059_revisiones_sat_proveedores.sql). The checks go through Facturoporti
// (internal/facturacion); the store only keeps their results. None of them blocks
// anything but a CFDI the SAT has as cancelled.

// SAT estados of a CFDI, as the SAT names them.
const (
	SATVigente      = "Vigente"
	SATCancelado    = "Cancelado"
	SATNoEncontrado = "No Encontrado"
)

// SATCheck is what the SAT said of a CFDI: its Estado, or "" when it couldn't be asked,
// and then Nota says why. At is when it was asked (set by the store).
type SATCheck struct {
	Estado string
	Nota   string
	At     string
}

// EFOS statuses on the SAT's lista de EFOS (artículo 69-B), the same words as
// facturoporti's: "" not on it.
const (
	EFOSPresunto           = "presunto"
	EFOSDefinitivo         = "definitivo"
	EFOSDesvirtuado        = "desvirtuado"
	EFOSSentenciaFavorable = "sentencia_favorable"
)

// EFOSCheck is where an RFC stood on the lista de EFOS: Checked false when it couldn't be
// asked (Nota says why); else Status, "" when it isn't on the list.
type EFOSCheck struct {
	Checked bool
	Status  string
	Nota    string
	At      string
}

// Risky reports whether the RFC is on the list as presunto or definitivo: its facturas
// may not be deductible.
func (e EFOSCheck) Risky() bool {
	return e.Checked && (e.Status == EFOSPresunto || e.Status == EFOSDefinitivo)
}

// Cleared reports whether the RFC was on the list but cleared itself.
func (e EFOSCheck) Cleared() bool {
	return e.Checked && (e.Status == EFOSDesvirtuado || e.Status == EFOSSentenciaFavorable)
}

// efosColumn is how an EFOSCheck is stored: NULL when not checked.
func efosColumn(e EFOSCheck) any {
	if !e.Checked {
		return nil
	}
	return e.Status
}

func scanEFOS(status sql.NullString, nota, at string) EFOSCheck {
	return EFOSCheck{Checked: status.Valid, Status: status.String, Nota: nota, At: at}
}

// SetSupplierInvoiceChecks keeps what the SAT said of cuenta id's factura in force and of
// its emisor's RFC; the emisor's result also goes to the catalog's suppliers with that
// RFC. A factura the SAT has as cancelled goes to the proyecto's history.
func (s *Store) SetSupplierInvoiceChecks(ctx context.Context, id, userID int64, sat SATCheck, efos EFOSCheck) error {
	return s.inTx(ctx, "set supplier invoice checks", func(tx *sql.Tx) error {
		var invID int64
		var rfc, uuid string
		var before sql.NullString
		err := tx.QueryRowContext(ctx, `
			SELECT id, emisor_rfc, uuid, sat_estado FROM supplier_invoices WHERE payable_id = ? AND removed_at IS NULL`, id).
			Scan(&invID, &rfc, &uuid, &before)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrBadTransition
		}
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `
			UPDATE supplier_invoices SET sat_estado = ?, sat_nota = ?, sat_revisado_at = strftime('%Y-%m-%dT%H:%M:%fZ', 'now'),
				efos = ?, efos_nota = ?
			WHERE id = ?`, nullIfEmpty(sat.Estado), nullIfEmpty(sat.Nota), efosColumn(efos), nullIfEmpty(efos.Nota), invID); err != nil {
			return err
		}
		if efos.Checked {
			if err := setSupplierEFOS(ctx, tx, rfc, efos); err != nil {
				return err
			}
		}
		if sat.Estado == SATCancelado && before.String != SATCancelado {
			var projectID int64
			var number string
			if err := tx.QueryRowContext(ctx, `
				SELECT po.project_id, COALESCE(po.number, '') FROM supplier_payables pa
				JOIN purchase_orders po ON po.id = pa.purchase_order_id WHERE pa.id = ?`, id).Scan(&projectID, &number); err != nil {
				return err
			}
			return projectHistory(ctx, tx, projectID, userID, "La factura del proveedor de "+number+" está cancelada ante el SAT · Folio fiscal "+uuid+".")
		}
		return nil
	})
}

// SetSupplierComplementChecks keeps what the SAT said of complemento complementID.
func (s *Store) SetSupplierComplementChecks(ctx context.Context, complementID int64, sat SATCheck) error {
	_, err := s.db.ExecContext(ctx, `
		UPDATE supplier_complements SET sat_estado = ?, sat_nota = ?, sat_revisado_at = strftime('%Y-%m-%dT%H:%M:%fZ', 'now')
		WHERE id = ?`, nullIfEmpty(sat.Estado), nullIfEmpty(sat.Nota), complementID)
	if err != nil {
		return fmt.Errorf("store: set supplier complement %d checks: %w", complementID, err)
	}
	return nil
}

// SetSupplierEFOS keeps where rfc stands on the lista de EFOS on the catalog's suppliers
// with that RFC (usually one). A check that couldn't be made keeps its note and the last
// result.
func (s *Store) SetSupplierEFOS(ctx context.Context, rfc string, e EFOSCheck) error {
	return s.inTx(ctx, "set supplier efos", func(tx *sql.Tx) error { return setSupplierEFOS(ctx, tx, rfc, e) })
}

func setSupplierEFOS(ctx context.Context, tx *sql.Tx, rfc string, e EFOSCheck) error {
	rfc = strings.ToUpper(strings.TrimSpace(rfc))
	if !e.Checked {
		_, err := tx.ExecContext(ctx, `UPDATE suppliers SET efos_nota = ? WHERE upper(rfc) = ?`, nullIfEmpty(e.Nota), rfc)
		return err
	}
	_, err := tx.ExecContext(ctx, `
		UPDATE suppliers SET efos = ?, efos_nota = NULL, efos_revisado_at = strftime('%Y-%m-%dT%H:%M:%fZ', 'now')
		WHERE upper(rfc) = ?`, e.Status, rfc)
	return err
}

// SupplierEFOS returns where supplier id last stood on the lista de EFOS.
func (s *Store) SupplierEFOS(ctx context.Context, id int64) (EFOSCheck, error) {
	var status sql.NullString
	var nota, at string
	err := s.db.QueryRowContext(ctx, `SELECT efos, COALESCE(efos_nota, ''), COALESCE(efos_revisado_at, '') FROM suppliers WHERE id = ?`, id).
		Scan(&status, &nota, &at)
	if errors.Is(err, sql.ErrNoRows) {
		return EFOSCheck{}, nil
	}
	if err != nil {
		return EFOSCheck{}, fmt.Errorf("store: efos of supplier %d: %w", id, err)
	}
	return scanEFOS(status, nota, at), nil
}
