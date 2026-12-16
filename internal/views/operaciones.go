package views

import (
	"fmt"
	"sort"
	"time"

	"github.com/gerrygoo/cladex-web/internal/store"
)

// Operaciones (#100 A): for an admin, one row of Mis pendientes per proyecto en curso
// (Cerrado · Ganado included) listing everything still missing after the client's
// O.C.: with the supplier, with the client and with its costs. Nothing is stored: each
// line goes away by itself once what it asks for is done, except the lista negra one,
// which an admin may dismiss with a motivo.

// Kinds of operations line; OpsPago goes first in its row when it is urgent.
const (
	OpsGenerarOC      = "generar_oc"
	OpsFacturaProv    = "factura_proveedor"
	OpsPago           = "pago_proveedor"
	OpsComplementoPrv = "complemento_proveedor"
	OpsEntregaTarde   = "entrega_atrasada"
	OpsMarcarEntrega  = "marcar_entrega"
	OpsListaNegra     = "lista_negra"
	OpsTimbrar        = "timbrar"
	OpsComplementoCli = "complemento_cliente"
	OpsCobro          = "cobro"
	OpsDescuadre      = "descuadre"
)

// OpsLine is one thing a proyecto still needs, with the page or section that does it.
type OpsLine struct {
	Kind     string
	Text     string
	Link     string
	Priority string
	// Urgent puts a supplier payment overdue or due within OpsPagoUrgentDays first.
	Urgent bool
	// RFC and EFOS identify a lista negra line, which can be dismissed.
	RFC, EFOS string
}

// OpsRow is a proyecto's operations pendiente: its lines in order, and the priority of
// its most urgent one.
type OpsRow struct {
	Project store.Project
	Lines   []OpsLine
}

// Priority is the row's: its most urgent line's.
func (r OpsRow) Priority() string {
	best := ""
	for _, l := range r.Lines {
		if store.PriorityRank(l.Priority) > store.PriorityRank(best) {
			best = l.Priority
		}
	}
	return best
}

// OpsInput is what a proyecto's row is built from.
type OpsInput struct {
	Project store.Project
	// Orders are its supplier O.C.s and Payables their cuentas por pagar by O.C. id.
	Orders   []store.PurchaseOrder
	Payables map[int64]store.Payable
	// Deliveries are the deliveries in force by O.C. id; SupplierPayments the payments
	// of each cuenta by its id.
	Deliveries       map[int64]*store.Delivery
	SupplierPayments map[int64][]store.SupplierPayment
	// SupplierEFOS is where each supplier (by id) stands on the lista de EFOS, and
	// SupplierRFC its RFC; Dismissed the lista negra lines dismissed on the proyecto
	// (store.EFOSDismissalKey).
	SupplierEFOS map[int64]store.EFOSCheck
	SupplierRFC  map[int64]string
	Dismissed    map[string]bool
	// Payments are what the client paid; Receivable its cuenta por cobrar, nil while it
	// isn't invoiced or once it is paid.
	Payments   []store.Payment
	Receivable *store.Receivable
	Cal        store.Calendar
	Today      time.Time // a Mexico City calendar day
}

// OpsPagoUrgentDays is how close to its vencimiento a supplier payment goes first, and is
// Alta.
const OpsPagoUrgentDays = 5

// OpsCobroWarnDays is how close to its vencimiento the client's cobro is Alta.
const OpsCobroWarnDays = 7

