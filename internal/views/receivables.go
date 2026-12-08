package views

import (
	"strconv"

	"github.com/gerrygoo/cladex-web/internal/money"
	"github.com/gerrygoo/cladex-web/internal/store"
)

// Receivables is the Cuentas por cobrar page's data (#93): the cuentas the filters leave
// and the viewer's today.
type Receivables struct {
	Rows  []store.Receivable
	Today string
}

// ReceivableTotal is what is owed in one moneda.
type ReceivableTotal struct {
	Moneda             string
	Total, Paid, Saldo money.Centavos
}

// Totals adds up the listed cuentas in each moneda, MXN first, never converting one into
// the other.
func (r Receivables) Totals() []ReceivableTotal {
	by := map[string]*ReceivableTotal{}
	for _, row := range r.Rows {
		t := by[row.Currency]
		if t == nil {
			t = &ReceivableTotal{Moneda: row.Currency}
			by[row.Currency] = t
		}
		t.Total += row.Total
		t.Paid += row.States.Paid
		t.Saldo += row.Balance()
	}
	var out []ReceivableTotal
	for _, m := range store.Currencies {
		if t := by[m]; t != nil {
			out = append(out, *t)
		}
	}
	return out
}

// receivableStateFilter is the list's Estado filter.
var receivableStateFilter = enumFilter(
	FilterOption{store.ReceivableAlCorriente, store.ReceivableLabels[store.ReceivableAlCorriente]},
	FilterOption{store.ReceivablePorVencer, store.ReceivableLabels[store.ReceivablePorVencer]},
	FilterOption{store.ReceivableVencido, store.ReceivableLabels[store.ReceivableVencido]})

// receivableCurrencyFilter is its Moneda filter.
var receivableCurrencyFilter = enumFilter(FilterOption{"MXN", "MXN"}, FilterOption{"USD", "USD"})

// ReceivableStateText is the cuenta's state as the list shows it: Vencido carries its days
// late ("Vencido · 3 días"), Por vencer the days left ("Por vencer · vence hoy").
func ReceivableStateText(r store.Receivable, today string) string {
	label := store.ReceivableLabels[r.State]
	d, ok := daysBetween(r.States.DueOn, today)
	if !ok {
		return label
	}
	switch r.State {
	case store.ReceivableVencido:
		return label + " · " + store.DaysText(max(d, 1))
	case store.ReceivablePorVencer:
		switch {
		case d >= 0:
			return label + " · vence hoy"
		case d == -1:
			return label + " · vence mañana"
		default:
			return label + " · en " + store.DaysText(-d)
		}
	}
	return label
}

// receivableDueText is its vencimiento: the day, or Contado, which has none.
func receivableDueText(r store.Receivable) string {
	if r.States.DueOn != "" {
		return dateText(r.States.DueOn)
	}
	return "Contado"
}

// receivableTermsText is its condición: "Contado" or "Crédito 30 días".
func receivableTermsText(r store.Receivable) string {
	if r.CreditDays == 0 {
		return "Contado"
	}
	return "Crédito " + strconv.Itoa(r.CreditDays) + " días"
}
