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

// Gasto categories (#96), in the order the form offers them.
var GastoCategorias = []string{"gasolina", "alimentos", "casetas", "hospedaje", "otros"}

// GastoCategoriaLabels are the words users see for each categoría.
var GastoCategoriaLabels = map[string]string{
	"gasolina": "Gasolina", "alimentos": "Alimentos", "casetas": "Casetas", "hospedaje": "Hospedaje", "otros": "Otros",
}

// The answers to "¿Cómo pagaste?", in the order the form offers them.
const (
	PagoEfectivo        = "efectivo"
	PagoTransferencia   = "transferencia"
	PagoDebitoCladex    = "debito_cladex"
	PagoDebitoPersonal  = "debito_personal"
	PagoCreditoPersonal = "credito_personal"
)

var GastoPagos = []string{PagoEfectivo, PagoTransferencia, PagoDebitoCladex, PagoDebitoPersonal, PagoCreditoPersonal}

// GastoPagoLabels are the words users see for each answer.
var GastoPagoLabels = map[string]string{
	PagoEfectivo:        "Efectivo",
	PagoTransferencia:   "Transferencia",
	PagoDebitoCladex:    "Tarjeta de débito de CLADEX",
	PagoDebitoPersonal:  "Tarjeta de débito personal",
	PagoCreditoPersonal: "Tarjeta de crédito personal",
}

// Gasto states.
const (
	GastoPendiente = "pendiente"
	GastoAprobado  = "aprobado"
	GastoRechazado = "rechazado"
)

// GastoStatusLabels are the words users see for each state.
var GastoStatusLabels = map[string]string{
	GastoPendiente: "Pendiente de aprobación", GastoAprobado: "Aprobado", GastoRechazado: "Rechazado",
}

// ErrMonthClosed is a gasto from a closed month uploaded by someone without the gastos
// permission (decision 2: only they upload a forgotten gasto).
var ErrMonthClosed = errors.New("store: the gasto's month is closed")

// Gasto is one gasto de operación (#96), as read from its CFDI.
type Gasto struct {
	ID            int64
	UUID          string
	Folio         string
	IssuedOn      string
	EmisorRFC     string
	EmisorNombre  string
	Concepto      string
	Moneda        string
	Subtotal      money.Centavos
	IVA           money.Centavos
	Total         money.Centavos
	FormaPago     string
	MetodoPago    string
	UsoCFDI       string
	Categoria     string
	PagadoCon     string
	Comentario    string
	Status        string
	PDFName       string
	CreatedBy     int64
	CreatedByName string
	CreatedAt     string
}

// OwnMoney reports whether it was paid with the uploader's own money, so a reembolso is
// owed to them.
func (g Gasto) OwnMoney() bool {
	return g.PagadoCon == PagoEfectivo || g.PagadoCon == PagoDebitoPersonal || g.PagadoCon == PagoCreditoPersonal
}

// Month is the gasto's month, YYYY-MM: its CFDI's.
func (g Gasto) Month() string { return g.IssuedOn[:7] }

// NewGasto is what the upload form sends.
type NewGasto struct {
	XML        []byte
	PDF        *NewFile
	Categoria  string
	PagadoCon  string
	Comentario string
}

// MaxGastoComment caps a gasto's comment.
const MaxGastoComment = 500

// MexicoCityToday is today in Mexico City, the day Cladex's months close by.
func MexicoCityToday() string { return time.Now().In(mexicoCity).Format("2006-01-02") }

// MonthClosed reports whether month (YYYY-MM) is closed on day today: once its last day
// has passed (decision 2), so from the 1st of the next month.
func MonthClosed(month, today string) bool { return len(today) >= 7 && month < today[:7] }

