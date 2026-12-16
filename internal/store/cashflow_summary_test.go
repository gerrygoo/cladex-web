package store

import (
	"context"
	"errors"
	"testing"

	"github.com/gerrygoo/cladex-web/internal/money"
)

// The summary sums each moneda apart by week (Monday to Sunday) and by month, Vencido
// first, with no gaps; with a saldo en bancos each row closes with the balance plus every
// neto so far, Vencido's included.
func TestSummarizeCashFlow(t *testing.T) {
	// 2026-12-16 is a Wednesday.
	lines := []CashFlowLine{
		{Kind: CashFlowPagar, Currency: "MXN", Balance: 300, DueOn: "2026-12-01", State: ReceivableVencido},
		{Kind: CashFlowCobrar, Currency: "MXN", Balance: 1000, DueOn: ""}, // Contado: this week
		{Kind: CashFlowPagar, Currency: "MXN", Balance: 400, DueOn: "2026-12-20"},
		{Kind: CashFlowCobrar, Currency: "MXN", Balance: 500, DueOn: "2027-01-05"},
		{Kind: CashFlowCobrar, Currency: "USD", Balance: 70, DueOn: "2026-12-22"},
	}
	sums := SummarizeCashFlow(lines, "2026-12-16", map[string]BankBalance{"MXN": {Moneda: "MXN", Amount: 100, AsOf: "2026-12-15"}})
	if len(sums) != 2 || sums[0].Moneda != "MXN" || sums[1].Moneda != "USD" || sums[0].Balance == nil || sums[1].Balance != nil {
		t.Fatalf("summaries: %+v", sums)
	}
	type row struct {
		vencido              bool
		start, end           string
		cobrar, pagar, close int64
	}
	check := func(what string, got []CashFlowBucket, want []row) {
		t.Helper()
		if len(got) != len(want) {
			t.Fatalf("%s: %d rows, want %d: %+v", what, len(got), len(want), got)
		}
		for i, w := range want {
			g := got[i]
			if g.Vencido != w.vencido || g.Start != w.start || g.End != w.end || int64(g.Cobrar) != w.cobrar ||
				int64(g.Pagar) != w.pagar || int64(g.Closing) != w.close {
				t.Errorf("%s row %d: %+v, want %+v", what, i, g, w)
			}
		}
	}
	check("MXN weeks", sums[0].Weeks, []row{
		{true, "", "", 0, 300, -200},
		{false, "2026-12-14", "2026-12-20", 1000, 400, 400},
		{false, "2026-12-21", "2026-12-27", 0, 0, 400}, // no gap
		{false, "2026-12-28", "2027-01-03", 0, 0, 400},
		{false, "2027-01-04", "2027-01-10", 500, 0, 900},
	})
	check("MXN months", sums[0].Months, []row{
		{true, "", "", 0, 300, -200},
		{false, "2026-12-01", "2026-12-31", 1000, 400, 400},
		{false, "2027-01-01", "2027-01-31", 500, 0, 900},
	})
	check("USD weeks", sums[1].Weeks, []row{
		{false, "2026-12-14", "2026-12-20", 0, 0, 0},
		{false, "2026-12-21", "2026-12-27", 70, 0, 0},
	})

	// A moneda with only a balance still gets its summary.
	if sums := SummarizeCashFlow(nil, "2026-12-16", map[string]BankBalance{"USD": {Moneda: "USD", Amount: 5}}); len(sums) != 1 ||
		len(sums[0].Weeks) != 1 || sums[0].Weeks[0].Closing != 5 {
		t.Errorf("balance only: %+v", sums)
	}
	if sums := SummarizeCashFlow(nil, "2026-12-16", nil); len(sums) != 0 {
		t.Errorf("nothing: %+v", sums)
	}
}

// Every saldo en bancos typed is kept; the current one of a moneda is its latest; it is
// desactualizado after 7 days.
func TestBankBalances(t *testing.T) {
	ctx := context.Background()
	s := newTestStore(t)
	_, user := projectFixture(t, s)
	for _, b := range []struct {
		moneda string
		amount int64
		asOf   string
	}{{"MXN", 100, "2026-12-01"}, {"USD", 7, "2026-12-02"}, {"MXN", 250, "2026-12-08"}, {"MXN", 90, "2026-12-03"}} {
		if err := s.RecordBankBalance(ctx, b.moneda, money.Centavos(b.amount), b.asOf, user); err != nil {
			t.Fatal(err)
		}
	}
	for _, bad := range [][2]string{{"EUR", "2026-12-01"}, {"MXN", "1/12/2026"}} {
		if err := s.RecordBankBalance(ctx, bad[0], 1, bad[1], user); !errors.Is(err, ErrBankBalance) {
			t.Errorf("%v: %v", bad, err)
		}
	}
	history, err := s.BankBalances(ctx)
	if err != nil || len(history) != 4 || history[0].AsOf != "2026-12-08" || history[0].CreatedByName == "" {
		t.Fatalf("history: %+v, %v", history, err)
	}
	cur := CurrentBankBalances(history)
	if cur["MXN"].Amount != 250 || cur["USD"].Amount != 7 || len(cur) != 2 {
		t.Errorf("current: %+v", cur)
	}
	if cur["MXN"].Stale("2026-12-15") || !cur["MXN"].Stale("2026-12-16") {
		t.Error("stale after 7 days, not on the 7th")
	}
}
