package views

import (
	"net/url"
	"testing"

	"github.com/gerrygoo/cladex-web/internal/store"
)

func TestCashFlowPeriodEnd(t *testing.T) {
	// 2026-12-16 is a Wednesday; its week runs Monday 14 to Sunday 20.
	for _, c := range []struct {
		today string
		weeks int
		want  string
	}{
		{"2026-12-16", 1, "2026-12-20"},
		{"2026-12-16", 4, "2027-01-10"},
		{"2026-12-14", 1, "2026-12-20"}, // Monday
		{"2026-12-20", 1, "2026-12-20"}, // Sunday
		{"bad", 1, ""},
	} {
		if got := cashFlowPeriodEnd(c.today, c.weeks); got != c.want {
			t.Errorf("%s + %d weeks = %s, want %s", c.today, c.weeks, got, c.want)
		}
	}
}

// The filters keep what they say; Vencido stays whatever the periodo; the totals are per
// moneda, of the lines shown.
func TestNewCashFlowPage(t *testing.T) {
	cf := &store.CashFlow{PendingInvoices: 2, Lines: []store.CashFlowLine{
		{Kind: store.CashFlowPagar, Currency: "MXN", Balance: 300, DueOn: "2026-11-01", State: store.ReceivableVencido},
		{Kind: store.CashFlowCobrar, Currency: "MXN", Balance: 1000, DueOn: "2026-12-18", State: store.ReceivablePorVencer},
		{Kind: store.CashFlowCobrar, Currency: "USD", Balance: 50, DueOn: "", State: store.ReceivableAlCorriente},
		{Kind: store.CashFlowPagar, Currency: "MXN", Balance: 200, DueOn: "2027-03-01", State: store.ReceivableAlCorriente},
	}}
	page := func(q string) CashFlowPage {
		v, _ := url.ParseQuery(q)
		return NewCashFlowPage(cf, "2026-12-16", v, nil)
	}
	for _, c := range []struct {
		q    string
		want int
	}{
		{"", 4},
		{"tipo=cobrar", 2},
		{"tipo=pagar&estado=vencido", 1},
		{"moneda=USD", 1},
		{"periodo=4", 3}, // the March one is out; Vencido and Contado stay
		{"periodo=99&tipo=x&estado=y&moneda=EUR", 4},
	} {
		if got := len(page(c.q).Lines); got != c.want {
			t.Errorf("%q: %d lines, want %d", c.q, got, c.want)
		}
	}
	if p := page("periodo=99&tipo=x"); p.HasFilters() {
		t.Error("unknown filter values count as filters")
	}
	p := page("")
	if len(p.Overdue()) != 1 || len(p.Upcoming()) != 3 || p.PendingInvoices != 2 {
		t.Errorf("groups: %d overdue, %d upcoming", len(p.Overdue()), len(p.Upcoming()))
	}
	tot := p.Totals()
	if len(tot) != 2 || tot[0].Moneda != "MXN" || tot[0].Cobrar != 1000 || tot[0].Pagar != 500 || tot[0].Neto() != 500 ||
		tot[1].Moneda != "USD" || tot[1].Neto() != 50 {
		t.Errorf("totals: %+v", tot)
	}
}

// The summary projects the saldo en bancos only without a Tipo or Estado filter; with a
// Moneda filter, only that moneda's.
func TestCashFlowPageProjection(t *testing.T) {
	cf := &store.CashFlow{Lines: []store.CashFlowLine{
		{Kind: store.CashFlowCobrar, Currency: "MXN", Balance: 1000, DueOn: "2026-12-18", State: store.ReceivablePorVencer},
	}}
	balances := []store.BankBalance{{Moneda: "USD", Amount: 9, AsOf: "2026-12-10"}, {Moneda: "MXN", Amount: 50, AsOf: "2026-12-01"}}
	page := func(q string) CashFlowPage {
		v, _ := url.ParseQuery(q)
		return NewCashFlowPage(cf, "2026-12-16", v, balances)
	}
	p := page("saldo=1")
	if !p.Projects || !p.Saved || len(p.Summaries) != 2 || p.Summaries[0].Balance == nil || p.Summaries[0].Weeks[0].Closing != 1050 ||
		len(p.CurrentBalances()) != 2 {
		t.Errorf("unfiltered: %+v", p.Summaries)
	}
	if p := page("tipo=cobrar"); p.Projects || len(p.Summaries) != 1 || p.Summaries[0].Balance != nil {
		t.Errorf("tipo filter projects: %+v", p.Summaries)
	}
	if p := page("moneda=USD"); len(p.Summaries) != 1 || p.Summaries[0].Moneda != "USD" || p.Summaries[0].Balance.Amount != 9 {
		t.Errorf("USD filter: %+v", p.Summaries)
	}
	if got := cashFlowMonthText(store.CashFlowBucket{Start: "2027-01-01"}); got != "Enero 2027" {
		t.Error(got)
	}
	if got := cashFlowWeekText(store.CashFlowBucket{Start: "2026-12-14", End: "2026-12-20"}); got != "14/12/2026 al 20/12/2026" {
		t.Error(got)
	}
}
