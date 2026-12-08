package store

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/gerrygoo/cladex-web/internal/cfdi"
	"github.com/gerrygoo/cladex-web/internal/money"
	"github.com/gerrygoo/cladex-web/internal/satcat"
)

// Comprobante statuses (migrations/0024_facturacion.sql).
const (
	CompBorrador     = "borrador"
	CompLista        = "lista"
	CompTimbrando    = "timbrando"
	CompIncierto     = "incierto"
	CompRechazada    = "rechazada"
	CompTimbrada     = "timbrada"
	CompCancelPend   = "cancelacion_pendiente"
	CompCancelada    = "cancelada"
	TipoFactura      = "factura"
	TipoPago         = "pago"
	staleStampWindow = 2 * time.Minute
)

// ComprobanteStatusLabels are the words users see for each status.
var ComprobanteStatusLabels = map[string]string{
	CompBorrador:   "Borrador",
	CompLista:      "Lista para timbrar",
	CompTimbrando:  "Timbrando",
	CompIncierto:   "Timbrado incierto",
	CompRechazada:  "Rechazada",
	CompTimbrada:   "Timbrada",
	CompCancelPend: "Cancelación en espera",
	CompCancelada:  "Cancelada",
}

// ErrComprobanteState is returned when an action doesn't fit the comprobante's (or its
// proyecto's) current state; the caller re-reads it and says why.
var ErrComprobanteState = errors.New("store: comprobante is not in a state for that")

// Comprobante is a comprobantes row with its conceptos and what its screens show next to
// it.
type Comprobante struct {
	ID                int64
	Tipo              string
	ProjectID         int64
	ProjectFolio      string
	ProjectStatus     string
	QuoteID           int64
	QuoteFolio        string
	RelatedID         int64
	Status            string
	Serie             string
	Folio             int64 // 0 until the first validation
	UsoCFDI           string
	MetodoPago        string
	FormaPago         string
	Moneda            string
	TipoCambioMicros  *money.Micros
	Recipients        string
	PagoFecha         string
	Subtotal          money.Centavos
	IVA               money.Centavos
	Total             money.Centavos
	Request           string
	RequestSHA256     string
	Sandbox           bool
	Error             string
	UUID              string
	XML               string
	StampedAt         string
	EmailSent         bool
	CancelMotivo      string
	CancelSustitucion string
	CancelAcuse       string
	CancelledAt       string
	CreatedByName     string
	CreatedAt         string
	UpdatedAt         string
	// Origen is OrigenTimbrado (stamped by the app) or OrigenManual (issued outside it,
	// its XML uploaded, #63). ExtFolio is a manual one's serie and folio from its XML, and
	// PDFFileID the PDF uploaded with it (a project_files row), 0 when none.
	Origen    string
	ExtFolio  string
	PDFFileID int64
	// QuoteTotal is the total of the quote it bills, with IVA.
	QuoteTotal money.Centavos
	// For a comprobante de pago (#83): PaymentID is the payment in Cobro it covers (0 for
	// one made before payments were linked), Parcialidad its number among the factura's
	// complementos, and SaldoAnterior what the factura still owed before it (Total is what
	// it pays). ComprobanteByID fills them.
	PaymentID     int64
	Parcialidad   int
	SaldoAnterior money.Centavos
	// CondicionesComerciales is a factura's note for its CondicionesDePago (#92), and
	// CreditDays its proyecto's days of credit (0 for contado), read live.
	CondicionesComerciales string
	CreditDays             int
	// Customer is the receptor, read live from the customer while the comprobante is a
	// draft (the stamped XML is what counts after).
	Customer  Customer
	Conceptos []ComprobanteConcepto
}

// SerieFolio is how a comprobante is named: "F-12", or "" before its first validation. A
// manual one goes by its XML's serie and folio.
func (c Comprobante) SerieFolio() string {
	if c.Origen == OrigenManual {
		return c.ExtFolio
	}
	if c.Folio == 0 {
		return ""
	}
	return fmt.Sprintf("%s-%d", c.Serie, c.Folio)
}

// Editable reports whether the comprobante is still a draft or can go back to one.
func (c Comprobante) Editable() bool {
	return c.Status == CompBorrador || c.Status == CompLista || c.Status == CompRechazada
}

// ComprobanteConcepto is one line of a factura.
type ComprobanteConcepto struct {
	ID              int64
	LineNo          int
	SATProductCode  string
	SATUnitCode     string
	UnitName        string
	Description     string
	QtyMilli        money.Milli
	UnitPriceMicros money.Micros
	Importe         money.Centavos
	IVA             money.Centavos
	// ProductID and SKU are the catalog product of the quote line it comes from; 0 and ""
	// for a free line.
	ProductID int64
	SKU       string
}

// ComprobanteEvent is one entry of a comprobante's history.
type ComprobanteEvent struct {
	Event     string
	Detail    string
	UserName  string
	CreatedAt string
}

