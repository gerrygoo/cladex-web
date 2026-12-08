package store

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	cladex "github.com/gerrygoo/cladex-web"
)

// A proyecto's condiciones de pago, when it is due and when it is Vencido (#91).
func TestCreditTerms(t *testing.T) {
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
	load := func() *Project {
		t.Helper()
		p, err := s.ProjectByFolio(ctx, "QA0001")
		if err != nil || p == nil {
			t.Fatalf("ProjectByFolio: %v, %v", p, err)
		}
		return p
	}
	set := func(days int) {
		t.Helper()
		if err := s.SetCreditTerms(ctx, project, user, days); err != nil {
			t.Fatalf("SetCreditTerms(%d): %v", days, err)
		}
	}
	due := func(what, day string, overdue bool) {
		t.Helper()
		if p := load(); p.States.DueOn != day || p.States.Overdue != overdue {
			t.Errorf("%s: due %q, overdue %v; want %q, %v", what, p.States.DueOn, p.States.Overdue, day, overdue)
		}
	}
	// today is Mexico City's, and n days from it.
	today := func(n int) string { return time.Now().In(mexicoCity).AddDate(0, 0, n).Format("2006-01-02") }

	if err := s.SetCreditTerms(ctx, project, user, 30); !errors.Is(err, ErrBadTransition) {
		t.Errorf("credit on a prospecto = %v, want ErrBadTransition", err)
	}
	if err := s.ReceiveOC(ctx, project, user, testOC, nil, ""); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []int{-1, MaxCreditDays + 1} {
		if err := s.SetCreditTerms(ctx, project, user, bad); !errors.Is(err, ErrBadTransition) {
			t.Errorf("SetCreditTerms(%d) = %v, want ErrBadTransition", bad, err)
		}
	}
	due("contado", "", false)
	set(30)
	set(30) // no change, no entry
	due("not invoiced", "", false)
	if p := load(); p.CreditDays != 30 || !strings.HasPrefix(p.LastBody, "Condiciones de pago: crédito 30 días, registrado por ") ||
		!strings.HasSuffix(p.LastBody, " el "+dayText(today(0))+".") {
		t.Errorf("after 30 days: %d, %q", p.CreditDays, p.LastBody)
	}
	var n int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM quote_comments WHERE body LIKE 'Condiciones de pago:%'`).Scan(&n); err != nil || n != 1 {
		t.Errorf("history entries = %d, %v; want 1", n, err)
	}
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM audit_log WHERE table_name = 'projects'
		AND json_extract(new_values, '$.credit_days') = 30`).Scan(&n); err != nil || n != 1 {
		t.Errorf("audit rows = %d, %v; want 1", n, err)
	}

	// The last day isn't overdue; the next one is.
	factura := func(uuid, issuedOn, stampedAt string) {
		exec(`INSERT INTO comprobantes (tipo, project_id, quote_id, status, metodo_pago, total, uuid, issued_on, stamped_at, created_by)
			VALUES ('factura', ?, ?, 'timbrada', 'PPD', 100000, ?, NULLIF(?, ''), ?, ?)`, project, q.ID, uuid, issuedOn, stampedAt, user)
	}
	factura("A", today(-30), "2020-01-01T00:00:00Z")
	due("due today", today(0), false)
	exec(`UPDATE comprobantes SET issued_on = ? WHERE uuid = 'A'`, today(-31))
	due("due yesterday", today(-1), true)

	// Overdue and partly paid, it is found as either, in Proyectos and Facturas.
	if err := s.RecordPayment(ctx, project, user, 40000, "2026-11-10", "03", nil); err != nil {
		t.Fatal(err)
	}
	found := func(filter, value string, want bool) {
		t.Helper()
		f := Filters{filter: {value}}
		if filter == "cobro" {
			list, err := s.ListProjects(ctx, "", "cobro", "asc", f)
			if err != nil || (len(list) == 1) != want {
				t.Errorf("Proyectos %s=%s: %d rows, %v; want found %v", filter, value, len(list), err, want)
			}
			return
		}
		rows, err := s.ListBilling(ctx, "condiciones", "asc", f)
		if err != nil || (len(rows) == 1) != want {
			t.Errorf("Facturas %s=%s: %d rows, %v; want found %v", filter, value, len(rows), err, want)
		}
	}
	found("cobro", CobroVencido, true)
	found("cobro", CobroParcial, true)
	found("cobro", CobroPendiente, false)
	found("condiciones", CobroVencido, true)
	found("condiciones", TermsCredito, true)
	found("condiciones", TermsContado, false)
	// With other filters after it, its values still go to the right places.
	if list, err := s.ListProjects(ctx, "", "", "", Filters{"cobro": {CobroVencido, CobroPagado}, "probabilidad": {"90"}, "folio": {"QA"}}); err != nil || len(list) != 0 {
		t.Errorf("combined filters: %d rows, %v; want none (probabilidad is only a prospecto's)", len(list), err)
	}
	if list, err := s.ListProjects(ctx, "", "", "", Filters{"folio": {"QA"}, "cobro": {CobroVencido, CobroPagado}, "etapa": {StageEnCurso}}); err != nil || len(list) != 1 {
		t.Errorf("combined filters: %d rows, %v; want 1", len(list), err)
	}

	// Paid, it isn't overdue nor can it change; with a payment deleted it can again.
	if err := s.RecordPayment(ctx, project, user, 60000, "2026-11-11", "03", nil); err != nil {
		t.Fatal(err)
	}
	due("paid", today(-1), false)
	found("cobro", CobroVencido, false)
	found("condiciones", CobroVencido, false)
	if err := s.SetCreditTerms(ctx, project, user, 60); !errors.Is(err, ErrProjectPaid) {
		t.Errorf("credit on a paid proyecto = %v, want ErrProjectPaid", err)
	}
	payments, _ := s.ListPayments(ctx, project)
	if err := s.DeletePayment(ctx, project, payments[0].ID, user, "Error"); err != nil {
		t.Fatal(err)
	}
	due("a payment deleted", today(-1), true)

	// Cancelled, it goes back to no due day; a replacement counts from its own date.
	exec(`UPDATE comprobantes SET status = 'cancelada' WHERE uuid = 'A'`)
	due("factura cancelled", "", false)
	factura("B", today(-5), "2020-01-01T00:00:00Z")
	due("replaced", today(25), false)
	exec(`UPDATE comprobantes SET status = 'cancelacion_pendiente' WHERE uuid = 'B'`)
	due("cancellation pending", today(25), false)

	// Without issued_on: 03:00 UTC is still the day before in Mexico City; a manual
	// factura's stamped_at is already local.
	exec(`UPDATE comprobantes SET issued_on = NULL, stamped_at = '2099-01-11T03:00:00.5Z' WHERE uuid = 'B'`)
	due("stamped in the evening", "2099-02-09", false)
	exec(`UPDATE comprobantes SET stamped_at = '2099-01-10T23:00:00' WHERE uuid = 'B'`)
	due("recorded by hand", "2099-02-09", false)

	// A folio typed in before facturación was in the app.
	exec(`UPDATE comprobantes SET status = 'cancelada' WHERE uuid = 'B'`)
	exec(`UPDATE projects SET invoice_ref = 'F-1', invoice_date = '2026-01-31' WHERE id = ?`, project)
	due("typed folio", "2026-03-02", true)
	exec(`UPDATE projects SET invoice_ref = NULL, invoice_date = NULL WHERE id = ?`, project)

	// Back to Contado; and undoing the O.C. takes the credit off with it.
	set(0)
	if p := load(); p.CreditDays != 0 || !strings.HasPrefix(p.LastBody, "Condiciones de pago: contado, registrado por ") {
		t.Errorf("after Contado: %d, %q", p.CreditDays, p.LastBody)
	}
	set(1)
	if p := load(); !strings.HasPrefix(p.LastBody, "Condiciones de pago: crédito 1 día,") {
		t.Errorf("after 1 day: %q", p.LastBody)
	}
	if err := s.UndoReceiveOC(ctx, project, user, "Error"); err != nil {
		t.Fatal(err)
	}
	if p := load(); p.CreditDays != 0 {
		t.Errorf("credit after undoing the O.C. = %d", p.CreditDays)
	}
}