// RecordGasto records a gasto uploaded by userID on day today (Mexico City). approver is
// whether they have the gastos permission: their gasto is aprobado at once, and only they
// may upload one from a closed month (ErrMonthClosed). A problem with the file or the
// form, or a folio fiscal already recorded anywhere in the app, is a *ManualError.
func (s *Store) RecordGasto(ctx context.Context, userID int64, approver bool, today string, g NewGasto) (int64, error) {
	if _, ok := GastoCategoriaLabels[g.Categoria]; !ok {
		return 0, manualErr("Elige la categoría del gasto.")
	}
	if _, ok := GastoPagoLabels[g.PagadoCon]; !ok {
		return 0, manualErr("Elige cómo pagaste.")
	}
	g.Comentario = strings.TrimSpace(g.Comentario)
	if len([]rune(g.Comentario)) > MaxGastoComment {
		return 0, manualErr("El comentario puede tener hasta %d caracteres.", MaxGastoComment)
	}
	if len(g.XML) == 0 || len(g.XML) > MaxCFDISize {
		return 0, manualErr("Sube el XML de la factura (hasta 1 MB): es obligatorio.")
	}
	x, err := cfdi.Parse(string(g.XML))
	if err != nil {
		return 0, manualErr("El archivo no es un CFDI timbrado: no trae folio fiscal.")
	}
	if x.TipoDeComprobante != "I" {
		return 0, manualErr("El XML no es una factura (tipo de comprobante I, ingreso); es de tipo %q.", x.TipoDeComprobante)
	}
	if x.Moneda != "MXN" && x.Moneda != "USD" {
		return 0, manualErr("La factura está en %q; solo se registran facturas en MXN o USD.", x.Moneda)
	}
	issued := issuedOn(string(g.XML))
	if issued == "" {
		return 0, manualErr("No se pudo leer la fecha de la factura del XML.")
	}
	if !approver && MonthClosed(issued[:7], today) {
		return 0, ErrMonthClosed
	}
	subtotal, err1 := xmlCentavos(x.SubTotal)
	total, err2 := xmlCentavos(x.Total)
	if err1 != nil || err2 != nil {
		return 0, manualErr("No se pudo leer el subtotal o el total del XML.")
	}
	var iva money.Centavos
	if x.Impuestos.TotalImpuestosTrasladados != "" {
		if iva, err = xmlCentavos(x.Impuestos.TotalImpuestosTrasladados); err != nil {
			return 0, manualErr("No se pudo leer el IVA del XML.")
		}
	}
	var conceptos []string
	for _, c := range x.Conceptos {
		if d := strings.TrimSpace(c.Descripcion); d != "" {
			conceptos = append(conceptos, d)
		}
	}
	status := GastoPendiente
	if approver {
		status = GastoAprobado
	}
	var pdfName, pdfData any
	if g.PDF != nil && strings.TrimSpace(g.PDF.Filename) != "" && len(g.PDF.Data) > 0 {
		pdfName, pdfData = strings.TrimSpace(g.PDF.Filename), g.PDF.Data
	}
	uuid := x.UUID()
	var id int64
	err = s.inTx(ctx, "record gasto", func(tx *sql.Tx) error {
		if err := uuidRecorded(ctx, tx, uuid); err != nil {
			return err
		}
		return tx.QueryRowContext(ctx, `
			INSERT INTO gastos (uuid, folio, issued_on, emisor_rfc, emisor_nombre, concepto, moneda, subtotal, iva, total,
				forma_pago, metodo_pago, uso_cfdi, categoria, pagado_con, comentario, status, xml, pdf_name, pdf, created_by)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?) RETURNING id`,
			uuid, nullIfEmpty(xmlFolio(x)), issued, strings.ToUpper(x.Emisor.Rfc), x.Emisor.Nombre, strings.Join(conceptos, "; "),
			x.Moneda, subtotal, iva, total, nullIfEmpty(x.FormaPago), x.MetodoPago, nullIfEmpty(x.Receptor.UsoCFDI),
			g.Categoria, g.PagadoCon, nullIfEmpty(g.Comentario), status, string(g.XML), pdfName, pdfData, userID).Scan(&id)
	})
	return id, err
}