const comprobanteCols = `
	c.id, c.tipo, c.project_id, p.folio, p.status, COALESCE(c.quote_id, 0), COALESCE(q.folio, ''),
	COALESCE(c.related_id, 0), c.status, COALESCE(c.serie, ''), COALESCE(c.folio, 0),
	COALESCE(c.uso_cfdi, ''), COALESCE(c.metodo_pago, ''), COALESCE(c.forma_pago, ''), c.moneda,
	c.tipo_cambio_micros, COALESCE(c.recipients, ''), COALESCE(c.pago_fecha, ''),
	c.subtotal, c.iva, c.total, COALESCE(c.request, ''), COALESCE(c.request_sha256, ''),
	COALESCE(c.sandbox, 0), COALESCE(c.error, ''), COALESCE(c.uuid, ''), COALESCE(c.xml, ''),
	COALESCE(c.stamped_at, ''), COALESCE(c.email_sent, 0), COALESCE(c.cancel_motivo, ''),
	COALESCE(c.cancel_sustitucion, ''), COALESCE(c.cancel_acuse, ''), COALESCE(c.cancelled_at, ''),
	u.name, c.created_at, c.updated_at, c.origen, COALESCE(c.ext_folio, ''), COALESCE(c.pdf_file_id, 0),
	COALESCE(q.total, 0), p.customer_id, COALESCE(c.condiciones_comerciales, ''), COALESCE(p.credit_days, 0)`

const comprobanteFrom = `
	FROM comprobantes c
	JOIN projects p ON p.id = c.project_id
	JOIN users u ON u.id = c.created_by
	LEFT JOIN quotes q ON q.id = c.quote_id`

func scanComprobante(row interface{ Scan(...any) error }) (*Comprobante, error) {
	var c Comprobante
	var tc sql.NullInt64
	var sandbox, email int
	err := row.Scan(&c.ID, &c.Tipo, &c.ProjectID, &c.ProjectFolio, &c.ProjectStatus, &c.QuoteID, &c.QuoteFolio,
		&c.RelatedID, &c.Status, &c.Serie, &c.Folio, &c.UsoCFDI, &c.MetodoPago, &c.FormaPago, &c.Moneda,
		&tc, &c.Recipients, &c.PagoFecha, &c.Subtotal, &c.IVA, &c.Total, &c.Request, &c.RequestSHA256,
		&sandbox, &c.Error, &c.UUID, &c.XML, &c.StampedAt, &email, &c.CancelMotivo, &c.CancelSustitucion,
		&c.CancelAcuse, &c.CancelledAt, &c.CreatedByName, &c.CreatedAt, &c.UpdatedAt,
		&c.Origen, &c.ExtFolio, &c.PDFFileID, &c.QuoteTotal, &c.Customer.ID, &c.CondicionesComerciales, &c.CreditDays)
	if err != nil {
		return nil, err
	}
	if tc.Valid {
		m := money.Micros(tc.Int64)
		c.TipoCambioMicros = &m
	}
	c.Sandbox, c.EmailSent = sandbox == 1, email == 1
	return &c, nil
}

