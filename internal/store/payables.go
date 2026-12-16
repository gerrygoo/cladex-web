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

// Cuentas por pagar (#94, phase A; migrations/0057_cuentas_por_pagar.sql): what Cladex owes
// each supplier for an O.C. Confirming an O.C. opens its cuenta por pagar; an admin
// records the supplier's factura from its XML and the payments made to it. Until the
// factura arrives the O.C.'s total stands for what is owed; from then on, the factura's.

// Payable states, in the words the screens use.
const (
	PayablePendingInvoice = "Pendiente de factura"
	PayableOwed           = "Por pagar"
	PayablePartial        = "Pagado parcial"
	PayablePaid           = "Pagado"
	PayableOverdue        = "Vencido"
	// PayableMissingComplement is a cuenta paid in full whose P.P.D. factura still lacks a
	// complemento de pago of the supplier for some payment (#94 B).
	PayableMissingComplement = "Falta complemento"
)

// PayableStates are the states in the order the filters offer them.
var PayableStates = []string{PayableOverdue, PayablePendingInvoice, PayableOwed, PayablePartial, PayableMissingComplement, PayablePaid}

// Payable is a cuenta por pagar with its O.C., proyecto and supplier, its factura in force
// (nil until there is one) and what has been paid.
type Payable struct {
	ID              int64
	PurchaseOrderID int64
	PONumber        string
	POStatus        string
	POCurrency      string
	POTotal         money.Centavos
	ProjectFolio    string
	ProjectName     string
	CustomerName    string
	SupplierName    string
	SupplierRFC     string
	// CreditDays is 0 for contado. DueOnSet is a vencimiento typed by hand, "" if none.
	CreditDays int64
	DueOnSet   string
	Invoice    *SupplierInvoice
	Paid       money.Centavos
	Payments   int
	// MissingComplements counts the payments with no complemento of the supplier while the
	// factura is P.P.D.; 0 otherwise.
	MissingComplements int
}

// SupplierInvoice is a supplier's factura as read from its XML.
type SupplierInvoice struct {
	ID           int64
	UUID         string
	Folio        string
	IssuedOn     string
	EmisorRFC    string
	EmisorNombre string
	ReceptorRFC  string
	MetodoPago   string
	FormaPago    string
	Moneda       string
	Subtotal     money.Centavos
	IVA          money.Centavos
	// Retenciones is what the factura withholds, RetencionISR plus RetencionIVA.
	Retenciones  money.Centavos
	RetencionISR money.Centavos
	RetencionIVA money.Centavos
	Total        money.Centavos
	PDFName      string
	// DifferenceAcceptedBy names who clicked "Ignorar" on the difference against the O.C.,
	// "" if nobody did.
	DifferenceAcceptedBy string
	DifferenceAcceptedAt string
	CreatedByName        string
	CreatedAt            string
	// SAT is what the SAT said of the factura, EFOS where its emisor stands on the lista
	// de EFOS, when they were last checked (#94 C).
	SAT  SATCheck
	EFOS EFOSCheck
}

// SupplierPayment is one payment to the supplier.
type SupplierPayment struct {
	ID            int64
	Amount        money.Centavos
	PaidOn        string
	FormaPago     string
	FileName      string
	CreatedByName string
	CreatedAt     string
	// ComplementUUID is the folio fiscal of the supplier's complemento that covers it, ""
	// while none does.
	ComplementUUID string
}

// SupplierComplement is a complemento de pago of the supplier recorded on a cuenta: the
// amount it pays on the cuenta's factura.
type SupplierComplement struct {
	ID            int64
	UUID          string
	IssuedOn      string
	Amount        money.Centavos
	PDFName       string
	Payments      int
	CreatedByName string
	CreatedAt     string
	SAT           SATCheck
}

// Owed is what the cuenta is for: the factura's total, or the O.C.'s until it arrives.
func (p Payable) Owed() money.Centavos {
	if p.Invoice != nil {
		return p.Invoice.Total
	}
	return p.POTotal
}

