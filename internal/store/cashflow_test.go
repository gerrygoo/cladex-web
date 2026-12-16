package store

import (
	"context"
	"testing"
	"time"
)

// The flujo de efectivo (#95) lists the cuentas por cobrar and por pagar with saldo, with
// their facturas' amounts and retenciones: an O.C. without the supplier's factura is only
// counted, Vencido comes first, and a cuenta paid in full leaves. Backs
// docs/guia/flujo-de-efectivo.md.
func TestCashFlow(t *testing.T) {
	ctx := context.Background()
	s := newTestStore(t)
	q, user := poFixture(t, s)
	project := *q.ProjectID
	day := func(n int) string { return time.Now().In(mexicoCity).AddDate(0, 0, n).Format("2006-01-02") }
	today := day(0)
	flow := func(what string) *CashFlow {
		t.Helper()
		cf, err := s.CashFlow(ctx, today)
		if err != nil {
			t.Fatalf("%s: %v", what, err)
		}
		return cf
	}

	if cf := flow("empty"); len(cf.Lines) != 0 || cf.PendingInvoices != 0 {
		t.Fatalf("empty: %+v", cf)
	}

	// A confirmed O.C. without the supplier's factura is not in the flujo, only counted.
	sup := seededSupplier(t, s)
	line, _ := LineFromQuote(catalogLine(1, "CCA 14", 200_000, `{"cost":"5.54"}`), false)
	days := int64(30)
	poID := confirmPayablePO(t, s, project, q.ID, user,
		PODraft{SupplierID: &sup.ID, PaymentForm: POPayCredit, CreditDays: &days, Lines: []PurchaseOrderLine{line}}, "OC-QA0001-011226")
	if cf := flow("O.C. sin factura"); len(cf.Lines) != 0 || cf.PendingInvoices != 1 {
		t.Fatalf("O.C. sin factura: %d lines, %d pending", len(cf.Lines), cf.PendingInvoices)
	}

	// Its factura, 40 days old at 30 days of crédito: Vencido, with its retenciones.
	doc := supplierXML("cccccccc-1111-2222-3333-444444444444", "CAR191126QX6", "CLA010101AB1", "MXN", "PPD",
		day(-40), "1108.00", "177.28", "0.50", "1284.78", [2]string{"001", "0.20"}, [2]string{"002", "0.30"})
	p, _ := s.PayableOfPO(ctx, poID)
	if err := s.RecordSupplierInvoice(ctx, p.ID, user, []byte(doc), nil); err != nil {
		t.Fatal(err)
	}
	// Our factura to the client, 5 days old at 30 days: Al corriente. A stamped factura
	// bills its quote, so their totals match.
	if _, err := s.db.ExecContext(ctx, `UPDATE quotes SET total = 50000 WHERE id = ?`, q.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.SetCreditTerms(ctx, project, user, 30); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.ExecContext(ctx, `INSERT INTO comprobantes (tipo, project_id, quote_id, status, metodo_pago, moneda, serie, folio,
		total, retencion_isr, retencion_iva, uuid, issued_on, stamped_at, created_by)
		VALUES ('factura', ?, ?, 'timbrada', 'PPD', 'MXN', 'F', 12, 50000, 1000, 0, 'R', ?, '2020-01-01T00:00:00Z', ?)`,
		project, q.ID, day(-5), user); err != nil {
		t.Fatal(err)
	}

	cf := flow("both")
	if len(cf.Lines) != 2 || cf.PendingInvoices != 0 {
		t.Fatalf("both: %d lines, %d pending", len(cf.Lines), cf.PendingInvoices)
	}
	pay, rec := cf.Lines[0], cf.Lines[1]
	if pay.Kind != CashFlowPagar || pay.Party != sup.Name || pay.Document != "B-77" || pay.Currency != "MXN" ||
		pay.Total != 128_478 || pay.RetencionISR != 20 || pay.RetencionIVA != 30 || pay.Balance != 128_478 ||
		pay.DueOn != day(-10) || pay.State != ReceivableVencido || pay.Payable == nil {
		t.Errorf("por pagar, Vencido first: %+v", pay)
	}
	if rec.Kind != CashFlowCobrar || rec.Document != "F-12" || rec.Total != 50_000 || rec.RetencionISR != 1000 ||
		rec.Balance != 50_000 || rec.DueOn != day(25) || rec.State != ReceivableAlCorriente || rec.NoFactura || rec.Receivable == nil {
		t.Errorf("por cobrar: %+v", rec)
	}

	// A payment lowers the saldo; paying the rest takes the line out.
	if err := s.RecordPayment(ctx, project, user, 20_000, today, "03", nil); err != nil {
		t.Fatal(err)
	}
	if cf := flow("partly paid"); cf.Lines[1].Balance != 30_000 {
		t.Errorf("partly paid: saldo %v", cf.Lines[1].Balance)
	}
	if err := s.RecordSupplierPayment(ctx, p.ID, user, 128_478, today, "03", nil); err != nil {
		t.Fatal(err)
	}
	if cf := flow("supplier paid"); len(cf.Lines) != 1 || cf.Lines[0].Kind != CashFlowCobrar {
		t.Errorf("supplier paid: %+v", cf.Lines)
	}
}

func TestPayableFlowState(t *testing.T) {
	for _, c := range []struct{ due, want string }{
		{"", ReceivableAlCorriente},
		{"2026-12-09", ReceivableVencido},
		{"2026-12-10", ReceivablePorVencer},
		{"2026-12-17", ReceivablePorVencer},
		{"2026-12-18", ReceivableAlCorriente},
	} {
		if got := payableFlowState(c.due, "2026-12-10"); got != c.want {
			t.Errorf("due %q: %s, want %s", c.due, got, c.want)
		}
	}
}

// Vencido first, then by vencimiento with Contado as today, por cobrar before por pagar.
func TestSortCashFlow(t *testing.T) {
	lines := []CashFlowLine{
		{Kind: CashFlowPagar, ProjectFolio: "a", DueOn: "2026-12-20"},
		{Kind: CashFlowCobrar, ProjectFolio: "b", DueOn: ""},
		{Kind: CashFlowPagar, ProjectFolio: "c", DueOn: "2026-12-10"},
		{Kind: CashFlowCobrar, ProjectFolio: "d", DueOn: "2026-12-01", State: ReceivableVencido},
		{Kind: CashFlowPagar, ProjectFolio: "e", DueOn: "2026-12-05", State: ReceivableVencido},
	}
	sortCashFlow(lines, "2026-12-10")
	got := ""
	for _, l := range lines {
		got += l.ProjectFolio
	}
	if got != "debca" {
		t.Errorf("order %s, want debca", got)
	}
}