// ComprobanteByID returns a comprobante with its conceptos and customer, or nil.
func (s *Store) ComprobanteByID(ctx context.Context, id int64) (*Comprobante, error) {
	c, err := scanComprobante(s.db.QueryRowContext(ctx, `SELECT `+comprobanteCols+comprobanteFrom+` WHERE c.id = ?`, id))
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("store: comprobante %d: %w", id, err)
	}
	cust, err := s.CustomerByID(ctx, c.Customer.ID)
	if err != nil {
		return nil, err
	}
	if cust == nil { // a soft-deleted customer still is the receptor
		row := s.db.QueryRowContext(ctx, `SELECT `+customerSelectCols+` FROM customers WHERE id = ?`, c.Customer.ID)
		if cust, err = scanCustomer(row); err != nil || cust == nil {
			return nil, fmt.Errorf("store: comprobante %d customer: %w", id, err)
		}
	}
	c.Customer = *cust
	if c.Tipo == TipoPago {
		if err := s.pagoPlace(ctx, c); err != nil {
			return nil, err
		}
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT cc.id, cc.line_no, COALESCE(cc.sat_product_code, ''), COALESCE(cc.sat_unit_code, ''), COALESCE(cc.unit_name, ''),
			cc.description, cc.qty_milli, cc.unit_price_micros, cc.importe, cc.iva, COALESCE(pr.id, 0), COALESCE(pr.sku, '')
		FROM comprobante_conceptos cc
		LEFT JOIN quote_lines ql ON ql.id = cc.quote_line_id
		LEFT JOIN products pr ON pr.id = ql.product_id
		WHERE cc.comprobante_id = ? ORDER BY cc.line_no`, id)
	if err != nil {
		return nil, fmt.Errorf("store: comprobante %d conceptos: %w", id, err)
	}
	defer rows.Close()
	for rows.Next() {
		var l ComprobanteConcepto
		if err := rows.Scan(&l.ID, &l.LineNo, &l.SATProductCode, &l.SATUnitCode, &l.UnitName, &l.Description,
			&l.QtyMilli, &l.UnitPriceMicros, &l.Importe, &l.IVA, &l.ProductID, &l.SKU); err != nil {
			return nil, fmt.Errorf("store: comprobante %d conceptos: %w", id, err)
		}
		c.Conceptos = append(c.Conceptos, l)
	}
	return c, rows.Err()
}

// validComprobante is the SQL condition of a comprobante that counts: stamped, and not
// cancelled (a cancellation still waiting on the receptor counts until it goes through).
const validComprobante = `status IN ('timbrada', 'cancelacion_pendiente')`

// pagoPlace fills a comprobante de pago's PaymentID, Parcialidad and SaldoAnterior. The
// complementos before it are the factura's valid ones other than itself (for a stamped
// one, those made before it): it is the next parcialidad, and the saldo anterior is the
// factura's total less what they paid.
func (s *Store) pagoPlace(ctx context.Context, c *Comprobante) error {
	var factura money.Centavos
	if err := s.db.QueryRowContext(ctx, `SELECT total FROM comprobantes WHERE id = ?`, c.RelatedID).Scan(&factura); err != nil {
		return fmt.Errorf("store: comprobante %d factura: %w", c.ID, err)
	}
	var n int
	var paid money.Centavos
	if err := s.db.QueryRowContext(ctx, `
		SELECT count(*), COALESCE(SUM(total), 0) FROM comprobantes
		WHERE related_id = ? AND tipo = 'pago' AND id != ? AND `+validComprobante+`
			AND NOT (? AND id > ?)`, c.RelatedID, c.ID, c.Status == CompTimbrada || c.Status == CompCancelPend || c.Status == CompCancelada, c.ID).Scan(&n, &paid); err != nil {
		return fmt.Errorf("store: comprobante %d parcialidad: %w", c.ID, err)
	}
	c.Parcialidad, c.SaldoAnterior = n+1, factura-paid
	err := s.db.QueryRowContext(ctx, `SELECT id FROM payments WHERE comprobante_id = ? AND deleted_at IS NULL`, c.ID).Scan(&c.PaymentID)
	if err != nil && err != sql.ErrNoRows {
		return fmt.Errorf("store: comprobante %d payment: %w", c.ID, err)
	}
	return nil
}

// ListComprobantes returns comprobantes, newest first, without conceptos: a proyecto's
// when projectID isn't 0, every one otherwise.
func (s *Store) ListComprobantes(ctx context.Context, projectID int64) ([]Comprobante, error) {
	where, args := "", []any{}
	if projectID != 0 {
		where, args = " WHERE c.project_id = ?", append(args, projectID)
	}
	rows, err := s.db.QueryContext(ctx, `SELECT `+comprobanteCols+`, cu.name`+comprobanteFrom+`
		JOIN customers cu ON cu.id = p.customer_id`+where+` ORDER BY c.id DESC`, args...)
	if err != nil {
		return nil, fmt.Errorf("store: comprobantes: %w", err)
	}
	defer rows.Close()
	var out []Comprobante
	for rows.Next() {
		var name string
		c, err := scanComprobante(scanAppend{rows, &name})
		if err != nil {
			return nil, fmt.Errorf("store: comprobantes: %w", err)
		}
		c.Customer.Name = name
		out = append(out, *c)
	}
	return out, rows.Err()
}

// scanAppend scans a row with extra trailing columns into extra.
type scanAppend struct {
	rows  *sql.Rows
	extra *string
}

func (s scanAppend) Scan(dest ...any) error { return s.rows.Scan(append(dest, s.extra)...) }

// ListComprobanteEvents returns a comprobante's history, oldest first.
func (s *Store) ListComprobanteEvents(ctx context.Context, id int64) ([]ComprobanteEvent, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT e.event, COALESCE(e.detail, ''), COALESCE(u.name, ''), e.created_at
		FROM comprobante_events e LEFT JOIN users u ON u.id = e.user_id
		WHERE e.comprobante_id = ? ORDER BY e.id`, id)
	if err != nil {
		return nil, fmt.Errorf("store: comprobante %d events: %w", id, err)
	}
	defer rows.Close()
	var out []ComprobanteEvent
	for rows.Next() {
		var e ComprobanteEvent
		if err := rows.Scan(&e.Event, &e.Detail, &e.UserName, &e.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func addEvent(ctx context.Context, tx *sql.Tx, id, userID int64, event string, detail any) error {
	var d any
	switch v := detail.(type) {
	case nil:
	case string:
		d = v
	default:
		b, err := json.Marshal(v)
		if err != nil {
			return err
		}
		d = string(b)
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO comprobante_events (comprobante_id, event, detail, user_id) VALUES (?, ?, ?, ?)`,
		id, event, d, nullIfZero(userID))
	return err
}

// ivaOf is 16% of an importe, rounded half up to the centavo.
func ivaOf(importe money.Centavos) money.Centavos {
	return money.Centavos(money.RoundHalfUp(int64(importe)*16, 100))
}

func (s *Store) inTx(ctx context.Context, what string, fn func(tx *sql.Tx) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("store: %s: %w", what, err)
	}
	defer tx.Rollback()
	if err := stampActor(ctx, tx); err != nil {
		return err
	}
	if err := fn(tx); err != nil {
		if errors.Is(err, ErrComprobanteState) {
			return err
		}
		return fmt.Errorf("store: %s: %w", what, err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("store: %s: %w", what, err)
	}
	return nil
}

// activeComprobante is a proyecto's factura (not a replacement) that isn't cancelled, 0
// when none.
func activeFactura(ctx context.Context, tx *sql.Tx, projectID int64) (int64, error) {
	var id int64
	err := tx.QueryRowContext(ctx, `
		SELECT id FROM comprobantes
		WHERE project_id = ? AND tipo = 'factura' AND related_id IS NULL AND status != 'cancelada'
		ORDER BY id DESC LIMIT 1`, projectID).Scan(&id)
	if err == sql.ErrNoRows {
		return 0, nil
	}
	return id, err
}

// CreateFacturaDraft starts the factura of a proyecto en curso (with its purchase
// order on record) from its issued quote: its lines (amounts as quoted), the customer's
// uso de CFDI and email, the proyecto's método de pago as the starting choice when it has
// one (proyectos received before issue #61; otherwise it is chosen on the draft, and
// P.P.D. facturas carry forma de pago 99), and each line's SAT codes. Those are the
// product's own "Datos para facturar" (issue #62), the unit's name
// as the SAT's catalog has it; where the product has none yet, or for a free line, the
// previous defaults: the quote type's familia's c_ClaveProdServ and the c_ClaveUnidad of
// the product's unit (a kg-priced type's line is quoted per metre whatever the product's
// catalog unit, kg, so it takes the metro unit). A product invoiced in KGM on a quote
// priced per metre by weight (QG, QS) is turned into kilos, its importe unchanged
// (invoiceInKilos). Every code stays editable on the draft. A proyecto has one factura at a time; a cancelled one
// doesn't count.
func (s *Store) CreateFacturaDraft(ctx context.Context, projectID, userID int64) (int64, error) {
	var id int64
	err := s.inTx(ctx, "create factura draft", func(tx *sql.Tx) error {
		var status, ocNumber, method, use, email, currency, familyCode string
		var quoteID int64
		var kgPriced, byWeight bool
		err := tx.QueryRowContext(ctx, `
			SELECT p.status, COALESCE(p.oc_number, ''), COALESCE(p.payment_method, ''), COALESCE(cu.cfdi_use, ''), COALESCE(cu.email, ''),
				q.id, COALESCE(q.currency, 'MXN'), COALESCE(f.sat_product_code, ''), COALESCE(q.kg_priced_snapshot, t.kg_priced),
				COALESCE(q.kg_priced_snapshot, t.kg_priced) OR COALESCE(q.copper_price_margin_snapshot, t.copper_price_margin)
			FROM projects p
			JOIN customers cu ON cu.id = p.customer_id
			JOIN quotes q ON q.project_id = p.id AND q.status = 'emitida'
			JOIN quote_types t ON t.id = q.quote_type_id
			LEFT JOIN product_families f ON f.id = t.family_id
			WHERE p.id = ?`, projectID).Scan(&status, &ocNumber, &method, &use, &email, &quoteID, &currency, &familyCode, &kgPriced, &byWeight)
		if err == sql.ErrNoRows || err == nil && (status != StageEnCurso || ocNumber == "") {
			return ErrComprobanteState
		}
		if err != nil {
			return err
		}
		if existing, err := activeFactura(ctx, tx, projectID); err != nil || existing != 0 {
			if err != nil {
				return err
			}
			return ErrComprobanteState
		}
		forma := ""
		if method == "PPD" {
			forma = "99"
		}
		res, err := tx.ExecContext(ctx, `
			INSERT INTO comprobantes (tipo, project_id, quote_id, uso_cfdi, metodo_pago, forma_pago, moneda, recipients, created_by)
			VALUES ('factura', ?, ?, NULLIF(?, ''), NULLIF(?, ''), NULLIF(?, ''), ?, NULLIF(?, ''), ?)`,
			projectID, quoteID, use, method, forma, currency, strings.TrimSpace(email), userID)
		if err != nil {
			return err
		}
		if id, err = res.LastInsertId(); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO comprobante_conceptos (comprobante_id, line_no, quote_line_id, sat_product_code, sat_unit_code,
				unit_name, description, qty_milli, unit_price_micros, importe, iva)
			SELECT ?, l.line_no, l.id, COALESCE(pr.sat_product_code, NULLIF(?, '')),
				CASE WHEN own.code IS NOT NULL THEN own.code ELSE un.sat_code END,
				CASE WHEN own.code IS NOT NULL THEN NULL ELSE un.name END,
				REPLACE(l.description_snapshot, char(10), ' '), l.qty_milli,
				l.unit_price_micros, l.line_total, 0
			FROM quote_lines l
			LEFT JOIN products pr ON pr.id = l.product_id
			LEFT JOIN (SELECT id, sat_unit_code AS code FROM products) own ON own.id = pr.id
			LEFT JOIN units un ON un.id = CASE WHEN pr.id IS NOT NULL AND ? THEN (SELECT id FROM units WHERE code = 'm') ELSE pr.unit_id END
			WHERE l.quote_id = ? ORDER BY l.line_no`, id, familyCode, kgPriced, quoteID); err != nil {
			return err
		}
		if byWeight {
			if err := invoiceInKilos(ctx, tx, id); err != nil {
				return err
			}
		}
		if err := nameSATUnits(ctx, tx, id); err != nil {
			return err
		}
		if err := recomputeTotals(ctx, tx, id); err != nil {
			return err
		}
		return addEvent(ctx, tx, id, userID, "created", nil)
	})
	return id, err
}