// Currency is the factura's moneda, or the O.C.'s until it arrives.
func (p Payable) Currency() string {
	if p.Invoice != nil {
		return p.Invoice.Moneda
	}
	return p.POCurrency
}

// Balance is what is still owed; negative if more was paid than the factura says.
func (p Payable) Balance() money.Centavos { return p.Owed() - p.Paid }

// DueOn is the vencimiento (YYYY-MM-DD): the one typed by hand, else the factura's date
// plus the días de crédito (the same day for contado), "" without a factura.
func (p Payable) DueOn() string {
	if p.DueOnSet != "" {
		return p.DueOnSet
	}
	if p.Invoice == nil {
		return ""
	}
	d, err := time.Parse("2006-01-02", p.Invoice.IssuedOn)
	if err != nil {
		return ""
	}
	return d.AddDate(0, 0, int(p.CreditDays)).Format("2006-01-02")
}

// State is the cuenta's state on day today (YYYY-MM-DD): Pendiente de factura until the
// factura arrives; once nothing is owed, Falta complemento while a payment of a P.P.D.
// factura lacks the supplier's complemento, then Pagado; Vencido from the day after the
// vencimiento; else Pagado parcial or Por pagar.
func (p Payable) State(today string) string {
	switch due := p.DueOn(); {
	case p.Invoice == nil:
		return PayablePendingInvoice
	case p.Balance() <= 0 && p.MissingComplements > 0:
		return PayableMissingComplement
	case p.Balance() <= 0:
		return PayablePaid
	case due != "" && today > due:
		return PayableOverdue
	case p.Paid > 0:
		return PayablePartial
	}
	return PayableOwed
}

// DaysOverdue is how many days past its vencimiento the cuenta is on today, 0 if it isn't.
func (p Payable) DaysOverdue(today string) int {
	if p.State(today) != PayableOverdue {
		return 0
	}
	due, err1 := time.Parse("2006-01-02", p.DueOn())
	now, err2 := time.Parse("2006-01-02", today)
	if err1 != nil || err2 != nil {
		return 0
	}
	return int(now.Sub(due).Hours() / 24)
}

// Difference is the factura's total minus the O.C.'s, 0 without a factura or when they are
// in different monedas (that is its own warning).
func (p Payable) Difference() money.Centavos {
	if p.Invoice == nil || p.Invoice.Moneda != p.POCurrency {
		return 0
	}
	return p.Invoice.Total - p.POTotal
}

// Warnings are what the factura says that doesn't match: who it is for (Cladex's RFC,
// cladexRFC), who issued it (the O.C.'s supplier), its moneda, and its total against the
// O.C.'s unless someone clicked Ignorar. They don't block: the factura is what the SAT has.
func (p Payable) Warnings(cladexRFC string) []string {
	inv := p.Invoice
	if inv == nil {
		return nil
	}
	var out []string
	if cladexRFC != "" && !strings.EqualFold(inv.ReceptorRFC, cladexRFC) {
		out = append(out, "La factura no es para Cladex: su RFC receptor es "+inv.ReceptorRFC+" y el de Cladex es "+cladexRFC+".")
	}
	if p.SupplierRFC != "" && !strings.EqualFold(inv.EmisorRFC, p.SupplierRFC) {
		out = append(out, "La factura la emitió "+inv.EmisorNombre+" ("+inv.EmisorRFC+"), no el proveedor de la orden de compra, "+p.SupplierName+" ("+p.SupplierRFC+").")
	}
	if inv.Moneda != p.POCurrency {
		out = append(out, "La factura está en "+inv.Moneda+" y la orden de compra en "+p.POCurrency+".")
	}
	return out
}

// DifferencePending reports whether the factura's total differs from the O.C.'s and nobody
// has accepted it.
func (p Payable) DifferencePending() bool {
	return p.Difference() != 0 && p.Invoice.DifferenceAcceptedBy == ""
}

