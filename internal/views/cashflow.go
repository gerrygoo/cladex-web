package views

import (
	"net/url"
	"slices"
	"strconv"
	"time"

	"github.com/gerrygoo/cladex-web/internal/money"
	"github.com/gerrygoo/cladex-web/internal/store"
)

// CashFlowPeriod is a choice of the Periodo filter.
type CashFlowPeriod struct {
	Value, Label string
	Weeks        int
}

// CashFlowPeriods are the Periodo filter's choices: how many weeks ahead the list reaches,
// counting this one. "" is every vencimiento. Vencido lines are always in: they are due
// now.
var CashFlowPeriods = []CashFlowPeriod{
	{"", "Todo", 0},
	{"4", "Próximas 4 semanas", 4},
	{"8", "Próximas 8 semanas", 8},
	{"13", "Próximos 3 meses", 13},
}

// CashFlowPage is Flujo de efectivo (#95, admins): the lines the filters leave, and what
// the page needs to say about them.
type CashFlowPage struct {
	Lines []store.CashFlowLine
	// PendingInvoices counts the cuentas por pagar left out for lack of the supplier's
	// factura.
	PendingInvoices int
	Today           string
	// The filters, as the URL gives them; "" is all.
	Tipo, Estado, Moneda, Periodo string
}

// NewCashFlowPage keeps the lines of cf that pass the filters in q, ignoring values it
// doesn't know.
func NewCashFlowPage(cf *store.CashFlow, today string, q url.Values) CashFlowPage {
	p := CashFlowPage{PendingInvoices: cf.PendingInvoices, Today: today,
		Tipo: q.Get("tipo"), Estado: q.Get("estado"), Moneda: q.Get("moneda"), Periodo: q.Get("periodo")}
	if _, ok := store.CashFlowKinds[p.Tipo]; !ok {
		p.Tipo = ""
	}
	if _, ok := store.ReceivableLabels[p.Estado]; !ok {
		p.Estado = ""
	}
	if p.Moneda != "MXN" && p.Moneda != "USD" {
		p.Moneda = ""
	}
	until := ""
	if i := slices.IndexFunc(CashFlowPeriods, func(c CashFlowPeriod) bool { return c.Value == p.Periodo }); i > 0 {
		until = cashFlowPeriodEnd(today, CashFlowPeriods[i].Weeks)
	} else {
		p.Periodo = ""
	}
	for _, l := range cf.Lines {
		switch {
		case p.Tipo != "" && l.Kind != p.Tipo,
			p.Estado != "" && l.State != p.Estado,
			p.Moneda != "" && l.Currency != p.Moneda,
			until != "" && !l.Overdue() && l.DueOn > until:
			continue
		}
		p.Lines = append(p.Lines, l)
	}
	return p
}

// cashFlowPeriodEnd is the Sunday that closes the weeks-th week from today's (weeks
// start on Monday).
func cashFlowPeriodEnd(today string, weeks int) string {
	t, err := time.Parse("2006-01-02", today)
	if err != nil {
		return ""
	}
	monday := t.AddDate(0, 0, -((int(t.Weekday()) + 6) % 7))
	return monday.AddDate(0, 0, 7*weeks-1).Format("2006-01-02")
}

// HasFilters reports whether any filter is on.
func (p CashFlowPage) HasFilters() bool {
	return p.Tipo != "" || p.Estado != "" || p.Moneda != "" || p.Periodo != ""
}

// Overdue and Upcoming split the lines into the Vencido group and the rest; the lines
// are already Vencido first.
func (p CashFlowPage) Overdue() []store.CashFlowLine {
	i := slices.IndexFunc(p.Lines, func(l store.CashFlowLine) bool { return !l.Overdue() })
	if i < 0 {
		return p.Lines
	}
	return p.Lines[:i]
}

func (p CashFlowPage) Upcoming() []store.CashFlowLine { return p.Lines[len(p.Overdue()):] }

// CashFlowTotal is one moneda's saldos: what is still to come in, to go out, and the neto.
type CashFlowTotal struct {
	Moneda        string
	Cobrar, Pagar money.Centavos
}

func (t CashFlowTotal) Neto() money.Centavos { return t.Cobrar - t.Pagar }

// Totals are the saldos of the lines shown, per moneda (pesos first), never converted.
func (p CashFlowPage) Totals() []CashFlowTotal {
	var out []CashFlowTotal
	for _, m := range []string{"MXN", "USD"} {
		t := CashFlowTotal{Moneda: m}
		n := 0
		for _, l := range p.Lines {
			if l.Currency != m {
				continue
			}
			n++
			if l.Kind == store.CashFlowCobrar {
				t.Cobrar += l.Balance
			} else {
				t.Pagar += l.Balance
			}
		}
		if n > 0 {
			out = append(out, t)
		}
	}
	return out
}

// cashFlowLineHref is the page of the line's cuenta: our factura, the proyecto for a
// factura typed in, or the cuenta por pagar.
func cashFlowLineHref(l store.CashFlowLine) string {
	switch {
	case l.Payable != nil:
		return PayablePath(l.ProjectFolio, l.Payable.PurchaseOrderID, "")
	case l.Receivable != nil && l.Receivable.FacturaID != 0:
		return facturaPath(l.Receivable.FacturaID)
	}
	return projectPath(l.ProjectFolio)
}

// cashFlowDueText is the line's vencimiento, "Contado" without one.
func cashFlowDueText(l store.CashFlowLine) string {
	if l.DueOn == "" {
		return "Contado"
	}
	return dateText(l.DueOn)
}

// cashFlowRetencion is a retención, "—" when there is none.
func cashFlowRetencion(c money.Centavos) string {
	if c == 0 {
		return "—"
	}
	return c.String()
}

// pendingInvoicesText says how many O.C. are left out for lack of the supplier's factura.
func pendingInvoicesText(n int) string {
	if n == 1 {
		return "1 orden de compra confirmada todavía no tiene la factura del proveedor; no entra al flujo hasta que se suba."
	}
	return strconv.Itoa(n) + " órdenes de compra confirmadas todavía no tienen la factura del proveedor; no entran al flujo hasta que se suban."
}