// nameSATUnits gives the conceptos that took their product's own c_ClaveUnidad the
// unit's name from the SAT's catalog ("Carrete" for XRL), the CFDI's Unidad.
func nameSATUnits(ctx context.Context, tx *sql.Tx, id int64) error {
	rows, err := tx.QueryContext(ctx, `
		SELECT id, sat_unit_code FROM comprobante_conceptos
		WHERE comprobante_id = ? AND sat_unit_code IS NOT NULL AND unit_name IS NULL`, id)
	if err != nil {
		return err
	}
	names := map[int64]string{}
	for rows.Next() {
		var cid int64
		var code string
		if err := rows.Scan(&cid, &code); err != nil {
			rows.Close()
			return err
		}
		if u, ok := satcat.Unit(code); ok {
			names[cid] = u.Description
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for cid, name := range names {
		if _, err := tx.ExecContext(ctx, `UPDATE comprobante_conceptos SET unit_name = ? WHERE id = ?`, name, cid); err != nil {
			return err
		}
	}
	return nil
}

// recomputeTotals sets each concepto's IVA and the comprobante's totals from its
// conceptos: IVA per line, rounded, then added up, as the CFDI states it.
func recomputeTotals(ctx context.Context, tx *sql.Tx, id int64) error {
	rows, err := tx.QueryContext(ctx, `SELECT id, importe FROM comprobante_conceptos WHERE comprobante_id = ?`, id)
	if err != nil {
		return err
	}
	type line struct {
		id      int64
		importe money.Centavos
	}
	var lines []line
	for rows.Next() {
		var l line
		if err := rows.Scan(&l.id, &l.importe); err != nil {
			rows.Close()
			return err
		}
		lines = append(lines, l)
	}
	rows.Close()
	var sub, iva money.Centavos
	for _, l := range lines {
		li := ivaOf(l.importe)
		if _, err := tx.ExecContext(ctx, `UPDATE comprobante_conceptos SET iva = ? WHERE id = ?`, li, l.id); err != nil {
			return err
		}
		sub, iva = sub+l.importe, iva+li
	}
	_, err = tx.ExecContext(ctx, `UPDATE comprobantes SET subtotal = ?, iva = ?, total = ? WHERE id = ?`, sub, iva, sub+iva, id)
	return err
}

// ErrPagoOverSaldo is returned when a payment is more than what its factura still owes.
var ErrPagoOverSaldo = errors.New("store: payment is more than the factura's saldo")

// ErrPagoInProgress is returned when the factura already has a complemento de pago on
// its way (a draft, or one being stamped) for another payment: one at a time, so each
// gets the right parcialidad and saldo.
var ErrPagoInProgress = errors.New("store: another complemento de pago is in progress")

// CreatePagoDraft starts the complemento de pago for a payment in Cobro (#83): it pays the
// proyecto's stamped P.P.D. factura that payment's amount, on that payment's day, with the
// payment's forma de pago (still to pick for one recorded without it, #87), and the
// payment is linked to it. A payment that already has a
// draft returns that draft. A payment covered by a valid complemento, or with none of its
// proyecto's factura stamped P.P.D., is ErrComprobanteState; more than the factura's
// saldo, ErrPagoOverSaldo; another payment's complemento under way, ErrPagoInProgress.
func (s *Store) CreatePagoDraft(ctx context.Context, projectID, paymentID, userID int64) (int64, error) {
	var id int64
	err := s.inTx(ctx, "create pago draft", func(tx *sql.Tx) error {
		var amount money.Centavos
		var paidOn, formaPago, linkedStatus, linkedTipo string
		var linked int64
		err := tx.QueryRowContext(ctx, `
			SELECT pm.amount, pm.paid_on, COALESCE(pm.forma_pago, ''), COALESCE(pm.comprobante_id, 0), COALESCE(c.status, ''), COALESCE(c.tipo, '')
			FROM payments pm LEFT JOIN comprobantes c ON c.id = pm.comprobante_id
			WHERE pm.id = ? AND pm.project_id = ? AND pm.deleted_at IS NULL`, paymentID, projectID).
			Scan(&amount, &paidOn, &formaPago, &linked, &linkedStatus, &linkedTipo)
		if err == sql.ErrNoRows {
			return ErrComprobanteState
		}
		if err != nil {
			return err
		}
		if linked != 0 && linkedStatus != CompCancelada {
			if linkedTipo == TipoPago && linkedStatus != CompTimbrada && linkedStatus != CompCancelPend {
				id = linked
				return nil
			}
			return ErrComprobanteState
		}
		var facturaID int64
		var moneda, email string
		var tc sql.NullInt64
		var total money.Centavos
		err = tx.QueryRowContext(ctx, `
			SELECT id, moneda, tipo_cambio_micros, total, COALESCE(recipients, '') FROM comprobantes
			WHERE project_id = ? AND tipo = 'factura' AND status = 'timbrada' AND metodo_pago = 'PPD'
			ORDER BY id DESC LIMIT 1`, projectID).Scan(&facturaID, &moneda, &tc, &total, &email)
		if err == sql.ErrNoRows {
			return ErrComprobanteState
		}
		if err != nil {
			return err
		}
		var open int
		var covered money.Centavos
		if err := tx.QueryRowContext(ctx, `
			SELECT COALESCE(SUM(status NOT IN ('timbrada', 'cancelacion_pendiente', 'cancelada')), 0),
				COALESCE(SUM(CASE WHEN `+validComprobante+` THEN total END), 0)
			FROM comprobantes WHERE related_id = ? AND tipo = 'pago'`, facturaID).Scan(&open, &covered); err != nil {
			return err
		}
		if open > 0 {
			return ErrPagoInProgress
		}
		if amount > total-covered {
			return ErrPagoOverSaldo
		}
		res, err := tx.ExecContext(ctx, `
			INSERT INTO comprobantes (tipo, project_id, related_id, moneda, tipo_cambio_micros, recipients, pago_fecha, forma_pago, subtotal, iva, total, created_by)
			VALUES ('pago', ?, ?, ?, ?, NULLIF(?, ''), ?, NULLIF(?, ''), 0, 0, ?, ?)`,
			projectID, facturaID, moneda, tc, email, paidOn, formaPago, amount, userID)
		if err != nil {
			return err
		}
		if id, err = res.LastInsertId(); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE payments SET comprobante_id = ? WHERE id = ?`, id, paymentID); err != nil {
			return err
		}
		return addEvent(ctx, tx, id, userID, "created", map[string]any{"payment": paymentID})
	})
	return id, err
}

// CreateReplacementDraft starts a factura that replaces a stamped one (the SAT's
// sustitución, tipo de relación 04): a copy of its lines and data, to correct before
// stamping. Once it is stamped, the original is cancelled with motivo 01 pointing at it.
func (s *Store) CreateReplacementDraft(ctx context.Context, facturaID, userID int64) (int64, error) {
	var id int64
	err := s.inTx(ctx, "create replacement draft", func(tx *sql.Tx) error {
		var status, tipo string
		if err := tx.QueryRowContext(ctx, `SELECT status, tipo FROM comprobantes WHERE id = ?`, facturaID).Scan(&status, &tipo); err != nil {
			if err == sql.ErrNoRows {
				return ErrComprobanteState
			}
			return err
		}
		if tipo != TipoFactura || status != CompTimbrada {
			return ErrComprobanteState
		}
		var n int
		if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM comprobantes WHERE related_id = ? AND tipo = 'factura' AND status != 'cancelada'`,
			facturaID).Scan(&n); err != nil {
			return err
		}
		if n > 0 {
			return ErrComprobanteState
		}
		res, err := tx.ExecContext(ctx, `
			INSERT INTO comprobantes (tipo, project_id, quote_id, related_id, uso_cfdi, metodo_pago, forma_pago, moneda,
				tipo_cambio_micros, recipients, created_by)
			SELECT 'factura', project_id, quote_id, id, uso_cfdi, metodo_pago, forma_pago, moneda, tipo_cambio_micros, recipients, ?
			FROM comprobantes WHERE id = ?`, userID, facturaID)
		if err != nil {
			return err
		}
		if id, err = res.LastInsertId(); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO comprobante_conceptos (comprobante_id, line_no, quote_line_id, sat_product_code, sat_unit_code,
				unit_name, description, qty_milli, unit_price_micros, importe, iva)
			SELECT ?, line_no, quote_line_id, sat_product_code, sat_unit_code, unit_name, description, qty_milli,
				unit_price_micros, importe, iva
			FROM comprobante_conceptos WHERE comprobante_id = ?`, id, facturaID); err != nil {
			return err
		}
		if err := recomputeTotals(ctx, tx, id); err != nil {
			return err
		}
		return addEvent(ctx, tx, id, userID, "created", map[string]any{"sustituye": facturaID})
	})
	return id, err
}

// DraftEdit is what can change on a draft. Conceptos are matched by id; amounts never
// change. MetodoPago is a factura's (PUE or PPD; "" on a comprobante de pago).
type DraftEdit struct {
	UsoCFDI          string
	MetodoPago       string
	FormaPago        string
	TipoCambioMicros *money.Micros
	Recipients       string
	PagoFecha        string
	// CondicionesComerciales is a factura's note (#92), at most MaxCondicionesComerciales
	// characters; the caller checks it.
	CondicionesComerciales string
	Conceptos              []ConceptoEdit
}

type ConceptoEdit struct {
	ID             int64
	SATProductCode string
	SATUnitCode    string
	UnitName       string
	Description    string
}

// UpdateDraft saves a draft's editable fields. A comprobante that is lista or rechazada
// goes back to borrador: its frozen request no longer matches.
func (s *Store) UpdateDraft(ctx context.Context, id, userID int64, e DraftEdit) error {
	return s.inTx(ctx, "update comprobante draft", func(tx *sql.Tx) error {
		var status string
		if err := tx.QueryRowContext(ctx, `SELECT status FROM comprobantes WHERE id = ?`, id).Scan(&status); err != nil {
			return err
		}
		if status != CompBorrador && status != CompLista && status != CompRechazada {
			return ErrComprobanteState
		}
		var tc any
		if e.TipoCambioMicros != nil {
			tc = int64(*e.TipoCambioMicros)
		}
		if _, err := tx.ExecContext(ctx, `
			UPDATE comprobantes SET status = 'borrador', uso_cfdi = NULLIF(?, ''), metodo_pago = NULLIF(?, ''),
				forma_pago = NULLIF(?, ''), tipo_cambio_micros = ?, recipients = NULLIF(?, ''), pago_fecha = NULLIF(?, ''),
				condiciones_comerciales = NULLIF(?, ''),
				request = NULL, request_sha256 = NULL, updated_at = strftime('%Y-%m-%dT%H:%M:%fZ', 'now')
			WHERE id = ?`, e.UsoCFDI, e.MetodoPago, e.FormaPago, tc, strings.TrimSpace(e.Recipients), e.PagoFecha,
			CleanCondiciones(e.CondicionesComerciales), id); err != nil {
			return err
		}
		for _, c := range e.Conceptos {
			if _, err := tx.ExecContext(ctx, `
				UPDATE comprobante_conceptos SET sat_product_code = NULLIF(?, ''), sat_unit_code = NULLIF(?, ''),
					unit_name = NULLIF(?, ''), description = ?
				WHERE id = ? AND comprobante_id = ?`,
				strings.TrimSpace(c.SATProductCode), strings.ToUpper(strings.TrimSpace(c.SATUnitCode)),
				strings.TrimSpace(c.UnitName), strings.TrimSpace(c.Description), c.ID, id); err != nil {
				return err
			}
		}
		if status != CompBorrador {
			return addEvent(ctx, tx, id, userID, "edited", map[string]string{"from": status})
		}
		return nil
	})
}

// Validate freezes a draft as lista: it assigns the serie and folio on the first
// validation (serie from the emisor), calls build with them for the exact request to
// send, and stores it and its hash. sandbox records which Facturoporti host it is meant
// for. build's error is returned as is, leaving the draft unchanged (its folio aside).
func (s *Store) Validate(ctx context.Context, id, userID int64, serie string, sandbox bool, build func(serie string, folio int64) ([]byte, error)) error {
	return s.inTx(ctx, "validate comprobante", func(tx *sql.Tx) error {
		var status, curSerie string
		var folio int64
		if err := tx.QueryRowContext(ctx, `SELECT status, COALESCE(serie, ''), COALESCE(folio, 0) FROM comprobantes WHERE id = ?`,
			id).Scan(&status, &curSerie, &folio); err != nil {
			return err
		}
		if status != CompBorrador {
			return ErrComprobanteState
		}
		if folio == 0 {
			curSerie = serie
			if err := tx.QueryRowContext(ctx, `
				INSERT INTO cfdi_folio_sequences (serie, next_number) VALUES (?, 2)
				ON CONFLICT (serie) DO UPDATE SET next_number = next_number + 1
				RETURNING next_number - 1`, serie).Scan(&folio); err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, `UPDATE comprobantes SET serie = ?, folio = ? WHERE id = ?`, curSerie, folio, id); err != nil {
				return err
			}
		}
		req, err := build(curSerie, folio)
		if err != nil {
			return err
		}
		sum := sha256.Sum256(req)
		hash := hex.EncodeToString(sum[:])
		if _, err := tx.ExecContext(ctx, `
			UPDATE comprobantes SET status = 'lista', request = ?, request_sha256 = ?, sandbox = ?, error = NULL,
				updated_at = strftime('%Y-%m-%dT%H:%M:%fZ', 'now')
			WHERE id = ?`, string(req), hash, sandbox, id); err != nil {
			return err
		}
		return addEvent(ctx, tx, id, userID, "validated", map[string]any{"serie": curSerie, "folio": folio, "sha256": hash, "sandbox": sandbox})
	})
}

// ToBorrador takes a lista or rechazada comprobante back to borrador.
func (s *Store) ToBorrador(ctx context.Context, id, userID int64) error {
	return s.inTx(ctx, "comprobante to borrador", func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `
			UPDATE comprobantes SET status = 'borrador', request = NULL, request_sha256 = NULL,
				updated_at = strftime('%Y-%m-%dT%H:%M:%fZ', 'now')
			WHERE id = ? AND status IN ('lista', 'rechazada')`, id)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n != 1 {
			return ErrComprobanteState
		}
		return addEvent(ctx, tx, id, userID, "edited", nil)
	})
}

// BeginStamp marks a comprobante timbrando and records the attempt before the call, so a
// crash mid-call leaves evidence. It takes a lista or incierto one, or one stuck
// timbrando for longer than a call can take. It returns the stored request to send:
// always the same bytes, which is what makes a resend after an unknown outcome safe.
func (s *Store) BeginStamp(ctx context.Context, id, userID int64, now time.Time) (request string, attempt int, err error) {
	err = s.inTx(ctx, "begin stamp", func(tx *sql.Tx) error {
		var status, updated, hash string
		if err := tx.QueryRowContext(ctx, `SELECT status, updated_at, COALESCE(request, ''), COALESCE(request_sha256, '') FROM comprobantes WHERE id = ?`,
			id).Scan(&status, &updated, &request, &hash); err != nil {
			return err
		}
		stale := false
		if t, err := time.Parse(time.RFC3339Nano, updated); err == nil && now.Sub(t) > staleStampWindow {
			stale = true
		}
		if request == "" || !(status == CompLista || status == CompIncierto || status == CompTimbrando && stale) {
			return ErrComprobanteState
		}
		if err := tx.QueryRowContext(ctx, `SELECT count(*) + 1 FROM comprobante_events WHERE comprobante_id = ? AND event = 'stamp_requested'`,
			id).Scan(&attempt); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE comprobantes SET status = 'timbrando', updated_at = ? WHERE id = ?`,
			now.UTC().Format(time.RFC3339Nano), id); err != nil {
			return err
		}
		return addEvent(ctx, tx, id, userID, "stamp_requested", map[string]any{"attempt": attempt, "sha256": hash})
	})
	return request, attempt, err
}

