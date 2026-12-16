package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/gerrygoo/cladex-web/internal/cfdi"
	"github.com/gerrygoo/cladex-web/internal/money"
)

// The supplier's complementos de pago (#94, phase B; migrations/0058). A P.P.D. factura
// of a supplier is paid first and documented after: for each payment the supplier issues
// a complemento de pago, due by day 5 of the month after the payment. Until it is
// uploaded the payment is "Falta complemento del proveedor".

// SupplierComplements lists the complementos in force on cuenta id, oldest first, with how
// many payments each covers.
func (s *Store) SupplierComplements(ctx context.Context, id int64) ([]SupplierComplement, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT sc.id, sc.uuid, sc.issued_on, sc.amount, COALESCE(sc.pdf_name, ''),
			(SELECT COUNT(*) FROM supplier_payments sp WHERE sp.complement_id = sc.id AND sp.deleted_at IS NULL),
			u.name, sc.created_at, COALESCE(sc.sat_estado, ''), COALESCE(sc.sat_nota, ''), COALESCE(sc.sat_revisado_at, '')
		FROM supplier_complements sc JOIN users u ON u.id = sc.created_by
		WHERE sc.payable_id = ? AND sc.removed_at IS NULL
		ORDER BY sc.issued_on, sc.id`, id)
	if err != nil {
		return nil, fmt.Errorf("store: supplier complements of %d: %w", id, err)
	}
	defer rows.Close()
	var out []SupplierComplement
	for rows.Next() {
		var c SupplierComplement
		if err := rows.Scan(&c.ID, &c.UUID, &c.IssuedOn, &c.Amount, &c.PDFName, &c.Payments, &c.CreatedByName, &c.CreatedAt,
			&c.SAT.Estado, &c.SAT.Nota, &c.SAT.At); err != nil {
			return nil, fmt.Errorf("store: supplier complements of %d: %w", id, err)
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// ComplementResult says what recording a complemento did with its payments: Linked to
// payments already recorded, Created from the complemento itself.
type ComplementResult struct {
	ID              int64
	Linked, Created int
}

// RecordSupplierComplement records the supplier's complemento de pago on cuenta id from its
// stamped XML (and optional PDF). Each payment it makes on the cuenta's factura (each Pago
// whose DoctoRelacionado is the factura's folio fiscal) is linked to a payment of the
// cuenta without a complemento for the same amount, the one on the same day if there is
// one, else the oldest; when there is none it is recorded as a new payment, which can't
// pass the saldo. The cuenta needs a P.P.D. factura. Problems with the file, or with what
// it pays, are a *ManualError.
func (s *Store) RecordSupplierComplement(ctx context.Context, id, userID int64, xmlDoc []byte, pdf *NewFile) (ComplementResult, error) {
	var res ComplementResult
	if len(xmlDoc) == 0 || len(xmlDoc) > MaxCFDISize {
		return res, manualErr("Sube el XML del complemento de pago (hasta 1 MB).")
	}
	x, err := cfdi.Parse(string(xmlDoc))
	if err != nil {
		return res, manualErr("El archivo no es un CFDI timbrado: no trae folio fiscal.")
	}
	if x.TipoDeComprobante != "P" || x.Pagos == nil {
		return res, manualErr("El XML no es un complemento de pago (tipo de comprobante P); es de tipo %q.", x.TipoDeComprobante)
	}
	issued := issuedOn(string(xmlDoc))
	if issued == "" {
		return res, manualErr("No se pudo leer la fecha del complemento del XML.")
	}
	if pdf != nil && (strings.TrimSpace(pdf.Filename) == "" || len(pdf.Data) == 0) {
		pdf = nil
	}
	uuid := x.UUID()
	err = s.inTx(ctx, "record supplier complement", func(tx *sql.Tx) error {
		number, projectID, err := payableTx(ctx, tx, id)
		if err != nil {
			return err
		}
		var invUUID, invFolio, metodo, moneda string
		var owed money.Centavos
		err = tx.QueryRowContext(ctx, `
			SELECT uuid, COALESCE(folio, ''), metodo_pago, moneda, total FROM supplier_invoices
			WHERE payable_id = ? AND removed_at IS NULL`, id).Scan(&invUUID, &invFolio, &metodo, &moneda, &owed)
		if errors.Is(err, sql.ErrNoRows) {
			return manualErr("Primero sube la factura del proveedor: el complemento se liga a ella.")
		}
		if err != nil {
			return err
		}
		if metodo != "PPD" {
			return manualErr("La factura de esta cuenta es PUE: no lleva complemento de pago.")
		}
		type part struct {
			amount money.Centavos
			day    string
			forma  string
		}
		var parts []part
		var total money.Centavos
		for _, p := range x.Pagos.Pagos {
			for _, d := range p.Documentos {
				if !strings.EqualFold(strings.TrimSpace(d.IdDocumento), invUUID) {
					continue
				}
				c, err := xmlCentavos(d.ImpPagado)
				if err != nil || c <= 0 {
					return manualErr("No se pudo leer el importe pagado del complemento.")
				}
				day := p.FechaPago
				if len(day) >= 10 {
					day = day[:10]
				}
				if _, err := time.Parse("2006-01-02", day); err != nil {
					return manualErr("No se pudo leer la fecha de pago del complemento.")
				}
				parts = append(parts, part{c, day, p.FormaDePagoP})
				total += c
			}
		}
		if len(parts) == 0 {
			return manualErr("El complemento no paga la factura de esta cuenta (folio fiscal %s).", invUUID)
		}
		var dup int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM supplier_complements WHERE uuid = ? AND payable_id = ? AND removed_at IS NULL`,
			uuid, id).Scan(&dup); err != nil {
			return err
		}
		if dup > 0 {
			return manualErr("Ese complemento ya está registrado en esta cuenta (folio fiscal %s).", uuid)
		}
		var pdfName, pdfData any
		if pdf != nil {
			pdfName, pdfData = strings.TrimSpace(pdf.Filename), pdf.Data
		}
		r, err := tx.ExecContext(ctx, `
			INSERT INTO supplier_complements (payable_id, uuid, issued_on, amount, xml, pdf_name, pdf, created_by)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, id, uuid, issued, total, string(xmlDoc), pdfName, pdfData, userID)
		if err != nil {
			return err
		}
		compID, err := r.LastInsertId()
		if err != nil {
			return err
		}
		res.ID = compID
		for _, pt := range parts {
			var paymentID int64
			err := tx.QueryRowContext(ctx, `
				SELECT id FROM supplier_payments
				WHERE payable_id = ? AND deleted_at IS NULL AND complement_id IS NULL AND amount = ?
				ORDER BY paid_on != ?, paid_on, id LIMIT 1`, id, pt.amount, pt.day).Scan(&paymentID)
			if err == nil {
				if _, err := tx.ExecContext(ctx, `UPDATE supplier_payments SET complement_id = ? WHERE id = ?`, compID, paymentID); err != nil {
					return err
				}
				res.Linked++
				continue
			}
			if !errors.Is(err, sql.ErrNoRows) {
				return err
			}
			var paid money.Centavos
			if err := tx.QueryRowContext(ctx, `
				SELECT COALESCE(SUM(amount), 0) FROM supplier_payments WHERE payable_id = ? AND deleted_at IS NULL`, id).Scan(&paid); err != nil {
				return err
			}
			if pt.amount > owed-paid {
				return manualErr("El complemento paga %s %s el %s, pero no hay un pago registrado por ese monto y el saldo es %s %s. Revisa los pagos registrados.",
					pt.amount.String(), moneda, dayText(pt.day), (owed - paid).String(), moneda)
			}
			forma := pt.forma
			if !PaymentFormKnown(forma) {
				forma = "99"
			}
			if _, err := tx.ExecContext(ctx, `
				INSERT INTO supplier_payments (payable_id, amount, paid_on, forma_pago, complement_id, created_by)
				VALUES (?, ?, ?, ?, ?, ?)`, id, pt.amount, pt.day, forma, compID, userID); err != nil {
				return err
			}
			res.Created++
		}
		name := "de la factura del proveedor"
		if invFolio != "" {
			name = "de la factura del proveedor " + invFolio
		}
		return projectHistory(ctx, tx, projectID, userID, fmt.Sprintf("Complemento de pago %s registrado en %s: %s %s · Folio fiscal %s",
			name, number, total.String(), moneda, uuid))
	})
	return res, err
}

// RemoveSupplierComplement takes complemento complementID off cuenta id, with the reason
// (required): its payments are left without a complemento again. The payments stay,
// including those it recorded; delete them by hand if they were wrong.
func (s *Store) RemoveSupplierComplement(ctx context.Context, id, complementID, userID int64, reason string) error {
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return ErrBadTransition
	}
	return s.inTx(ctx, "remove supplier complement", func(tx *sql.Tx) error {
		number, projectID, err := payableTx(ctx, tx, id)
		if err != nil {
			return err
		}
		var uuid string
		err = tx.QueryRowContext(ctx, `SELECT uuid FROM supplier_complements WHERE id = ? AND payable_id = ? AND removed_at IS NULL`,
			complementID, id).Scan(&uuid)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrBadTransition
		}
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE supplier_payments SET complement_id = NULL WHERE complement_id = ?`, complementID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `
			UPDATE supplier_complements SET removed_by = ?, removed_at = strftime('%Y-%m-%dT%H:%M:%fZ', 'now'), remove_reason = ?
			WHERE id = ?`, userID, reason, complementID); err != nil {
			return err
		}
		return projectHistory(ctx, tx, projectID, userID,
			"Complemento de pago del proveedor quitado de "+number+" · Folio fiscal "+uuid+".\n"+reason)
	})
}