const payableSelect = `
	SELECT pa.id, po.id, COALESCE(po.number, ''), po.status, po.currency, po.total,
		p.folio, COALESCE(p.name, ''), c.name, COALESCE(s.name, ''), COALESCE(s.rfc, ''),
		COALESCE(pa.credit_days, 0), COALESCE(pa.due_on, ''),
		COALESCE((SELECT SUM(amount) FROM supplier_payments sp WHERE sp.payable_id = pa.id AND sp.deleted_at IS NULL), 0),
		(SELECT COUNT(*) FROM supplier_payments sp WHERE sp.payable_id = pa.id AND sp.deleted_at IS NULL),
		CASE WHEN si.metodo_pago = 'PPD' THEN (SELECT COUNT(*) FROM supplier_payments sp
			WHERE sp.payable_id = pa.id AND sp.deleted_at IS NULL AND sp.complement_id IS NULL) ELSE 0 END,
		si.id, COALESCE(si.uuid, ''), COALESCE(si.folio, ''), COALESCE(si.issued_on, ''),
		COALESCE(si.emisor_rfc, ''), COALESCE(si.emisor_nombre, ''), COALESCE(si.receptor_rfc, ''),
		COALESCE(si.metodo_pago, ''), COALESCE(si.forma_pago, ''), COALESCE(si.moneda, ''),
		COALESCE(si.subtotal, 0), COALESCE(si.iva, 0), COALESCE(si.retenciones, 0),
		COALESCE(si.retencion_isr, 0), COALESCE(si.retencion_iva, 0), COALESCE(si.total, 0),
		COALESCE(si.pdf_name, ''), COALESCE(au.name, ''), COALESCE(si.difference_accepted_at, ''),
		COALESCE(iu.name, ''), COALESCE(si.created_at, ''),
		COALESCE(si.sat_estado, ''), COALESCE(si.sat_nota, ''), COALESCE(si.sat_revisado_at, ''),
		si.efos, COALESCE(si.efos_nota, '')
	FROM supplier_payables pa
	JOIN purchase_orders po ON po.id = pa.purchase_order_id
	JOIN projects p ON p.id = po.project_id
	JOIN customers c ON c.id = p.customer_id
	LEFT JOIN suppliers s ON s.id = po.supplier_id
	LEFT JOIN supplier_invoices si ON si.payable_id = pa.id AND si.removed_at IS NULL
	LEFT JOIN users au ON au.id = si.difference_accepted_by
	LEFT JOIN users iu ON iu.id = si.created_by`

func scanPayable(row interface{ Scan(...any) error }) (*Payable, error) {
	var p Payable
	var inv SupplierInvoice
	var invID sql.NullInt64
	var efos sql.NullString
	var efosNota string
	err := row.Scan(&p.ID, &p.PurchaseOrderID, &p.PONumber, &p.POStatus, &p.POCurrency, &p.POTotal,
		&p.ProjectFolio, &p.ProjectName, &p.CustomerName, &p.SupplierName, &p.SupplierRFC,
		&p.CreditDays, &p.DueOnSet, &p.Paid, &p.Payments, &p.MissingComplements,
		&invID, &inv.UUID, &inv.Folio, &inv.IssuedOn, &inv.EmisorRFC, &inv.EmisorNombre, &inv.ReceptorRFC,
		&inv.MetodoPago, &inv.FormaPago, &inv.Moneda, &inv.Subtotal, &inv.IVA, &inv.Retenciones, &inv.RetencionISR, &inv.RetencionIVA, &inv.Total,
		&inv.PDFName, &inv.DifferenceAcceptedBy, &inv.DifferenceAcceptedAt, &inv.CreatedByName, &inv.CreatedAt,
		&inv.SAT.Estado, &inv.SAT.Nota, &inv.SAT.At, &efos, &efosNota)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if invID.Valid {
		inv.ID = invID.Int64
		inv.EFOS = scanEFOS(efos, efosNota, inv.SAT.At)
		p.Invoice = &inv
	}
	return &p, nil
}

