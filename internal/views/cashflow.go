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
	// Summaries are the lines shown by week and by month, per moneda. They project the
	// saldo en bancos only when Projects: with a Tipo or Estado filter the neto is not
	// everything that comes in and goes out.
	Summaries []store.CashFlowSummary
	Projects  bool
	// Balances is every saldo en bancos typed, latest first; Saved is "1" right after
	// typing one.
	Balances []store.BankBalance
	Saved    bool
}

// NewCashFlowPage keeps the lines of cf that pass the filters in q, ignoring values it
// doesn't know, and sums them; balances is the saldo en bancos history, latest first.
func NewCashFlowPage(cf *store.CashFlow, today string, q url.Values, balances []store.BankBalance) CashFlowPage {
	p := CashFlowPage{PendingInvoices: cf.PendingInvoices, Today: today, Balances: balances, Saved: q.Get("saldo") == "1",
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
	p.Projects = p.Tipo == "" && p.Estado == ""
	current := map[string]store.BankBalance{}
	if p.Projects {
		current = store.CurrentBankBalances(balances)
		if p.Moneda != "" {
			current = map[string]store.BankBalance{p.Moneda: current[p.Moneda]}
			if current[p.Moneda].AsOf == "" {
				delete(current, p.Moneda)
			}
		}
	}
	p.Summaries = store.SummarizeCashFlow(p.Lines, today, current)
	return p
}

// CurrentBalances is each moneda's latest saldo en bancos, pesos first.
func (p CashFlowPage) CurrentBalances() []store.BankBalance {
	cur := store.CurrentBankBalances(p.Balances)
	var out []store.BankBalance
	for _, m := range []string{"MXN", "USD"} {
		if b, ok := cur[m]; ok {
			out = append(out, b)
		}
	}
	return out
}

// monthNames are the months as a summary row names them.
var monthNames = [...]string{"Enero", "Febrero", "Marzo", "Abril", "Mayo", "Junio", "Julio", "Agosto",
	"Septiembre", "Octubre", "Noviembre", "Diciembre"}

// cashFlowWeekText names a week row: "Vencido", or "14/12/2026 al 20/12/2026".
func cashFlowWeekText(b store.CashFlowBucket) string {
	if b.Vencido {
		return "Vencido"
	}
	return dateText(b.Start) + " al " + dateText(b.End)
}

// cashFlowMonthText names a month row: "Vencido", or "Diciembre 2026".
func cashFlowMonthText(b store.CashFlowBucket) string {
	if b.Vencido {
		return "Vencido"
	}
	t, err := time.Parse("2006-01-02", b.Start)
	if err != nil {
		return b.Start
	}
	return monthNames[t.Month()-1] + " " + strconv.Itoa(t.Year())
}

// bankBalanceText is a saldo en bancos with its day: "$1,000.00 MXN, actualizado el
// 01/12/2026".
func bankBalanceText(b store.BankBalance) string {
	return payableAmount(b.Amount, b.Moneda) + ", actualizado el " + dateText(b.AsOf)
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

// ExcelHref is the Exportar a Excel link: the same filters.
func (p CashFlowPage) ExcelHref() string {
	q := url.Values{}
	for k, v := range map[string]string{"tipo": p.Tipo, "estado": p.Estado, "moneda": p.Moneda, "periodo": p.Periodo} {
		if v != "" {
			q.Set(k, v)
		}
	}
	if len(q) == 0 {
		return "/flujo-de-efectivo/excel"
	}
	return "/flujo-de-efectivo/excel?" + q.Encode()
}

// HasFilters reports whether any filter is on.
func (p CashFlowPage) HasFilters() bool {
	return p.Tipo != "" || p.Estado != "" || p.Moneda != "" || p.Periodo != ""
}

// CashFlowBlock is one side of the page: the cuentas por cobrar or por pagar the filters
// leave, Vencido first, with their saldos per moneda.
type CashFlowBlock struct {
	Kind  string
	Lines []store.CashFlowLine
	// Shown is false when the Tipo filter leaves this side out.
	Shown bool
}

// Block is the kind's side of the page (store.CashFlowCobrar or CashFlowPagar).
func (p CashFlowPage) Block(kind string) CashFlowBlock {
	b := CashFlowBlock{Kind: kind, Shown: p.Tipo == "" || p.Tipo == kind}
	for _, l := range p.Lines {
		if l.Kind == kind {
			b.Lines = append(b.Lines, l)
		}
	}
	return b
}

// Overdue and Upcoming split the block into the Vencido group and the rest; the lines
// are already Vencido first.
func (b CashFlowBlock) Overdue() []store.CashFlowLine {
	i := slices.IndexFunc(b.Lines, func(l store.CashFlowLine) bool { return !l.Overdue() })
	if i < 0 {
		return b.Lines
	}
	return b.Lines[:i]
}

func (b CashFlowBlock) Upcoming() []store.CashFlowLine { return b.Lines[len(b.Overdue()):] }

// Totals are the block's saldos per moneda (pesos first), never converted.
func (b CashFlowBlock) Totals() []CashFlowBlockTotal {
	var out []CashFlowBlockTotal
	for _, m := range []string{"MXN", "USD"} {
		t := CashFlowBlockTotal{Moneda: m}
		n := 0
		for _, l := range b.Lines {
			if l.Currency == m {
				n++
				t.Saldo += l.Balance
			}
		}
		if n > 0 {
			out = append(out, t)
		}
	}
	return out
}

// CashFlowBlockTotal is a block's saldo in one moneda.
type CashFlowBlockTotal struct {
	Moneda string
	Saldo  money.Centavos
}

// Title is the block's heading; TotalLabel its total's, "Total por cobrar".
func (b CashFlowBlock) Title() string {
	if b.Kind == store.CashFlowCobrar {
		return "Cuentas por cobrar"
	}
	return "Cuentas por pagar"
}

func (b CashFlowBlock) TotalLabel() string {
	if b.Kind == store.CashFlowCobrar {
		return "Total por cobrar"
	}
	return "Total por pagar"
}

// ID is the block's anchor, "cuentas-por-cobrar".
func (b CashFlowBlock) ID() string {
	if b.Kind == store.CashFlowCobrar {
		return "cuentas-por-cobrar"
	}
	return "cuentas-por-pagar"
}

// Retenciones says whether the block shows the retenciones columns: the client's
// facturas carry them.
func (b CashFlowBlock) Retenciones() bool { return b.Kind == store.CashFlowCobrar }

// colspan is how many columns a row of the block spans; totalSpan how many come before
// the Saldo.
func (b CashFlowBlock) colspan() int   { return b.totalSpan() + 3 }
func (b CashFlowBlock) totalSpan() int {
	if b.Retenciones() {
		return 7
	}
	return 5
}

// EmptyText says why the block has no lines.
func (b CashFlowBlock) EmptyText(filtered bool) string {
	switch {
	case filtered && b.Kind == store.CashFlowCobrar:
		return "Ninguna cuenta por cobrar coincide con el filtro."
	case filtered:
		return "Ninguna cuenta por pagar coincide con el filtro."
	case b.Kind == store.CashFlowCobrar:
		return "No hay nada por cobrar."
	}
	return "No hay nada por pagar."
}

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