// SupplierComplementFile returns the XML ("xml") or PDF ("pdf") of complemento
// complementID of cuenta id; empty when there is none.
func (s *Store) SupplierComplementFile(ctx context.Context, id, complementID int64, kind string) (name, ctype string, data []byte, err error) {
	var uuid, xmlDoc string
	var pdfName sql.NullString
	var pdf []byte
	err = s.db.QueryRowContext(ctx, `
		SELECT uuid, xml, pdf_name, pdf FROM supplier_complements WHERE id = ? AND payable_id = ? AND removed_at IS NULL`,
		complementID, id).Scan(&uuid, &xmlDoc, &pdfName, &pdf)
	if errors.Is(err, sql.ErrNoRows) {
		return "", "", nil, nil
	}
	if err != nil {
		return "", "", nil, fmt.Errorf("store: supplier complement file %d: %w", complementID, err)
	}
	switch {
	case kind == "xml":
		return uuid + ".xml", "application/xml", []byte(xmlDoc), nil
	case kind == "pdf" && pdfName.Valid:
		return pdfName.String, "application/pdf", pdf, nil
	}
	return "", "", nil, nil
}

// MissingComplement is a payment to a supplier on a P.P.D. factura that still has no
// complemento de pago.
type MissingComplement struct {
	PurchaseOrderID int64
	PONumber        string
	ProjectFolio    string
	SupplierName    string
	InvoiceFolio    string
	Moneda          string
	Amount          money.Centavos
	PaidOn          string
}