// StampOutcome is what a stamp call returned, as FinishStamp records it.
type StampOutcome struct {
	Result    string // "stamped", "refused" or "unknown"
	UUID      string
	XML       string
	EmailSent bool
	Message   string
	Raw       string
	Attempt   int
}

// FinishStamp records a stamp call's outcome. Stamped: the comprobante is timbrada, for
// good, and the proyecto's history says so in the same transaction; its stage doesn't
// change, and its Estado de facturación follows from the comprobante being timbrada.
// Refused: rechazada, with the reason. Unknown: incierto.
func (s *Store) FinishStamp(ctx context.Context, id, userID int64, o StampOutcome, now time.Time) error {
	return s.inTx(ctx, "finish stamp", func(tx *sql.Tx) error {
		var status, tipo, serie string
		var folio, projectID, relatedID int64
		if err := tx.QueryRowContext(ctx, `SELECT status, tipo, COALESCE(serie, ''), COALESCE(folio, 0), project_id, COALESCE(related_id, 0)
			FROM comprobantes WHERE id = ?`, id).Scan(&status, &tipo, &serie, &folio, &projectID, &relatedID); err != nil {
			return err
		}
		if status != CompTimbrando {
			return ErrComprobanteState
		}
		detail := map[string]any{"attempt": o.Attempt, "message": o.Message, "response": o.Raw}
		switch o.Result {
		case "stamped":
			stampedAt := now.UTC().Format(time.RFC3339Nano)
			if _, err := tx.ExecContext(ctx, `
				UPDATE comprobantes SET status = 'timbrada', uuid = ?, xml = ?, issued_on = NULLIF(?, ''), stamped_at = ?, email_sent = ?, error = NULL,
					updated_at = ?
				WHERE id = ?`, o.UUID, o.XML, issuedOn(o.XML), stampedAt, o.EmailSent, stampedAt, id); err != nil {
				return err
			}
			detail["uuid"] = o.UUID
			if err := addEvent(ctx, tx, id, userID, "stamp_succeeded", detail); err != nil {
				return err
			}
			return projectAfterStamp(ctx, tx, userID, tipo, relatedID, projectID, fmt.Sprintf("%s-%d", serie, folio), o.UUID)
		case "refused":
			if _, err := tx.ExecContext(ctx, `UPDATE comprobantes SET status = 'rechazada', error = ?, updated_at = ? WHERE id = ?`,
				o.Message, now.UTC().Format(time.RFC3339Nano), id); err != nil {
				return err
			}
			return addEvent(ctx, tx, id, userID, "stamp_refused", detail)
		default:
			if _, err := tx.ExecContext(ctx, `UPDATE comprobantes SET status = 'incierto', error = ?, updated_at = ? WHERE id = ?`,
				o.Message, now.UTC().Format(time.RFC3339Nano), id); err != nil {
				return err
			}
			return addEvent(ctx, tx, id, userID, "stamp_unknown", detail)
		}
	})
}

