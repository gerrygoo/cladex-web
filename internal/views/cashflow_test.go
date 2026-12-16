package views

import (
	"bytes"
	"net/url"
	"testing"

	"github.com/xuri/excelize/v2"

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

// The workbook has the lines with the filters shown in the heading, amounts as numbers
// and dates as dates, and the summary of each moneda apart, by week and by month.
func TestWriteCashFlowExcel(t *testing.T) {
	cf := &store.CashFlow{PendingInvoices: 1, Lines: []store.CashFlowLine{
		{Kind: store.CashFlowPagar, Party: "Cable Anti Robo", ProjectLabel: "QA0001", Document: "B-77", Currency: "MXN",
			Total: 128_478, RetencionISR: 20, RetencionIVA: 30, Balance: 128_478, DueOn: "2026-12-01", State: store.ReceivableVencido},
		{Kind: store.CashFlowCobrar, Party: "Grupo PEME", ProjectLabel: "QA0002", Document: "F-12", Currency: "USD",
			Total: 50_000, Balance: 30_000, DueOn: "2026-12-22", State: store.ReceivableAlCorriente},
	}}
	balances := []store.BankBalance{{Moneda: "MXN", Amount: 100_000, AsOf: "2026-12-15"}}
	v, _ := url.ParseQuery("periodo=8")
	var buf bytes.Buffer
	if err := WriteCashFlowExcel(&buf, NewCashFlowPage(cf, "2026-12-16", v, balances)); err != nil {
		t.Fatal(err)
	}
	x, err := excelize.OpenReader(&buf)
	if err != nil {
		t.Fatal(err)
	}
	defer x.Close()
	if got := x.GetSheetList(); len(got) != 3 || got[0] != "Detalle" || got[1] != "Por semana" || got[2] != "Por mes" {
		t.Fatalf("sheets %v", got)
	}
	cell := func(sheet, name string) string {
		t.Helper()
		v, err := x.GetCellValue(sheet, name)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	raw := func(sheet, name string) string {
		t.Helper()
		v, err := x.GetCellValue(sheet, name, excelize.Options{RawCellValue: true})
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	for _, c := range []struct{ sheet, cell, want string }{
		{"Detalle", "A2", "Al 16/12/2026 · Periodo: Próximas 8 semanas"},
		{"Detalle", "A4", "Grupo"},
		{"Detalle", "A5", "Vencido"},
		{"Detalle", "C5", "Cable Anti Robo"},
		{"Detalle", "J5", "1,284.78"},
		{"Detalle", "H5", "0.20"},
		{"Detalle", "K5", "01/12/2026"},
		{"Detalle", "A6", "Por vencimiento"},
		{"Detalle", "F6", "USD"},
		{"Por semana", "A4", "Pesos (MXN)"},
		{"Por semana", "A5", "Saldo en bancos: $1,000.00 MXN, actualizado el 15/12/2026"},
		{"Por semana", "G6", "Saldo al cierre"},
		{"Por semana", "A7", "Vencido"},
		{"Por semana", "G7", "-284.78"},
		{"Por semana", "A8", "14/12/2026 al 20/12/2026"},
		{"Por mes", "A8", "Diciembre 2026"},
	} {
		if got := cell(c.sheet, c.cell); got != c.want {
			t.Errorf("%s!%s = %q, want %q", c.sheet, c.cell, got, c.want)
		}
	}
	if got := raw("Detalle", "J5"); got != "1284.78" {
		t.Errorf("saldo is not a number: %q", got)
	}
	if name := CashFlowExcelName("2026-12-16"); name != "flujo-de-efectivo-2026-12-16.xlsx" {
		t.Error(name)
	}
}
