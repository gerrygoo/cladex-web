package store

import (
	"context"
	"testing"
	"time"
)

// Cuentas por cobrar (#93): which proyectos are listed, their state, moneda and folio, and
// the filters. Backs docs/guia/facturas.md#cuentas-por-cobrar.
func TestListReceivables(t *testing.T) {
	ctx := context.Background()
	s := newTestStore(t)
	q, user := projectFixture(t, s)
	project := *q.ProjectID
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := s.db.ExecContext(ctx, query, args...); err != nil {
			t.Fatalf("%s: %v", query, err)
		}
	}
	exec(`UPDATE quotes SET total = 100000 WHERE id = ?`, q.ID)
	today := func(n int) string { return time.Now().In(mexicoCity).AddDate(0, 0, n).Format("2006-01-02") }
	list := func(f Filters) []Receivable {
		t.Helper()
		rows, err := s.ListReceivables(ctx, "", "", f)
		if err != nil {
			t.Fatal(err)
		}
		return rows
	}
	one := func(what string) Receivable {
		t.Helper()
		rows := list(nil)
		if len(rows) != 1 {
			t.Fatalf("%s: %d cuentas, want 1", what, len(rows))
		}
		return rows[0]
	}
	none := func(what string) {
		t.Helper()
		if rows := list(nil); len(rows) != 0 {
			t.Errorf("%s: %d cuentas, want none", what, len(rows))
		}
	}

	none("prospecto")
	if err := s.ReceiveOC(ctx, project, user, testOC, nil, ""); err != nil {
		t.Fatal(err)
	}
	if err := s.SetCreditTerms(ctx, project, user, 30); err != nil {
		t.Fatal(err)
	}
	none("not invoiced")

	// A folio typed in: 30 days from 1/12 is due 31/12.
	exec(`UPDATE projects SET invoice_ref = 'F-1', invoice_date = '2026-12-01' WHERE id = ?`, project)
	if r := one("typed folio"); r.FacturaFolio != "F-1" || r.FacturaID != 0 || r.InvoicedOn != "2026-12-01" ||
		r.States.DueOn != "2026-12-31" || r.Currency != "MXN" || r.Balance() != 100000 {
		t.Errorf("typed folio: %+v", r)
	}
	exec(`UPDATE projects SET invoice_ref = NULL, invoice_date = NULL WHERE id = ?`, project)

	// A stamped factura in dólares: its state follows the vencimiento.
	exec(`INSERT INTO comprobantes (tipo, project_id, quote_id, status, metodo_pago, moneda, serie, folio, total, uuid, issued_on, stamped_at, created_by)
		VALUES ('factura', ?, ?, 'timbrada', 'PPD', 'USD', 'F', 12, 100000, 'A', ?, '2020-01-01T00:00:00Z', ?)`, project, q.ID, today(-20), user)
	for _, c := range []struct {
		issuedDaysAgo int
		state         string
	}{
		{20, ReceivableAlCorriente}, // due in 10 days
		{23, ReceivablePorVencer},   // due in 7
		{30, ReceivablePorVencer},   // due today
		{31, ReceivableVencido},     // due yesterday
	} {
		exec(`UPDATE comprobantes SET issued_on = ? WHERE uuid = 'A'`, today(-c.issuedDaysAgo))
		if r := one("factura"); r.State != c.state || r.FacturaFolio != "F-12" || r.FacturaID == 0 || r.Currency != "USD" {
			t.Errorf("invoiced %d days ago: %q %q %q, want %q F-12 USD", c.issuedDaysAgo, r.State, r.FacturaFolio, r.Currency, c.state)
		}
	}

	// The total is the factura's, not the quote's (#95), with its retenciones.
	exec(`UPDATE comprobantes SET total = 110000, retencion_isr = 1000, retencion_iva = 1067 WHERE uuid = 'A'`)
	if r := one("factura total"); r.Total != 110000 || r.Balance() != 110000 || r.RetencionISR != 1000 || r.RetencionIVA != 1067 {
		t.Errorf("factura total: total %v balance %v ISR %v IVA %v", r.Total, r.Balance(), r.RetencionISR, r.RetencionIVA)
	}
	exec(`UPDATE comprobantes SET total = 100000, retencion_isr = 0, retencion_iva = 0 WHERE uuid = 'A'`)

	// Filters by estado, moneda, cliente and vendedor.
	for _, c := range []struct {
		f    Filters
		want int
	}{
		{Filters{"estado": {ReceivableVencido}}, 1},
		{Filters{"estado": {ReceivablePorVencer, ReceivableAlCorriente}}, 0},
		{Filters{"moneda": {"USD"}}, 1},
		{Filters{"moneda": {"MXN"}}, 0},
		{Filters{"cliente.is": {"Grupo PEME"}}, 1},
		{Filters{"cliente": {"otro"}}, 0},
		{Filters{"vendedor": {"zzz"}}, 0},
	} {
		if got := len(list(c.f)); got != c.want {
			t.Errorf("filter %v: %d cuentas, want %d", c.f, got, c.want)
		}
	}
	for _, col := range []string{"folio", "cliente", "vendedor", "fecha_factura", "moneda", "total", "pagado", "saldo", "vencimiento", "estado"} {
		if rows, err := s.ListReceivables(ctx, col, "desc", nil); err != nil || len(rows) != 1 {
			t.Errorf("sort by %s: %d, %v", col, len(rows), err)
		}
	}

	// Partly paid it stays with its saldo; Contado is never Vencido; paid in full it leaves.
	if err := s.RecordPayment(ctx, project, user, 40000, today(0), "03", nil); err != nil {
		t.Fatal(err)
	}
	if r := one("partly paid"); r.Balance() != 60000 || r.State != ReceivableVencido {
		t.Errorf("partly paid: balance %v, %q", r.Balance(), r.State)
	}
	if err := s.SetCreditTerms(ctx, project, user, 0); err != nil {
		t.Fatal(err)
	}
	if r := one("contado"); r.State != ReceivableAlCorriente || r.States.DueOn != "" {
		t.Errorf("contado: %q, due %q", r.State, r.States.DueOn)
	}
	if err := s.RecordPayment(ctx, project, user, 60000, today(0), "03", nil); err != nil {
		t.Fatal(err)
	}
	none("paid")
}