// 0056 takes each comprobante's issued_on from its XML's Fecha, not from when it was
// stamped or, in a complemento, when it was paid; without one it stays NULL.
func TestMigration0056(t *testing.T) {
	ctx := context.Background()
	dsn := filepath.Join(t.TempDir(), "up.db")
	old, err := Open(ctx, dsn, migrationsBefore(t, "0056"))
	if err != nil {
		t.Fatal(err)
	}
	q, user := projectFixture(t, old)
	want := map[string]string{
		"stamped": "2026-11-12", "newline": "2026-11-13", "pago": "2026-11-14", "bad": "", "none": "",
	}
	for uuid, xml := range map[string]any{
		"stamped": `<cfdi:Comprobante Serie="F" Fecha="2026-11-12T19:30:00"><t:TimbreFiscalDigital FechaTimbrado="2026-11-15T08:00:00"/></cfdi:Comprobante>`,
		"newline": "<cfdi:Comprobante\n\tFecha=\"2026-11-13T10:00:00\"/>",
		"pago":    `<cfdi:Comprobante Fecha="2026-11-14T10:00:00"><p:Pago FechaPago="2026-11-01T12:00:00"/></cfdi:Comprobante>`,
		"bad":     `<cfdi:Comprobante Fecha="12/11/2026"/>`,
		"none":    nil,
	} {
		if _, err := old.db.ExecContext(ctx, `INSERT INTO comprobantes (tipo, project_id, quote_id, status, uuid, xml, created_by)
			VALUES ('factura', ?, ?, 'timbrada', ?, ?, ?)`, *q.ProjectID, q.ID, uuid, xml, user); err != nil {
			t.Fatal(err)
		}
	}
	closeShimmed(t, old)

	s, err := Open(ctx, dsn, cladex.MigrationsFS)
	if err != nil {
		t.Fatalf("migrate: %v", err)
	}
	defer s.Close()
	for uuid, day := range want {
		var got string
		if err := s.db.QueryRowContext(ctx, `SELECT COALESCE(issued_on, '') FROM comprobantes WHERE uuid = ?`, uuid).Scan(&got); err != nil || got != day {
			t.Errorf("%s: issued_on = %q, %v; want %q", uuid, got, err, day)
		}
	}
	if p, err := s.ProjectByFolio(ctx, "QA0001"); err != nil || p.CreditDays != 0 {
		t.Errorf("a proyecto from before has credit: %+v, %v", p, err)
	}
}