// PayableOfPO returns the cuenta por pagar of O.C. poID, nil if it has none (a borrador, a
// replaced O.C., or one confirmed before cuentas por pagar existed).
func (s *Store) PayableOfPO(ctx context.Context, poID int64) (*Payable, error) {
	p, err := scanPayable(s.db.QueryRowContext(ctx, payableSelect+` WHERE pa.purchase_order_id = ?`, poID))
	if err != nil {
		return nil, fmt.Errorf("store: payable of purchase order %d: %w", poID, err)
	}
	return p, nil
}

// ProjectPayables maps each O.C. of the proyecto that has a cuenta por pagar to it.
func (s *Store) ProjectPayables(ctx context.Context, projectID int64) (map[int64]Payable, error) {
	rows, err := s.db.QueryContext(ctx, payableSelect+` WHERE po.project_id = ?`, projectID)
	if err != nil {
		return nil, fmt.Errorf("store: payables of project %d: %w", projectID, err)
	}
	defer rows.Close()
	out := map[int64]Payable{}
	for rows.Next() {
		p, err := scanPayable(rows)
		if err != nil {
			return nil, fmt.Errorf("store: payables of project %d: %w", projectID, err)
		}
		out[p.PurchaseOrderID] = *p
	}
	return out, rows.Err()
}

// ListPayables returns every cuenta por pagar, by O.C. number. One whose O.C. was cancelled
// is left out unless it has a factura or a payment: then something is still to settle.
func (s *Store) ListPayables(ctx context.Context) ([]Payable, error) {
	rows, err := s.db.QueryContext(ctx, payableSelect+`
		WHERE po.status = 'confirmada' OR si.id IS NOT NULL
			OR EXISTS (SELECT 1 FROM supplier_payments sp WHERE sp.payable_id = pa.id AND sp.deleted_at IS NULL)
		ORDER BY po.number, pa.id`)
	if err != nil {
		return nil, fmt.Errorf("store: list payables: %w", err)
	}
	defer rows.Close()
	var out []Payable
	for rows.Next() {
		p, err := scanPayable(rows)
		if err != nil {
			return nil, fmt.Errorf("store: list payables: %w", err)
		}
		out = append(out, *p)
	}
	return out, rows.Err()
}

