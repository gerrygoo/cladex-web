package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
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
	// SinRefacturar marks one uploaded with "No me permitieron refacturar" (c).
	SinRefacturar bool
	// Refacturacion is the reason of its open "Pedir refacturación" (d), "" if none.
	Refacturacion string
	SAT           SATCheck
	EFOS          EFOSCheck
	// Who approved or rejected it last, and why rejected.
	ReviewedByName string
	ReviewedAt     string
	RechazoMotivo  string
	// ReembolsadoOn is the day its uploader was paid back, "" while not; its comprobante's
	// name, "" without one.
	ReembolsadoOn     string
	ReembolsoFileName string
	// DeletedAt and DeleteMotivo say it was deleted; ReplacedBy, by which gasto.
	DeletedAt    string
	DeleteMotivo string
	ReplacedBy   int64
}

// ReembolsoPendiente reports an approved gasto paid with its uploader's own money and not
// yet paid back to them.
func (g Gasto) ReembolsoPendiente() bool {
	return g.OwnMoney() && g.Status == GastoAprobado && g.ReembolsadoOn == "" && g.DeletedAt == "" && g.ReplacedBy == 0
}

// Gone reports a deleted or replaced gasto.
func (g Gasto) Gone() bool { return g.DeletedAt != "" || g.ReplacedBy != 0 }

// EfectivoLimit is the cash amount from which a gasto is possibly not deductible
// (#96 §3 d): $2,000.00.
const EfectivoLimit money.Centavos = 200_000

// PossiblyNotDeductible reports a gasto paid in cash, by the answer or by the factura, of
// EfectivoLimit or more: payments over $2,000 must be by transfer, check or card.
func (g Gasto) PossiblyNotDeductible() bool {
	return (g.PagadoCon == PagoEfectivo || g.FormaPago == "01") && g.Total >= EfectivoLimit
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
	// SAT and EFOS are what the SAT said of the factura and its emisor on upload (#94's
	// checks); a cancelled factura is refused.
	SAT  SATCheck
	EFOS EFOSCheck
	// UsoConfirmed is "No me permitieron refacturar" on a uso de CFDI other than G03,
	// for intento IntentoID (IntentoPorConfirmarOf).
	UsoConfirmed bool
	IntentoID    int64
}

// MaxGastoComment caps a gasto's comment.
const MaxGastoComment = 500

// MexicoCityToday is today in Mexico City, the day Cladex's months close by.
func MexicoCityToday() string { return time.Now().In(mexicoCity).Format("2006-01-02") }

// MonthClosed reports whether month (YYYY-MM) is closed on day today: once its last day
// has passed (decision 2), so from the 1st of the next month.
func MonthClosed(month, today string) bool { return len(today) >= 7 && month < today[:7] }

