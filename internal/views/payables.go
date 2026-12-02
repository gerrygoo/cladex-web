package views

import (
	"sort"
	"strconv"

	"github.com/gerrygoo/cladex-web/internal/money"
	"github.com/gerrygoo/cladex-web/internal/store"
)

// PayablePath is an action on an O.C.'s cuenta por pagar (#94).
func PayablePath(folio string, poID int64, action string) string {
	p := POPath(folio, poID, "cuenta")
	if action != "" {
		p += "/" + action
	}
	return p
}

// PayablePaymentPath is an action on one payment of the cuenta.
func PayablePaymentPath(folio string, poID, paymentID int64, action string) string {
	p := PayablePath(folio, poID, "pagos/"+strconv.FormatInt(paymentID, 10))
	if action != "" {
		p += "/" + action
	}
	return p
}

// PayablesPage is the Cuentas por pagar list: the cuentas the filter leaves, overdue first
// and then by vencimiento, and the saldo of each moneda, never converted.
type PayablesPage struct {
	Rows   []store.Payable
	Today  string
	Estado string // "" (pendientes: all but Pagado), "todas", or one of store.PayableStates
	Moneda string // "", "MXN" or "USD"
}

// SortPayables orders the cuentas the way the list shows them: overdue ones first, then by
// vencimiento (those without one last), then by O.C. number.
func SortPayables(rows []store.Payable, today string) {
	sort.SliceStable(rows, func(i, j int) bool {
		a, b := rows[i], rows[j]
		ao, bo := a.State(today) == store.PayableOverdue, b.State(today) == store.PayableOverdue
		if ao != bo {
			return ao
		}
		ad, bd := a.DueOn(), b.DueOn()
		if (ad == "") != (bd == "") {
			return bd == ""
		}
		if ad != bd {
			return ad < bd
		}
		return a.PONumber < b.PONumber
	})
}

// Keep reports whether the cuenta passes the page's filter.
func (p PayablesPage) Keep(r store.Payable) bool {
	if p.Moneda != "" && r.Currency() != p.Moneda {
		return false
	}
	switch state := r.State(p.Today); p.Estado {
	case store.PayableMissingComplement:
		return r.MissingComplements > 0
	case "":
		return state != store.PayablePaid
	case "todas":
		return true
	default:
		return state == p.Estado
	}
}

// Totals is the saldo of the listed cuentas in each moneda, MXN first.
func (p PayablesPage) Totals() []PayableTotal {
	by := map[string]money.Centavos{}
	for _, r := range p.Rows {
		by[r.Currency()] += r.Balance()
	}
	var out []PayableTotal
	for _, m := range []string{"MXN", "USD"} {
		if v, ok := by[m]; ok {
			out = append(out, PayableTotal{Moneda: m, Saldo: v})
		}
	}
	return out
}

// PayableTotal is the saldo in one moneda.
type PayableTotal struct {
	Moneda string
	Saldo  money.Centavos
}

// PayableFilter is one link of the list's filter.
type PayableFilter struct {
	Label, Href string
	Current     bool
}

// EstadoFilters are the list's links by state.
func (p PayablesPage) EstadoFilters() []PayableFilter {
	out := []PayableFilter{{Label: "Pendientes", Href: p.href("", p.Moneda), Current: p.Estado == ""}}
	for _, s := range store.PayableStates {
		out = append(out, PayableFilter{Label: s, Href: p.href(s, p.Moneda), Current: p.Estado == s})
	}
	return append(out, PayableFilter{Label: "Todas", Href: p.href("todas", p.Moneda), Current: p.Estado == "todas"})
}

// MonedaFilters are the list's links by moneda.
func (p PayablesPage) MonedaFilters() []PayableFilter {
	out := []PayableFilter{{Label: "Todas las monedas", Href: p.href(p.Estado, ""), Current: p.Moneda == ""}}
	for _, m := range []string{"MXN", "USD"} {
		out = append(out, PayableFilter{Label: m, Href: p.href(p.Estado, m), Current: p.Moneda == m})
	}
	return out
}

func (p PayablesPage) href(estado, moneda string) string {
	q := ""
	if estado != "" {
		q += "&estado=" + estado
	}
	if moneda != "" {
		q += "&moneda=" + moneda
	}
	if q == "" {
		return "/cuentas-por-pagar"
	}
	return "/cuentas-por-pagar?" + q[1:]
}

// PayableComplementPath is an action on one of the cuenta's complementos.
func PayableComplementPath(folio string, poID, complementID int64, action string) string {
	return PayablePath(folio, poID, "complementos/"+strconv.FormatInt(complementID, 10)+"/"+action)
}

// payablePPD reports whether the cuenta's factura is P.P.D., so its payments take the
// supplier's complemento.
func payablePPD(p store.Payable) bool { return p.Invoice != nil && p.Invoice.MetodoPago == "PPD" }

// missingComplementsText is how many payments lack the supplier's complemento.
func missingComplementsText(n int) string {
	if n == 1 {
		return "Falta el complemento de 1 pago"
	}
	return "Falta el complemento de " + strconv.Itoa(n) + " pagos"
}

// payableAmount is an amount with its moneda: "$1,285.28 MXN".
func payableAmount(c money.Centavos, moneda string) string {
	if c < 0 {
		return "-" + (-c).String() + " " + moneda
	}
	return c.String() + " " + moneda
}

// payableStateText is the cuenta's state as the screens show it: Vencido carries its days.
func payableStateText(p store.Payable, today string) string {
	s := p.State(today)
	if s != store.PayableOverdue {
		return s
	}
	d := p.DaysOverdue(today)
	if d == 1 {
		return s + " · 1 día"
	}
	return s + " · " + strconv.Itoa(d) + " días"
}

// payableTermsText is the cuenta's condición: "Contado" or "Crédito 30 días".
func payableTermsText(p store.Payable) string {
	if p.CreditDays == 0 {
		return "Contado"
	}
	return "Crédito " + strconv.FormatInt(p.CreditDays, 10) + " días"
}

// payableDueText is the vencimiento as the screens show it.
func payableDueText(p store.Payable) string {
	if due := p.DueOn(); due != "" {
		return dateText(due)
	}
	if p.CreditDays > 0 {
		return "Vence " + strconv.FormatInt(p.CreditDays, 10) + " días después de la factura"
	}
	return "Al llegar la factura"
}

// payableDifferenceText is the warning on a factura whose total differs from its O.C.'s.
func payableDifferenceText(p store.Payable) string {
	d := p.Difference()
	sign := "+"
	if d < 0 {
		sign, d = "-", -d
	}
	return "La factura tiene una diferencia de " + sign + d.String() + " " + p.Invoice.Moneda + " contra la orden de compra (" +
		payableAmount(p.Invoice.Total, p.Invoice.Moneda) + " contra " + payableAmount(p.POTotal, p.POCurrency) + ")."
}