// #92: a factura validated (lista) or rejected carries the old terms in its frozen
// request, so changing the credit sends it back to borrador.
func TestCreditTermsResetValidatedFactura(t *testing.T) {
	ctx := context.Background()
	s := newTestStore(t)
	q, user := projectFixture(t, s)
	project := *q.ProjectID
	if err := s.ReceiveOC(ctx, project, user, testOC, nil, ""); err != nil {
		t.Fatal(err)
	}
	insert := func(status string) int64 {
		t.Helper()
		var id int64
		if err := s.db.QueryRowContext(ctx, `INSERT INTO comprobantes (tipo, project_id, quote_id, status, metodo_pago, total, request, request_sha256, created_by)
			VALUES ('factura', ?, ?, ?, 'PPD', 100, '{}', 'abc', ?) RETURNING id`, project, q.ID, status, user).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	lista := insert(CompLista)
	if err := s.SetCreditTerms(ctx, project, user, 30); err != nil {
		t.Fatal(err)
	}
	if c, _ := s.ComprobanteByID(ctx, lista); c.Status != CompBorrador || c.Request != "" || c.CreditDays != 30 {
		t.Errorf("lista after the change: %s, request %q, %d days", c.Status, c.Request, c.CreditDays)
	}
	if got := CleanCondiciones("  2%  de descuento\n| pagando en 10 días "); got != "2% de descuento pagando en 10 días" {
		t.Errorf("CleanCondiciones = %q", got)
	}
}