// RecordGasto records a gasto uploaded by userID on day today (Mexico City), validating
// its factura (#96 §3). approver is whether they have the gastos permission: their gasto
// is aprobado at once, and only they may upload one from a closed month (ErrMonthClosed).
//
// A problem with the form or the file, a folio fiscal already in the app, or a factura
// the SAT has as cancelled (g.SAT) is a *ManualError, and nothing is kept. Cladex's data
// wrong on the factura or a P.P.D. factura (a, b) is a *GastoRefused: nothing is saved as
// a gasto, but the attempt is kept with a "Pedir refacturación" pendiente for userID. A
// uso de CFDI other than G03 (c) without g.UsoConfirmed is a *GastoNeedsConfirm: the
// upload waits as an intento. A forma de pago that doesn't match the answer (d) saves the
// gasto and opens a refacturación for it. Any gasto saved completes the refacturaciones
// it answers (see resolveIntentos).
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
	if g.SAT.Estado == SATCancelado {
		return 0, manualErr("La factura está cancelada ante el SAT (folio fiscal %s): pide al emisor la vigente.", x.UUID())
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
	emisor, err := s.EmisorSettings(ctx)
	if err != nil {
		return 0, err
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
	in := intento{uuid: uuid, emisorRFC: strings.ToUpper(x.Emisor.Rfc), emisorNombre: x.Emisor.Nombre, issuedOn: issued,
		moneda: x.Moneda, total: total, g: g, userID: userID}
	var id int64
	var outcome error
	err = s.inTx(ctx, "record gasto", func(tx *sql.Tx) error {
		if g.IntentoID != 0 {
			var state string
			var by int64
			err := tx.QueryRowContext(ctx, `SELECT state, created_by FROM gasto_intentos WHERE id = ?`, g.IntentoID).Scan(&state, &by)
			if errors.Is(err, sql.ErrNoRows) || err == nil && (state != IntentoPorConfirmar || by != userID) {
				return ErrBadTransition
			}
			if err != nil {
				return err
			}
		}
		if err := uuidRecorded(ctx, tx, uuid); err != nil {
			return err
		}
		name := gastoName(x.Emisor.Nombre, total, x.Moneda, issued)
		if motivos := gastoRefusals(x, emisor); len(motivos) > 0 {
			iid, err := in.insert(ctx, tx, IntentoPedirRefacturacion, strings.Join(motivos, " "), 0)
			if err != nil {
				return err
			}
			outcome = &GastoRefused{Motivos: motivos, IntentoID: iid}
			return gastoEvent(ctx, tx, 0, iid, EventoBloqueado, "Intentó subir la factura de "+name+"; no se pudo: "+strings.Join(motivos, " "),
				issued[:7], today, userID)
		}
		if x.Receptor.UsoCFDI != "G03" && !g.UsoConfirmed {
			motivo := usoMotivo(x.Receptor.UsoCFDI)
			iid, err := in.insert(ctx, tx, IntentoPorConfirmar, motivo, 0)
			if err != nil {
				return err
			}
			outcome = &GastoNeedsConfirm{Motivo: motivo, IntentoID: iid}
			return gastoEvent(ctx, tx, 0, iid, EventoPorConfirmar, "Subió la factura de "+name+"; se le preguntó si seguir: "+motivo,
				issued[:7], today, userID)
		}
		err := tx.QueryRowContext(ctx, `
			INSERT INTO gastos (uuid, folio, issued_on, emisor_rfc, emisor_nombre, concepto, moneda, subtotal, iva, total,
				forma_pago, metodo_pago, uso_cfdi, categoria, pagado_con, comentario, status, xml, pdf_name, pdf, created_by,
				sin_refacturar, sat_estado, sat_nota, sat_revisado_at, efos, efos_nota)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?,
				CASE WHEN ? THEN strftime('%Y-%m-%dT%H:%M:%fZ', 'now') END, ?, ?) RETURNING id`,
			uuid, nullIfEmpty(xmlFolio(x)), issued, in.emisorRFC, x.Emisor.Nombre, strings.Join(conceptos, "; "),
			x.Moneda, subtotal, iva, total, nullIfEmpty(x.FormaPago), x.MetodoPago, nullIfEmpty(x.Receptor.UsoCFDI),
			g.Categoria, g.PagadoCon, nullIfEmpty(g.Comentario), status, string(g.XML), pdfName, pdfData, userID,
			g.UsoConfirmed, nullIfEmpty(g.SAT.Estado), nullIfEmpty(g.SAT.Nota), g.SAT.Estado != "" || g.SAT.Nota != "",
			efosColumn(g.EFOS), nullIfEmpty(g.EFOS.Nota)).Scan(&id)
		if err != nil {
			return err
		}
		detail := fmt.Sprintf("Subió el gasto de %s (%s, %s).", name, GastoCategoriaLabels[g.Categoria], strings.ToLower(GastoPagoLabels[g.PagadoCon]))
		if approver {
			detail += " Aprobado al subirlo."
		}
		if err := gastoEvent(ctx, tx, id, 0, EventoSubido, detail, issued[:7], today, userID); err != nil {
			return err
		}
		if g.IntentoID != 0 {
			if _, err := tx.ExecContext(ctx, `UPDATE gasto_intentos SET state = ?, gasto_id = ? WHERE id = ?`,
				IntentoSubido, id, g.IntentoID); err != nil {
				return err
			}
			if err := gastoEvent(ctx, tx, id, g.IntentoID, EventoSinRefacturar, "La subió con «No me permitieron refacturar»: "+usoMotivo(x.Receptor.UsoCFDI),
				issued[:7], today, userID); err != nil {
				return err
			}
		}
		if err := resolveIntentos(ctx, tx, x, in, id, today); err != nil {
			return err
		}
		if motivo := formaMotivo(x.FormaPago, g.PagadoCon); motivo != "" {
			iid, err := in.insert(ctx, tx, IntentoPedirRefacturacion, motivo, id)
			if err != nil {
				return err
			}
			return gastoEvent(ctx, tx, id, iid, EventoFormaDistinta, motivo, issued[:7], today, userID)
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	return id, outcome
}

// Intento states (migration 0069).
const (
	IntentoPorConfirmar       = "por_confirmar"
	IntentoPedirRefacturacion = "pedir_refacturacion"
	IntentoSubido             = "subido"
	IntentoResuelto           = "resuelto"
)

// GastoRefused is a factura that can't be a gasto as it is (Cladex's data wrong, or
// P.P.D.): Motivos say why, one sentence each; IntentoID is the attempt kept, with its
// "Pedir refacturación" pendiente.
type GastoRefused struct {
	Motivos   []string
	IntentoID int64
}

func (e *GastoRefused) Error() string { return "store: gasto refused: " + strings.Join(e.Motivos, " ") }

// GastoNeedsConfirm is a factura whose uso de CFDI isn't G03: the upload waits as intento
// IntentoID until its uploader cancels it or uploads it anyway (ConfirmIntento).
type GastoNeedsConfirm struct {
	Motivo    string
	IntentoID int64
}

func (e *GastoNeedsConfirm) Error() string { return "store: gasto needs confirmation: " + e.Motivo }

// gastoRefusals are the reasons a factura can't be a gasto (#96 §3 a and b): Cladex's
// RFC, razón social, código postal or régimen fiscal not the emisor's in Configuración
// del sistema (each checked only once it is set), or P.P.D.
func gastoRefusals(x *cfdi.Comprobante, e Emisor) []string {
	var out []string
	check := func(what, got, want string) {
		if want != "" && satField(got) != satField(want) {
			out = append(out, fmt.Sprintf("%s de CLADEX viene mal: dice %q; debe ser %q.", what, got, want))
		}
	}
	check("El RFC", x.Receptor.Rfc, e.RFC)
	check("La razón social", x.Receptor.Nombre, e.Name)
	check("El código postal", x.Receptor.DomicilioFiscalReceptor, e.PostalCode)
	check("El régimen fiscal", x.Receptor.RegimenFiscalReceptor, e.TaxRegime)
	if x.MetodoPago == "PPD" {
		out = append(out, "Viene en PPD; debe ser PUE.")
	}
	return out
}

// satField is a receptor field as compared with Cladex's: ignoring case and extra spaces.
func satField(s string) string { return strings.Join(strings.Fields(strings.ToUpper(s)), " ") }

func usoMotivo(uso string) string {
	if uso == "" {
		return "La factura no trae uso de CFDI; debe ser G03."
	}
	return "El uso de CFDI es " + uso + "; debe ser G03."
}

// gastoFormas is the forma de pago (c_FormaPago) each answer to "¿Cómo pagaste?" must
// match on the factura, by type: efectivo 01, transferencia 03, débito 28, crédito 04.
var gastoFormas = map[string]string{
	PagoEfectivo: "01", PagoTransferencia: "03", PagoDebitoCladex: "28", PagoDebitoPersonal: "28", PagoCreditoPersonal: "04",
}

// formaMotivo is why a refacturación is due when the factura's forma de pago doesn't match
// how the uploader paid (d), "" when it matches.
func formaMotivo(forma, pagadoCon string) string {
	if forma == gastoFormas[pagadoCon] {
		return ""
	}
	dice := "no trae forma de pago"
	if forma != "" {
		dice = "dice " + forma
		for _, c := range PaymentForms {
			if c.Code == forma {
				dice = "dice " + strings.ToLower(c.Description)
			}
		}
	}
	return "La factura " + dice + "; pagaste con " + strings.ToLower(GastoPagoLabels[pagadoCon]) + "."
}

// intento is an upload kept as a gasto_intentos row.
type intento struct {
	uuid, emisorRFC, emisorNombre, issuedOn, moneda string
	total                                           money.Centavos
	g                                               NewGasto
	userID                                          int64
}

// insert keeps the upload as an intento in state with motivo, for gasto gastoID (0 for
// none); in state pedir_refacturacion it also gives the uploader the "Pedir
// refacturación" pendiente, priority muy alta.
func (in intento) insert(ctx context.Context, tx *sql.Tx, state, motivo string, gastoID int64) (int64, error) {
	var pdfName, pdfData any
	if in.g.PDF != nil && strings.TrimSpace(in.g.PDF.Filename) != "" && len(in.g.PDF.Data) > 0 {
		pdfName, pdfData = strings.TrimSpace(in.g.PDF.Filename), in.g.PDF.Data
	}
	var gasto any
	if gastoID != 0 {
		gasto = gastoID
	}
	var id int64
	if err := tx.QueryRowContext(ctx, `
		INSERT INTO gasto_intentos (state, motivo, uuid, emisor_rfc, emisor_nombre, issued_on, moneda, total, categoria,
			pagado_con, comentario, xml, pdf_name, pdf, gasto_id, created_by)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?) RETURNING id`,
		state, motivo, in.uuid, in.emisorRFC, in.emisorNombre, in.issuedOn, in.moneda, in.total, in.g.Categoria,
		in.g.PagadoCon, nullIfEmpty(in.g.Comentario), string(in.g.XML), pdfName, pdfData, gasto, in.userID).Scan(&id); err != nil {
		return 0, err
	}
	if state == IntentoPedirRefacturacion {
		return id, refacturacionPendiente(ctx, tx, id)
	}
	return id, nil
}

// refacturacionPendiente gives intento id's uploader its "Pedir refacturación" pendiente.
func refacturacionPendiente(ctx context.Context, tx *sql.Tx, id int64) error {
	var userID int64
	var motivo, emisor, issued, moneda string
	var total money.Centavos
	if err := tx.QueryRowContext(ctx, `SELECT created_by, motivo, emisor_nombre, issued_on, moneda, total FROM gasto_intentos WHERE id = ?`, id).
		Scan(&userID, &motivo, &emisor, &issued, &moneda, &total); err != nil {
		return err
	}
	body := fmt.Sprintf("Pedir refacturación: %s Factura de %s del %s por %s %s.", motivo, emisor, dayText(issued), total.String(), moneda)
	_, err := tx.ExecContext(ctx, `INSERT INTO pendientes (user_id, body, priority, gasto_intento_id) VALUES (?, ?, ?, ?)`,
		userID, body, PriorityMuyAlta, id)
	return err
}

// resolveIntentos completes the refacturaciones gasto id answers (agreed 2026-12-15): its
// uploader's open ones whose factura it replaces (its CfdiRelacionados name it) or that
// came from the same emisor for the same total. Each one's pendiente is completed, and a
// gasto saved with it (d) is replaced by this one.
func resolveIntentos(ctx context.Context, tx *sql.Tx, x *cfdi.Comprobante, in intento, id int64, today string) error {
	related := map[string]bool{}
	if x.Relacionados != nil {
		for _, c := range x.Relacionados.CFDIs {
			related[strings.ToUpper(c.UUID)] = true
		}
	}
	rows, err := tx.QueryContext(ctx, `
		SELECT id, uuid, emisor_rfc, total, COALESCE(gasto_id, 0) FROM gasto_intentos
		WHERE created_by = ? AND state = ?`, in.userID, IntentoPedirRefacturacion)
	if err != nil {
		return err
	}
	type open struct{ id, gasto int64 }
	var matched []open
	for rows.Next() {
		var iid, gasto int64
		var uuid, rfc string
		var total money.Centavos
		if err := rows.Scan(&iid, &uuid, &rfc, &total, &gasto); err != nil {
			rows.Close()
			return err
		}
		if related[strings.ToUpper(uuid)] || rfc == in.emisorRFC && total == in.total {
			matched = append(matched, open{iid, gasto})
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, m := range matched {
		if _, err := tx.ExecContext(ctx, `
			UPDATE gasto_intentos SET state = ?, resolved_gasto_id = ?, resolved_at = strftime('%Y-%m-%dT%H:%M:%fZ', 'now')
			WHERE id = ?`, IntentoResuelto, id, m.id); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `
			UPDATE pendientes SET completed_at = strftime('%Y-%m-%dT%H:%M:%fZ', 'now')
			WHERE gasto_intento_id = ? AND completed_at IS NULL`, m.id); err != nil {
			return err
		}
		if m.gasto != 0 && m.gasto != id {
			if _, err := tx.ExecContext(ctx, `
				UPDATE gastos SET replaced_by = ?, replaced_at = strftime('%Y-%m-%dT%H:%M:%fZ', 'now')
				WHERE id = ? AND replaced_by IS NULL`, id, m.gasto); err != nil {
				return err
			}
			if err := gastoEvent(ctx, tx, m.gasto, m.id, EventoReemplazado, "La factura corregida reemplazó a la anterior; la refacturación quedó completa.",
				in.issuedOn[:7], today, in.userID); err != nil {
				return err
			}
		}
	}
	return nil
}

// IntentoPorConfirmarOf is userID's intento id waiting for confirmation, as a NewGasto to
// upload anyway; nil if it isn't theirs or isn't waiting.
func (s *Store) IntentoPorConfirmarOf(ctx context.Context, userID, id int64) (*NewGasto, error) {
	var g NewGasto
	var xmlDoc string
	var comentario, pdfName sql.NullString
	var pdf []byte
	err := s.db.QueryRowContext(ctx, `
		SELECT xml, pdf_name, pdf, categoria, pagado_con, comentario FROM gasto_intentos
		WHERE id = ? AND created_by = ? AND state = ?`, id, userID, IntentoPorConfirmar).
		Scan(&xmlDoc, &pdfName, &pdf, &g.Categoria, &g.PagadoCon, &comentario)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("store: intento %d: %w", id, err)
	}
	g.XML, g.Comentario, g.IntentoID, g.UsoConfirmed = []byte(xmlDoc), comentario.String, id, true
	if pdfName.Valid {
		g.PDF = &NewFile{Filename: pdfName.String, Data: pdf}
	}
	return &g, nil
}

// CancelIntento is "Cancelar y pedir refacturación" on userID's intento id waiting for
// confirmation: it becomes a refacturación with its pendiente. ErrBadTransition if it
// isn't theirs or isn't waiting.
func (s *Store) CancelIntento(ctx context.Context, userID, id int64) error {
	return s.inTx(ctx, "cancel intento", func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `UPDATE gasto_intentos SET state = ? WHERE id = ? AND created_by = ? AND state = ?`,
			IntentoPedirRefacturacion, id, userID, IntentoPorConfirmar)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return ErrBadTransition
		}
		if err := refacturacionPendiente(ctx, tx, id); err != nil {
			return err
		}
		var motivo, issued string
		if err := tx.QueryRowContext(ctx, `SELECT motivo, issued_on FROM gasto_intentos WHERE id = ?`, id).Scan(&motivo, &issued); err != nil {
			return err
		}
		return gastoEvent(ctx, tx, 0, id, EventoRefacturacion, "Canceló la subida para pedir la refacturación: "+motivo,
			issued[:7], MexicoCityToday(), userID)
	})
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
		g.pagado_con, COALESCE(g.comentario, ''), g.status, COALESCE(g.pdf_name, ''), g.created_by, u.name, g.created_at,
		g.sin_refacturar, COALESCE((SELECT i.motivo FROM gasto_intentos i WHERE i.gasto_id = g.id AND i.state = 'pedir_refacturacion'
			ORDER BY i.id DESC LIMIT 1), ''),
		COALESCE(g.sat_estado, ''), COALESCE(g.sat_nota, ''), COALESCE(g.sat_revisado_at, ''), g.efos, COALESCE(g.efos_nota, ''),
		COALESCE(ru.name, ''), COALESCE(g.reviewed_at, ''), COALESCE(g.rechazo_motivo, ''), COALESCE(g.reembolsado_on, ''),
		COALESCE(g.reembolso_file_name, ''), COALESCE(g.deleted_at, ''), COALESCE(g.delete_motivo, ''), COALESCE(g.replaced_by, 0)
	FROM gastos g JOIN users u ON u.id = g.created_by LEFT JOIN users ru ON ru.id = g.reviewed_by`

func scanGasto(row interface{ Scan(...any) error }) (*Gasto, error) {
	var g Gasto
	var efos sql.NullString
	var efosNota string
	err := row.Scan(&g.ID, &g.UUID, &g.Folio, &g.IssuedOn, &g.EmisorRFC, &g.EmisorNombre, &g.Concepto, &g.Moneda,
		&g.Subtotal, &g.IVA, &g.Total, &g.FormaPago, &g.MetodoPago, &g.UsoCFDI, &g.Categoria,
		&g.PagadoCon, &g.Comentario, &g.Status, &g.PDFName, &g.CreatedBy, &g.CreatedByName, &g.CreatedAt,
		&g.SinRefacturar, &g.Refacturacion, &g.SAT.Estado, &g.SAT.Nota, &g.SAT.At, &efos, &efosNota,
		&g.ReviewedByName, &g.ReviewedAt, &g.RechazoMotivo, &g.ReembolsadoOn, &g.ReembolsoFileName, &g.DeletedAt, &g.DeleteMotivo, &g.ReplacedBy)
	g.EFOS = scanEFOS(efos, efosNota, g.SAT.At)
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

// ListGastos is the gastos of month (YYYY-MM), by day, then as uploaded; one deleted or
// replaced by its refacturación is left out.
func (s *Store) ListGastos(ctx context.Context, month string) ([]Gasto, error) {
	return s.gastos(ctx, `substr(g.issued_on, 1, 7) = ? AND g.deleted_at IS NULL AND g.replaced_by IS NULL ORDER BY g.issued_on, g.id`, month)
}

// GastoFile is the gasto's XML (tipo "xml"), PDF ("pdf") or reembolso's comprobante
// ("reembolso"): its name, content type and bytes; "" as the name when there is none.
func (s *Store) GastoFile(ctx context.Context, id int64, tipo string) (name, ctype string, data []byte, err error) {
	var uuid, xmlDoc string
	var pdfName, reembolsoName sql.NullString
	var pdf, reembolso []byte
	err = s.db.QueryRowContext(ctx, `SELECT uuid, xml, pdf_name, pdf, reembolso_file_name, reembolso_file FROM gastos WHERE id = ?`, id).
		Scan(&uuid, &xmlDoc, &pdfName, &pdf, &reembolsoName, &reembolso)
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
	case "reembolso":
		if reembolsoName.Valid && len(reembolso) > 0 {
			return reembolsoName.String, http.DetectContentType(reembolso), reembolso, nil
		}
	}
	return "", "", nil, nil
}