// MissingSupplierComplements lists the payments made before day before (YYYY-MM-DD) on a
// P.P.D. factura of a supplier that have no complemento yet, by supplier and day.
func (s *Store) MissingSupplierComplements(ctx context.Context, before string) ([]MissingComplement, error) {
	return s.MissingSupplierComplementsBetween(ctx, "", before)
}

// MissingSupplierComplementsBetween is MissingSupplierComplements of the payments made
// from day from (inclusive) to day before (exclusive), for the end-of-month aviso of the
// month's payments (#100 A.9).
func (s *Store) MissingSupplierComplementsBetween(ctx context.Context, from, before string) ([]MissingComplement, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT po.id, COALESCE(po.number, ''), p.folio, COALESCE(su.name, si.emisor_nombre), COALESCE(si.folio, ''),
			si.moneda, sp.amount, sp.paid_on
		FROM supplier_payments sp
		JOIN supplier_payables pa ON pa.id = sp.payable_id
		JOIN supplier_invoices si ON si.payable_id = pa.id AND si.removed_at IS NULL AND si.metodo_pago = 'PPD'
		JOIN purchase_orders po ON po.id = pa.purchase_order_id
		JOIN projects p ON p.id = po.project_id
		LEFT JOIN suppliers su ON su.id = po.supplier_id
		WHERE sp.deleted_at IS NULL AND sp.complement_id IS NULL AND sp.paid_on >= ? AND sp.paid_on < ?
		ORDER BY 4 COLLATE NOCASE, sp.paid_on, sp.id`, from, before)
	if err != nil {
		return nil, fmt.Errorf("store: missing supplier complements: %w", err)
	}
	defer rows.Close()
	var out []MissingComplement
	for rows.Next() {
		var m MissingComplement
		if err := rows.Scan(&m.PurchaseOrderID, &m.PONumber, &m.ProjectFolio, &m.SupplierName, &m.InvoiceFolio,
			&m.Moneda, &m.Amount, &m.PaidOn); err != nil {
			return nil, fmt.Errorf("store: missing supplier complements: %w", err)
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// ComplementDueOn is the day the supplier's complemento of a payment made on paidOn
// (YYYY-MM-DD) is due: day 5 of the following month. "" if paidOn isn't a day.
func ComplementDueOn(paidOn string) string {
	d, err := time.Parse("2006-01-02", paidOn)
	if err != nil {
		return ""
	}
	return time.Date(d.Year(), d.Month()+1, 5, 0, 0, 0, 0, time.UTC).Format("2006-01-02")
}