// issuedOn is the day a CFDI was issued (YYYY-MM-DD), from its XML's Fecha, or "" when it
// can't be read. Fecha is already local time.
func issuedOn(doc string) string {
	x, err := cfdi.Parse(doc)
	if err != nil || len(x.Fecha) < 10 {
		return ""
	}
	if _, err := time.Parse("2006-01-02", x.Fecha[:10]); err != nil {
		return ""
	}
	return x.Fecha[:10]
}

// mexicoCity is where Cladex issues its CFDIs; a stamp's day is that day there.
var mexicoCity = func() *time.Location {
	if l, err := time.LoadLocation("America/Mexico_City"); err == nil {
		return l
	}
	return time.FixedZone("CST", -6*3600)
}()

// projectAfterStamp writes the stamp into the proyecto's history. The proyecto itself
// doesn't move: its Estado de facturación is derived from its comprobantes (the
// project_states view), so a stamped factura or complemento counts by being timbrada.
func projectAfterStamp(ctx context.Context, tx *sql.Tx, userID int64, tipo string, relatedID, projectID int64, ref, uuid string) error {
	quoteID, _, err := currentQuote(ctx, tx, projectID)
	if err != nil || quoteID == 0 {
		return err
	}
	var body string
	switch {
	case tipo == TipoPago:
		body = "Comprobante de pago " + ref + " timbrado"
	case relatedID != 0:
		body = "Factura sustituida por " + ref
	default:
		body = "Factura " + ref + " timbrada"
	}
	return addProjectComment(ctx, tx, quoteID, userID, body+" · Folio fiscal "+uuid)
}