// BuildOpsRow lists what in's proyecto still needs, in the order the row shows it: the
// supplier payments overdue or due within OpsPagoUrgentDays first, then the rest from
// the most urgent down (in the order they were found within a priority).
func BuildOpsRow(in OpsInput) OpsRow {
	p := in.Project
	today := civilDay(in.Today)
	folio := p.Folio
	var lines []OpsLine
	add := func(l OpsLine) { lines = append(lines, l) }

	// Supplier.
	confirmed := 0
	for _, o := range in.Orders {
		if o.Status == store.POConfirmada {
			confirmed++
		}
	}
	if confirmed == 0 {
		add(OpsLine{Kind: OpsGenerarOC, Text: "Generar y confirmar la orden de compra al proveedor",
			Link: projectPath(folio) + "#oc-proveedor", Priority: store.PriorityMedia})
	}
	efosSeen := map[string]bool{}
	efosLine := func(rfc, name string, e store.EFOSCheck, link string) {
		key := store.EFOSDismissalKey(rfc, e.Status)
		if !e.Risky() || rfc == "" || efosSeen[key] || in.Dismissed[key] {
			return
		}
		efosSeen[key] = true
		add(OpsLine{Kind: OpsListaNegra, Text: fmt.Sprintf("Proveedor en la lista negra del SAT: %s (%s), %s", orDash(name), rfc, efosStatusWord(e.Status)),
			Link: link, Priority: store.PriorityMuyAlta, RFC: rfc, EFOS: e.Status})
	}
	for _, o := range in.Orders {
		if o.Status != store.POConfirmada {
			continue
		}
		poLink := POPath(folio, o.ID, "")
		supplier := orDash(o.SupplierName)
		if o.SupplierID != nil {
			efosLine(in.SupplierRFC[*o.SupplierID], o.SupplierName, in.SupplierEFOS[*o.SupplierID], supplierPath(*o.SupplierID)+"#lista-negra")
		}
		// Delivery.
		if in.Deliveries[o.ID] == nil {
			if _, to, ok := o.ExpectedDelivery(in.Cal); ok && today.After(to) {
				late := in.Cal.WorkdaysBetween(to, today)
				pr := store.PriorityAlta
				if late >= 5 {
					pr = store.PriorityMuyAlta
				}
				if late > 0 {
					add(OpsLine{Kind: OpsEntregaTarde, Priority: pr, Link: projectPath(folio) + "#entrega",
						Text: fmt.Sprintf("Entrega atrasada · %s · tiempo de entrega %s · %s · %s de atraso",
							o.Number, o.LeadTimeText(), maxDeliveryText(o, in.Cal), workdaysText(late))})
				}
			} else {
				add(OpsLine{Kind: OpsMarcarEntrega, Priority: store.PriorityMedia, Link: projectPath(folio) + "#entrega",
					Text: "Marcar la entrega de " + o.Number + " · " + supplier})
			}
		}
		pa, ok := in.Payables[o.ID]
		if !ok {
			continue
		}
		if pa.Invoice == nil {
			add(OpsLine{Kind: OpsFacturaProv, Priority: store.PriorityMedia, Link: poLink + "#cuenta-por-pagar",
				Text: "Falta la factura de " + supplier + " · " + o.Number})
			continue
		}
		if pa.Invoice.EFOS.Risky() {
			efosLine(pa.Invoice.EmisorRFC, pa.Invoice.EmisorNombre, pa.Invoice.EFOS, poLink+"#cuenta-por-pagar")
		}
		if bal := pa.Balance(); bal > 0 {
			l := OpsLine{Kind: OpsPago, Link: poLink + "#cuenta-por-pagar", Priority: store.PriorityBaja}
			due := pa.DueOn()
			when := ""
			if d, err := time.Parse("2006-01-02", due); err == nil {
				days := int(d.Sub(today).Hours() / 24)
				switch {
				case days < 0:
					l.Priority, l.Urgent = store.PriorityMuyAlta, true
					when = "vencido hace " + calendarDaysLateText(-days)
				case days <= OpsPagoUrgentDays:
					l.Priority, l.Urgent = store.PriorityAlta, true
					when = "vence el " + d.Format("02/01/2006")
				default:
					when = "vence el " + d.Format("02/01/2006")
				}
			}
			l.Text = fmt.Sprintf("Pagar a %s %s %s · %s", supplier, bal.String(), pa.Currency(), o.Number)
			if when != "" {
				l.Text += " · " + when
			}
			add(l)
		}
		if pa.Invoice.MetodoPago == "PPD" {
			for _, sp := range in.SupplierPayments[pa.ID] {
				if sp.ComplementUUID != "" {
					continue
				}
				paid, err := time.Parse("2006-01-02", sp.PaidOn)
				if err != nil {
					continue
				}
				limit := civilDay(time.Date(paid.Year(), paid.Month()+1, 5, 0, 0, 0, 0, time.UTC))
				pr := store.PriorityBaja
				if last := in.Cal.LastWorkdays(paid.Year(), paid.Month(), 3); len(last) > 0 && !today.Before(last[0]) {
					pr = store.PriorityAlta
				}
				if !today.Before(limit) {
					pr = store.PriorityMuyAlta
				}
				add(OpsLine{Kind: OpsComplementoPrv, Priority: pr, Link: poLink + "#cuenta-por-pagar",
					Text: fmt.Sprintf("Complemento de %s · pago de %s del %s · límite %s",
						supplier, sp.Amount.String(), paid.Format("02/01/2006"), limit.Format("02/01/2006"))})
			}
		}
	}

	// Client.
	if p.Status == store.StageEnCurso && p.States.Facturacion == store.FacturacionPendiente {
		add(OpsLine{Kind: OpsTimbrar, Priority: store.PriorityMedia, Link: projectPath(folio) + "#facturacion", Text: "Timbrar la factura"})
	}
	if p.States.Facturacion == store.FacturacionPendienteComplemento {
		for _, pm := range in.Payments {
			if pm.Covered() || pm.PagoDraft() {
				continue
			}
			add(OpsLine{Kind: OpsComplementoCli, Priority: store.PriorityMedia, Link: projectPath(folio) + "#cobro",
				Text: "Emitir el complemento de pago al cliente · pago de " + pm.Amount.String() + " del " + dateText(pm.PaidOn)})
		}
	}
	if rc := in.Receivable; rc != nil && rc.Balance() > 0 {
		l := OpsLine{Kind: OpsCobro, Priority: store.PriorityMedia, Link: projectPath(folio) + "#cobro",
			Text: fmt.Sprintf("Cobrar %s %s", rc.Balance().String(), rc.Currency)}
		if d, err := time.Parse("2006-01-02", rc.States.DueOn); err == nil {
			days := int(d.Sub(today).Hours() / 24)
			switch {
			case days < 0:
				l.Priority = store.PriorityMuyAlta
				l.Text += " · venció el " + d.Format("02/01/2006") + " · " + calendarDaysLateText(-days) + " de atraso"
			case days <= OpsCobroWarnDays:
				l.Priority = store.PriorityAlta
				l.Text += " · vence el " + d.Format("02/01/2006")
			default:
				l.Text += " · vence el " + d.Format("02/01/2006")
			}
		} else {
			l.Text += " · de contado"
		}
		add(l)
	}

	// Costs: the Cuadre de costos' own rule (#94).
	if c, ok := projectCostCheck(p, ProjectPOs{Orders: in.Orders, Payables: in.Payables}); ok && c.Flag {
		add(OpsLine{Kind: OpsDescuadre, Priority: store.PriorityAlta, Link: projectPath(folio) + "#cuadre-de-costos",
			Text: "Descuadre de costos · " + signedAmount(c.Diff) + " contra la cotización · revisar margen"})
	}

	sort.SliceStable(lines, func(i, j int) bool {
		if lines[i].Urgent != lines[j].Urgent {
			return lines[i].Urgent
		}
		return store.PriorityRank(lines[i].Priority) > store.PriorityRank(lines[j].Priority)
	})
	return OpsRow{Project: p, Lines: lines}
}

// civilDay is t's calendar day at midnight UTC, as store.Calendar counts.
func civilDay(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}

// maxDeliveryText is "máximo 18/01/2027", the last day of the window.
func maxDeliveryText(o store.PurchaseOrder, cal store.Calendar) string {
	_, to, _ := o.ExpectedDelivery(cal)
	return "máximo " + to.Format("02/01/2006")
}

// workdaysText is n días hábiles in words.
func workdaysText(n int) string {
	if n == 1 {
		return "1 día hábil"
	}
	return fmt.Sprintf("%d días hábiles", n)
}

func efosStatusWord(status string) string {
	if status == store.EFOSDefinitivo {
		return "definitivo"
	}
	return "presunto"
}