// uuidRecorded is a *ManualError when the folio fiscal is already in the app: a gasto,
// one of Cladex's own facturas, or a supplier's.
func uuidRecorded(ctx context.Context, tx *sql.Tx, uuid string) error {
	var where string
	err := tx.QueryRowContext(ctx, `
		SELECT 'gasto' FROM gastos WHERE uuid = ?
		UNION ALL SELECT 'nuestra' FROM comprobantes WHERE uuid = ?
		UNION ALL SELECT 'proveedor' FROM supplier_invoices WHERE uuid = ? AND removed_at IS NULL
		LIMIT 1`, uuid, uuid, uuid).Scan(&where)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return nil
	case err != nil:
		return err
	case where == "gasto":
		return manualErr("Esa factura ya está registrada como gasto (folio fiscal %s).", uuid)
	case where == "nuestra":
		return manualErr("Esa es una factura que Cladex le hizo a un cliente, no un gasto (folio fiscal %s).", uuid)
	}
	return manualErr("Esa factura ya está registrada como factura de un proveedor en una orden de compra (folio fiscal %s).", uuid)
}

const gastoSelect = `
	SELECT g.id, g.uuid, COALESCE(g.folio, ''), g.issued_on, g.emisor_rfc, g.emisor_nombre, g.concepto, g.moneda,
		g.subtotal, g.iva, g.total, COALESCE(g.forma_pago, ''), g.metodo_pago, COALESCE(g.uso_cfdi, ''), g.categoria,
		g.pagado_con, COALESCE(g.comentario, ''), g.status, COALESCE(g.pdf_name, ''), g.created_by, u.name, g.created_at
	FROM gastos g JOIN users u ON u.id = g.created_by`

func scanGasto(row interface{ Scan(...any) error }) (*Gasto, error) {
	var g Gasto
	err := row.Scan(&g.ID, &g.UUID, &g.Folio, &g.IssuedOn, &g.EmisorRFC, &g.EmisorNombre, &g.Concepto, &g.Moneda,
		&g.Subtotal, &g.IVA, &g.Total, &g.FormaPago, &g.MetodoPago, &g.UsoCFDI, &g.Categoria,
		&g.PagadoCon, &g.Comentario, &g.Status, &g.PDFName, &g.CreatedBy, &g.CreatedByName, &g.CreatedAt)
	return &g, err
}

// GastoByID is the gasto, nil if there is none.
func (s *Store) GastoByID(ctx context.Context, id int64) (*Gasto, error) {
	g, err := scanGasto(s.db.QueryRowContext(ctx, gastoSelect+` WHERE g.id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("store: gasto %d: %w", id, err)
	}
	return g, nil
}

// ListGastos is the gastos of month (YYYY-MM), by day, then as uploaded.
func (s *Store) ListGastos(ctx context.Context, month string) ([]Gasto, error) {
	rows, err := s.db.QueryContext(ctx, gastoSelect+` WHERE substr(g.issued_on, 1, 7) = ? ORDER BY g.issued_on, g.id`, month)
	if err != nil {
		return nil, fmt.Errorf("store: gastos of %s: %w", month, err)
	}
	defer rows.Close()
	var out []Gasto
	for rows.Next() {
		g, err := scanGasto(rows)
		if err != nil {
			return nil, fmt.Errorf("store: gastos of %s: %w", month, err)
		}
		out = append(out, *g)
	}
	return out, rows.Err()
}

// GastoFile is the gasto's XML (tipo "xml") or PDF (tipo "pdf"): its name, content type
// and bytes; "" as the name when there is none.
func (s *Store) GastoFile(ctx context.Context, id int64, tipo string) (name, ctype string, data []byte, err error) {
	var uuid, xmlDoc string
	var pdfName sql.NullString
	var pdf []byte
	err = s.db.QueryRowContext(ctx, `SELECT uuid, xml, pdf_name, pdf FROM gastos WHERE id = ?`, id).Scan(&uuid, &xmlDoc, &pdfName, &pdf)
	if errors.Is(err, sql.ErrNoRows) {
		return "", "", nil, nil
	}
	if err != nil {
		return "", "", nil, fmt.Errorf("store: gasto %d file: %w", id, err)
	}
	switch tipo {
	case "xml":
		return uuid + ".xml", "application/xml", []byte(xmlDoc), nil
	case "pdf":
		if pdfName.Valid && len(pdf) > 0 {
			return pdfName.String, "application/pdf", pdf, nil
		}
	}
	return "", "", nil, nil
}
