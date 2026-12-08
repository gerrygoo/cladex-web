package views

import (
	"testing"

	"github.com/gerrygoo/cladex-web/internal/money"
	"github.com/gerrygoo/cladex-web/internal/store"
)

// Cuentas por cobrar (#93): a total per moneda, never converted, and each state's words.
func TestReceivables(t *testing.T) {
	row := func(moneda string, total, paid money.Centavos) store.Receivable {
		r := store.Receivable{Currency: moneda}
		r.Total, r.States.Paid = total, paid
		return r
	}
	rv := Receivables{Rows: []store.Receivable{row("USD", 500_00, 0), row("MXN", 1000_00, 400_00), row("MXN", 200_00, 0)}}
	got := rv.Totals()
	want := []ReceivableTotal{{"MXN", 1200_00, 400_00, 800_00}, {"USD", 500_00, 0, 500_00}}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Errorf("Totals = %+v, want %+v", got, want)
	}

	today := "2027-01-01"
	for _, c := range []struct {
		state, due, want string
	}{
		{store.ReceivableVencido, "2026-12-31", "Vencido · 1 día"},
		{store.ReceivableVencido, "2026-12-20", "Vencido · 12 días"},
		{store.ReceivablePorVencer, "2027-01-01", "Por vencer · vence hoy"},
		{store.ReceivablePorVencer, "2027-01-02", "Por vencer · vence mañana"},
		{store.ReceivablePorVencer, "2027-01-06", "Por vencer · en 5 días"},
		{store.ReceivableAlCorriente, "2027-01-20", "Al corriente"},
		{store.ReceivableAlCorriente, "", "Al corriente"},
	} {
		r := store.Receivable{State: c.state}
		r.States.DueOn = c.due
		if got := ReceivableStateText(r, today); got != c.want {
			t.Errorf("%s due %q: %q, want %q", c.state, c.due, got, c.want)
		}
	}
}