// BeginCancel records a cancellation request before the call.
func (s *Store) BeginCancel(ctx context.Context, id, userID int64, motivo, sustitucion string) error {
	return s.inTx(ctx, "begin cancel", func(tx *sql.Tx) error {
		var status string
		if err := tx.QueryRowContext(ctx, `SELECT status FROM comprobantes WHERE id = ?`, id).Scan(&status); err != nil {
			return err
		}
		if status != CompTimbrada && status != CompCancelPend {
			return ErrComprobanteState
		}
		if _, err := tx.ExecContext(ctx, `UPDATE comprobantes SET cancel_motivo = ?, cancel_sustitucion = NULLIF(?, '') WHERE id = ?`,
			motivo, sustitucion, id); err != nil {
			return err
		}
		return addEvent(ctx, tx, id, userID, "cancel_requested", map[string]string{"motivo": motivo, "sustitucion": sustitucion})
	})
}

// CancelOutcome is a cancellation call's or status check's result.
type CancelOutcome struct {
	Result  string // "cancelled", "pending", "refused", "unknown", "vigente"
	Message string
	Acuse   string
	Raw     string
}

// FinishCancel records a cancellation's outcome: cancelled, waiting on the receptor, or
// still timbrada (refused, unknown, or the receptor rejected it: "vigente").
func (s *Store) FinishCancel(ctx context.Context, id, userID int64, o CancelOutcome, now time.Time) error {
	return s.inTx(ctx, "finish cancel", func(tx *sql.Tx) error {
		ts := now.UTC().Format(time.RFC3339Nano)
		detail := map[string]string{"result": o.Result, "message": o.Message, "response": o.Raw}
		var err error
		switch o.Result {
		case "cancelled":
			_, err = tx.ExecContext(ctx, `UPDATE comprobantes SET status = 'cancelada', cancelled_at = ?, cancel_acuse = COALESCE(NULLIF(?, ''), cancel_acuse), updated_at = ?
				WHERE id = ? AND status IN ('timbrada', 'cancelacion_pendiente')`, ts, o.Acuse, ts, id)
		case "pending":
			_, err = tx.ExecContext(ctx, `UPDATE comprobantes SET status = 'cancelacion_pendiente', cancel_acuse = COALESCE(NULLIF(?, ''), cancel_acuse), updated_at = ?
				WHERE id = ? AND status IN ('timbrada', 'cancelacion_pendiente')`, o.Acuse, ts, id)
		case "vigente":
			_, err = tx.ExecContext(ctx, `UPDATE comprobantes SET status = 'timbrada', updated_at = ? WHERE id = ? AND status = 'cancelacion_pendiente'`, ts, id)
		}
		if err != nil {
			return err
		}
		return addEvent(ctx, tx, id, userID, "cancel_"+o.Result, detail)
	})
}