// SupplierPayments lists the cuenta's payments, not the deleted ones, by the day they were
// made.
func (s *Store) SupplierPayments(ctx context.Context, payableID int64) ([]SupplierPayment, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT sp.id, sp.amount, sp.paid_on, sp.forma_pago, COALESCE(sp.file_name, ''), u.name, sp.created_at,
			COALESCE(sc.uuid, '')
		FROM supplier_payments sp JOIN users u ON u.id = sp.created_by
		LEFT JOIN supplier_complements sc ON sc.id = sp.complement_id
		WHERE sp.payable_id = ? AND sp.deleted_at IS NULL
		ORDER BY sp.paid_on, sp.id`, payableID)
	if err != nil {
		return nil, fmt.Errorf("store: supplier payments of %d: %w", payableID, err)
	}
	defer rows.Close()
	var out []SupplierPayment
	for rows.Next() {
		var p SupplierPayment
		if err := rows.Scan(&p.ID, &p.Amount, &p.PaidOn, &p.FormaPago, &p.FileName, &p.CreatedByName, &p.CreatedAt, &p.ComplementUUID); err != nil {
			return nil, fmt.Errorf("store: supplier payments of %d: %w", payableID, err)
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// openPayable gives a just-confirmed O.C. (poID) its cuenta por pagar: the one of the O.C.
// it revises (supersedes), if that had one, else a new one with the O.C.'s días de crédito
// when its forma de pago is crédito. A revision of an O.C. from before cuentas por pagar
// gets none, like the O.C. it revises.
func openPayable(ctx context.Context, tx *sql.Tx, poID int64, supersedes sql.NullInt64) error {
	if supersedes.Valid {
		_, err := tx.ExecContext(ctx, `UPDATE supplier_payables SET purchase_order_id = ? WHERE purchase_order_id = ?`,
			poID, supersedes.Int64)
		return err
	}
	_, err := tx.ExecContext(ctx, `
		INSERT INTO supplier_payables (purchase_order_id, credit_days)
		SELECT id, CASE WHEN payment_form = 'credito' AND credit_days > 0 THEN credit_days END
		FROM purchase_orders WHERE id = ?`, poID)
	return err
}

// ErrPayableClosed is returned when changing a cuenta por pagar whose O.C. isn't confirmada
// (it was cancelled), or that doesn't exist.
var ErrPayableClosed = errors.New("store: payable's purchase order is not confirmed")

// payableTx loads, inside tx, what the writes need of cuenta id: its O.C.'s number and
// proyecto. ErrPayableClosed unless its O.C. is confirmada.
func payableTx(ctx context.Context, tx *sql.Tx, id int64) (poNumber string, projectID int64, err error) {
	var status string
	err = tx.QueryRowContext(ctx, `
		SELECT COALESCE(po.number, ''), po.project_id, po.status
		FROM supplier_payables pa JOIN purchase_orders po ON po.id = pa.purchase_order_id
		WHERE pa.id = ?`, id).Scan(&poNumber, &projectID, &status)
	if errors.Is(err, sql.ErrNoRows) || err == nil && status != POConfirmada {
		return "", 0, ErrPayableClosed
	}
	return poNumber, projectID, err
}

// SetPayableTerms sets the cuenta's condición (creditDays, 0 for contado) and its
// vencimiento typed by hand (dueOn, YYYY-MM-DD, "" to compute it from the factura). The
// proyecto's history records the change.
func (s *Store) SetPayableTerms(ctx context.Context, id, userID, creditDays int64, dueOn string) error {
	if creditDays < 0 || creditDays > MaxCreditDays {
		return ErrBadTransition
	}
	if dueOn != "" {
		if _, err := time.Parse("2006-01-02", dueOn); err != nil {
			return ErrBadTransition
		}
	}
	return s.inTx(ctx, "set payable terms", func(tx *sql.Tx) error {
		number, projectID, err := payableTx(ctx, tx, id)
		if err != nil {
			return err
		}
		var credit any
		terms := "contado"
		if creditDays > 0 {
			credit = creditDays
			terms = fmt.Sprintf("crédito %d días", creditDays)
		}
		if _, err := tx.ExecContext(ctx, `UPDATE supplier_payables SET credit_days = ?, due_on = ? WHERE id = ?`,
			credit, nullIfEmpty(dueOn), id); err != nil {
			return err
		}
		note := "Cuenta por pagar de " + number + ": " + terms
		if dueOn != "" {
			note += ", vence el " + dayText(dueOn)
		}
		return projectHistory(ctx, tx, projectID, userID, note+".")
	})
}

// RecordSupplierInvoice records the supplier's factura on cuenta id from its stamped XML
// (and, optionally, its PDF): folio fiscal, folio, date, emisor, receptor, amounts
// (retenciones included), moneda, método and forma de pago, all read from the XML. A
// problem with the file, or a folio fiscal already recorded, is a *ManualError. A cuenta
// that already has a factura in force is ErrBadTransition: that one is removed first.
func (s *Store) RecordSupplierInvoice(ctx context.Context, id, userID int64, xmlDoc []byte, pdf *NewFile) error {
	if len(xmlDoc) == 0 || len(xmlDoc) > MaxCFDISize {
		return manualErr("Sube el XML de la factura (hasta 1 MB).")
	}
	x, err := cfdi.Parse(string(xmlDoc))
	if err != nil {
		return manualErr("El archivo no es un CFDI timbrado: no trae folio fiscal.")
	}
	if x.TipoDeComprobante != "I" {
		return manualErr("El XML no es una factura (tipo de comprobante I, ingreso); es de tipo %q.", x.TipoDeComprobante)
	}
	if x.MetodoPago != "PUE" && x.MetodoPago != "PPD" {
		return manualErr("El XML no dice si la factura es PUE o PPD.")
	}
	if x.Moneda != "MXN" && x.Moneda != "USD" {
		return manualErr("La factura está en %q; solo se registran facturas en MXN o USD.", x.Moneda)
	}
	amounts := map[string]money.Centavos{}
	for name, v := range map[string]string{"subtotal": x.SubTotal, "total": x.Total,
		"IVA": x.Impuestos.TotalImpuestosTrasladados, "retenciones": x.Impuestos.TotalImpuestosRetenidos} {
		if v == "" {
			continue
		}
		c, err := xmlCentavos(v)
		if err != nil {
			return manualErr("No se pudo leer el %s del XML.", name)
		}
		amounts[name] = c
	}
	retISR, retIVA, err := xmlRetenciones(x)
	if err != nil {
		return manualErr("No se pudieron leer las retenciones del XML.")
	}
	issued := issuedOn(string(xmlDoc))
	if issued == "" {
		return manualErr("No se pudo leer la fecha de la factura del XML.")
	}
	if pdf != nil && (strings.TrimSpace(pdf.Filename) == "" || len(pdf.Data) == 0) {
		pdf = nil
	}
	uuid := x.UUID()
	return s.inTx(ctx, "record supplier invoice", func(tx *sql.Tx) error {
		number, projectID, err := payableTx(ctx, tx, id)
		if err != nil {
			return err
		}
		var has int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM supplier_invoices WHERE payable_id = ? AND removed_at IS NULL`, id).Scan(&has); err != nil {
			return err
		}
		if has > 0 {
			return ErrBadTransition
		}
		var other string
		err = tx.QueryRowContext(ctx, `
			SELECT COALESCE(po.number, '') FROM supplier_invoices si
			JOIN supplier_payables pa ON pa.id = si.payable_id
			JOIN purchase_orders po ON po.id = pa.purchase_order_id
			WHERE si.uuid = ? AND si.removed_at IS NULL`, uuid).Scan(&other)
		if err == nil {
			return manualErr("Esa factura ya está registrada en la orden de compra %s (folio fiscal %s).", other, uuid)
		} else if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		var ours int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM comprobantes WHERE uuid = ?`, uuid).Scan(&ours); err != nil {
			return err
		}
		if ours > 0 {
			return manualErr("Esa es una factura que Cladex le hizo a un cliente, no la del proveedor (folio fiscal %s).", uuid)
		}
		var pdfName, pdfData any
		if pdf != nil {
			pdfName, pdfData = strings.TrimSpace(pdf.Filename), pdf.Data
		}
		folio := xmlFolio(x)
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO supplier_invoices (payable_id, uuid, folio, issued_on, emisor_rfc, emisor_nombre, receptor_rfc,
				metodo_pago, forma_pago, moneda, subtotal, iva, retenciones, retencion_isr, retencion_iva, total, xml,
				pdf_name, pdf, created_by)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			id, uuid, nullIfEmpty(folio), issued, strings.ToUpper(x.Emisor.Rfc), x.Emisor.Nombre, strings.ToUpper(x.Receptor.Rfc),
			x.MetodoPago, nullIfEmpty(x.FormaPago), x.Moneda, amounts["subtotal"], amounts["IVA"], amounts["retenciones"],
			retISR, retIVA, amounts["total"], string(xmlDoc), pdfName, pdfData, userID); err != nil {
			return err
		}
		name := "Factura del proveedor"
		if folio != "" {
			name += " " + folio
		}
		return projectHistory(ctx, tx, projectID, userID, fmt.Sprintf("%s registrada en %s (%s, emitida el %s): %s %s · Folio fiscal %s",
			name, number, x.MetodoPago, dayText(issued), amounts["total"].String(), x.Moneda, uuid))
	})
}

// AcceptInvoiceDifference is "Ignorar" on a factura whose total doesn't match its O.C.'s:
// the difference is accepted, and who did it is kept and goes to the history.
func (s *Store) AcceptInvoiceDifference(ctx context.Context, id, userID int64) error {
	return s.inTx(ctx, "accept invoice difference", func(tx *sql.Tx) error {
		number, projectID, err := payableTx(ctx, tx, id)
		if err != nil {
			return err
		}
		var diff money.Centavos
		var moneda string
		err = tx.QueryRowContext(ctx, `
			SELECT si.total - po.total, si.moneda FROM supplier_invoices si
			JOIN supplier_payables pa ON pa.id = si.payable_id
			JOIN purchase_orders po ON po.id = pa.purchase_order_id
			WHERE si.payable_id = ? AND si.removed_at IS NULL AND si.difference_accepted_by IS NULL`, id).Scan(&diff, &moneda)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrBadTransition
		}
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `
			UPDATE supplier_invoices SET difference_accepted_by = ?, difference_accepted_at = strftime('%Y-%m-%dT%H:%M:%fZ', 'now')
			WHERE payable_id = ? AND removed_at IS NULL`, userID, id); err != nil {
			return err
		}
		return projectHistory(ctx, tx, projectID, userID,
			fmt.Sprintf("Diferencia de %s %s entre la factura del proveedor y %s aceptada.", signed(diff), moneda, number))
	})
}

// signed is an amount with its sign: +$3.00, -$3.00.
func signed(c money.Centavos) string {
	if c < 0 {
		return "-" + (-c).String()
	}
	return "+" + c.String()
}

// RemoveSupplierInvoice takes the factura in force off cuenta id, with the reason (required),
// so the right one can be uploaded. The row stays, marked removed; payments stay.
func (s *Store) RemoveSupplierInvoice(ctx context.Context, id, userID int64, reason string) error {
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return ErrBadTransition
	}
	return s.inTx(ctx, "remove supplier invoice", func(tx *sql.Tx) error {
		number, projectID, err := payableTx(ctx, tx, id)
		if err != nil {
			return err
		}
		var uuid string
		err = tx.QueryRowContext(ctx, `SELECT uuid FROM supplier_invoices WHERE payable_id = ? AND removed_at IS NULL`, id).Scan(&uuid)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrBadTransition
		}
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `
			UPDATE supplier_invoices SET removed_by = ?, removed_at = strftime('%Y-%m-%dT%H:%M:%fZ', 'now'), remove_reason = ?
			WHERE payable_id = ? AND removed_at IS NULL`, userID, reason, id); err != nil {
			return err
		}
		return projectHistory(ctx, tx, projectID, userID,
			"Factura del proveedor quitada de "+number+" · Folio fiscal "+uuid+".\n"+reason)
	})
}

// RecordSupplierPayment records a payment to the supplier on cuenta id: amount (more than
// zero and no more than the saldo, else ErrPaymentOverBalance), the day (YYYY-MM-DD), how
// it was paid (formaPago, a c_FormaPago code other than 99) and, optionally, its
// comprobante. The proyecto's history gets "Pago al proveedor …".
func (s *Store) RecordSupplierPayment(ctx context.Context, id, userID int64, amount money.Centavos, paidOn, formaPago string, file *NewFile) error {
	if _, err := time.Parse("2006-01-02", paidOn); err != nil || amount <= 0 || !PaymentFormKnown(formaPago) ||
		file != nil && (strings.TrimSpace(file.Filename) == "" || len(file.Data) == 0) {
		return ErrBadTransition
	}
	return s.inTx(ctx, "record supplier payment", func(tx *sql.Tx) error {
		number, projectID, err := payableTx(ctx, tx, id)
		if err != nil {
			return err
		}
		var owed, paid money.Centavos
		var moneda string
		if err := tx.QueryRowContext(ctx, `
			SELECT COALESCE(si.total, po.total), COALESCE(si.moneda, po.currency),
				COALESCE((SELECT SUM(amount) FROM supplier_payments sp WHERE sp.payable_id = pa.id AND sp.deleted_at IS NULL), 0)
			FROM supplier_payables pa
			JOIN purchase_orders po ON po.id = pa.purchase_order_id
			LEFT JOIN supplier_invoices si ON si.payable_id = pa.id AND si.removed_at IS NULL
			WHERE pa.id = ?`, id).Scan(&owed, &moneda, &paid); err != nil {
			return err
		}
		if amount > owed-paid {
			return ErrPaymentOverBalance
		}
		var name, ctype, data any
		if file != nil {
			name, ctype, data = strings.TrimSpace(file.Filename), file.ContentType, file.Data
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO supplier_payments (payable_id, amount, paid_on, forma_pago, file_name, file_type, file, created_by)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, id, amount, paidOn, formaPago, name, ctype, data, userID); err != nil {
			return err
		}
		note := fmt.Sprintf("Pago al proveedor de %s: %s %s el %s", number, amount.String(), moneda, dayText(paidOn))
		if file != nil {
			note += " con comprobante"
		}
		return projectHistory(ctx, tx, projectID, userID, note+".")
	})
}

// DeleteSupplierPayment takes a payment recorded by mistake off cuenta id, with the reason
// (required). The row stays, marked deleted. It works on a cancelled O.C.'s cuenta too.
func (s *Store) DeleteSupplierPayment(ctx context.Context, id, paymentID, userID int64, reason string) error {
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return ErrBadTransition
	}
	return s.inTx(ctx, "delete supplier payment", func(tx *sql.Tx) error {
		var amount money.Centavos
		var paidOn, number string
		var projectID int64
		err := tx.QueryRowContext(ctx, `
			SELECT sp.amount, sp.paid_on, COALESCE(po.number, ''), po.project_id FROM supplier_payments sp
			JOIN supplier_payables pa ON pa.id = sp.payable_id
			JOIN purchase_orders po ON po.id = pa.purchase_order_id
			WHERE sp.id = ? AND sp.payable_id = ? AND sp.deleted_at IS NULL`, paymentID, id).Scan(&amount, &paidOn, &number, &projectID)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrBadTransition
		}
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `
			UPDATE supplier_payments SET deleted_by = ?, deleted_at = strftime('%Y-%m-%dT%H:%M:%fZ', 'now'), delete_reason = ?
			WHERE id = ?`, userID, reason, paymentID); err != nil {
			return err
		}
		return projectHistory(ctx, tx, projectID, userID,
			"Pago al proveedor eliminado de "+number+": "+amount.String()+" del "+dayText(paidOn)+".\n"+reason)
	})
}

// SupplierInvoiceFile returns the XML ("xml") or PDF ("pdf") of cuenta id's factura in force:
// its name, type and bytes; empty when there is none.
func (s *Store) SupplierInvoiceFile(ctx context.Context, id int64, kind string) (name, ctype string, data []byte, err error) {
	var uuid string
	var pdfName sql.NullString
	var xmlDoc string
	var pdf []byte
	err = s.db.QueryRowContext(ctx, `
		SELECT uuid, xml, pdf_name, pdf FROM supplier_invoices WHERE payable_id = ? AND removed_at IS NULL`, id).
		Scan(&uuid, &xmlDoc, &pdfName, &pdf)
	if errors.Is(err, sql.ErrNoRows) {
		return "", "", nil, nil
	}
	if err != nil {
		return "", "", nil, fmt.Errorf("store: supplier invoice file of %d: %w", id, err)
	}
	switch {
	case kind == "xml":
		return uuid + ".xml", "application/xml", []byte(xmlDoc), nil
	case kind == "pdf" && pdfName.Valid:
		return pdfName.String, "application/pdf", pdf, nil
	}
	return "", "", nil, nil
}

// SupplierPaymentFile returns the comprobante of payment paymentID of cuenta id; empty when
// it has none.
func (s *Store) SupplierPaymentFile(ctx context.Context, id, paymentID int64) (name, ctype string, data []byte, err error) {
	var n, t sql.NullString
	err = s.db.QueryRowContext(ctx, `
		SELECT file_name, file_type, file FROM supplier_payments WHERE id = ? AND payable_id = ? AND deleted_at IS NULL`,
		paymentID, id).Scan(&n, &t, &data)
	if errors.Is(err, sql.ErrNoRows) || err == nil && !n.Valid {
		return "", "", nil, nil
	}
	if err != nil {
		return "", "", nil, fmt.Errorf("store: supplier payment file %d: %w", paymentID, err)
	}
	return n.String, t.String, data, nil
}
