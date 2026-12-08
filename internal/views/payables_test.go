package views

import (
	"testing"

	moneyPkg "github.com/gerrygoo/cladex-web/internal/money"
	"github.com/gerrygoo/cladex-web/internal/store"
)

// The issue's example: a QL proyecto with a cost of $100,000 and two O.C.s of $60,000 and
// $40,000 before IVA.
func TestProjectCostCheck(t *testing.T) {
	project := store.Project{Subtotal: 130_000_00, Profit: 30_000_00} // cost $100,000
	orders := []store.PurchaseOrder{{ID: 1, Status: store.POConfirmada, Currency: "MXN", Subtotal: 60_000_00},
		{ID: 2, Status: store.POConfirmada, Currency: "MXN", Subtotal: 40_000_00}}
	// A factura's total is its subtotal plus IVA; the O.C.s' totals likewise.
	inv := func(sub int64, moneda string, accepted bool) *store.SupplierInvoice {
		i := &store.SupplierInvoice{Subtotal: moneyPkg.Centavos(sub), Total: moneyPkg.Centavos(sub * 116 / 100), Moneda: moneda}
		if accepted {
			i.DifferenceAcceptedBy = "beto"
		}
		return i
	}
	payables := func(a, b *store.SupplierInvoice) map[int64]store.Payable {
		return map[int64]store.Payable{
			1: {PONumber: "OC-1", SupplierName: "Copperclad", POCurrency: "MXN", POTotal: 69_600_00, Invoice: a},
			2: {PONumber: "OC-2", SupplierName: "Ingram", POCurrency: "MXN", POTotal: 46_400_00, Invoice: b},
		}
	}
	for name, c := range map[string]struct {
		p       map[int64]store.Payable
		orders  []store.PurchaseOrder
		ok      bool
		diff    int64
		flag    bool
		missing int
		manual  int
	}{
		"both in, matching":   {payables(inv(60_000_00, "MXN", false), inv(40_000_00, "MXN", false)), orders, true, 0, false, 0, 0},
		"one $2,000 over":     {payables(inv(60_000_00, "MXN", false), inv(42_000_00, "MXN", false)), orders, true, 2_000_00, true, 0, 0},
		"over, accepted":      {payables(inv(60_000_00, "MXN", true), inv(42_000_00, "MXN", true)), orders, true, 2_000_00, false, 0, 0},
		"one missing":         {payables(inv(60_000_00, "MXN", false), nil), orders, true, -40_000_00, false, 1, 0},
		"one in dólares":      {payables(inv(60_000_00, "MXN", false), inv(2_000_00, "USD", false)), orders, true, -40_000_00, false, 0, 1},
		"no cuentas":          {nil, orders, false, 0, false, 0, 0},
		"an O.C. from before": {map[int64]store.Payable{1: {Invoice: inv(60_000_00, "MXN", false)}}, orders, false, 0, false, 0, 0},
		"a cancelled O.C.":    {map[int64]store.Payable{1: {Invoice: inv(100_000_00, "MXN", true)}, 2: {}}, []store.PurchaseOrder{orders[0], {ID: 2, Status: store.POCancelada}}, true, 0, false, 0, 0},
		// The O.C.s round each partida: they add up to a centavo over the quote's cost, and
		// the facturas match them. Not a descuadre.
		"rounding": {map[int64]store.Payable{
			1: {POCurrency: "MXN", POTotal: 69_600_00, Invoice: inv(60_000_00, "MXN", false)},
			2: {POCurrency: "MXN", POTotal: 46_400_01, Invoice: inv(40_000_01, "MXN", false)},
		}, []store.PurchaseOrder{orders[0], {ID: 2, Status: store.POConfirmada, Currency: "MXN", Subtotal: 40_000_01}}, true, 1, false, 0, 0},
	} {
		got, ok := projectCostCheck(project, ProjectPOs{Orders: c.orders, Payables: c.p})
		if ok != c.ok {
			t.Errorf("%s: ok = %v", name, ok)
			continue
		}
		if !ok {
			continue
		}
		if name == "both in, matching" && got.Ordered != 100_000_00 {
			t.Errorf("Ordered = %v", got.Ordered)
		}
		if int64(got.Diff) != c.diff || got.Flag != c.flag || len(got.Missing) != c.missing || len(got.Manual) != c.manual {
			t.Errorf("%s: %+v", name, got)
		}
	}
	if signedAmount(2_000_00) != "+$2,000.00" || signedAmount(-300) != "-$3.00" || signedAmount(0) != "$0.00" {
		t.Error("signedAmount")
	}
}
