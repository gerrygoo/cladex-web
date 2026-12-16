package store

import (
	"context"
	"strings"
	"testing"

	"github.com/gerrygoo/cladex-web/internal/money"
)

// TestProjectsListOrder covers #99: with the Etapa filter on only Cerrado · Ganado the
// list goes by closing day (the latest of factura, last delivery and last payment), and
// by default the Perdidos and Cancelados go to the end, newest first. A chosen column
// sort wins over both.
func TestProjectsListOrder(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	user, err := s.CreateUser(ctx, "rfm", "Rodolfo", "hash", "vendedor")
	if err != nil {
		t.Fatal(err)
	}
	type step struct {
		invoice, delivered string
		paid               []string
	}
	// newProject issues a QA quote created on created; with a step it is en curso, with
	// its O.C. confirmed and then invoiced, delivered and paid on those days.
	newProject := func(created string, st *step) (projectID, poID int64) {
		t.Helper()
		customer, err := s.CreateCustomer(ctx, Customer{Name: "Cliente " + created})
		if err != nil {
			t.Fatal(err)
		}
		q, err := s.CreateDraftQuote(ctx, customer, user, "QA")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := s.db.Exec(`INSERT INTO quote_lines (quote_id, line_no, description_snapshot, qty_milli, unit_price_micros, line_total, cost_micros)
			VALUES (?, 1, 'Cable', 200000, 1, 1, 5540000)`, q.ID); err != nil {
			t.Fatal(err)
		}
		if err := s.IssueQuote(ctx, q.ID, testIssue("sha-"+created)); err != nil {
			t.Fatal(err)
		}
		if q, err = s.QuoteByID(ctx, q.ID); err != nil {
			t.Fatal(err)
		}
		projectID = *q.ProjectID
		if _, err := s.db.Exec(`UPDATE projects SET created_at = ? WHERE id = ?`, created+"T12:00:00.000Z", projectID); err != nil {
			t.Fatal(err)
		}
		if _, err := s.db.Exec(`UPDATE quotes SET subtotal = 10000, iva = 1600, total = 11600 WHERE id = ?`, q.ID); err != nil {
			t.Fatal(err)
		}
		if st == nil {
			return projectID, 0
		}
		if err := s.ReceiveOC(ctx, projectID, user, testOC, nil, ""); err != nil {
			t.Fatal(err)
		}
		lines, _ := s.ListQuoteLines(ctx, q.ID)
		l, _ := LineFromQuote(lines[0], false)
		poID = confirmTestPO(t, s, q, user, []PurchaseOrderLine{l}, "OC-"+created, 1)
		if st.delivered != "" {
			if err := s.MarkDelivered(ctx, poID, user, st.delivered, nil); err != nil {
				t.Fatal(err)
			}
		}
		if err := s.RecordInvoice(ctx, projectID, user, Document{Ref: "F-" + created, Date: st.invoice}, "PUE", ""); err != nil {
			t.Fatal(err)
		}
		for _, day := range st.paid {
			if err := s.RecordPayment(ctx, projectID, user, money.Centavos(11600/len(st.paid)), day, "03", nil); err != nil {
				t.Fatal(err)
			}
		}
		return projectID, poID
	}
	// QA0001: closed 10/12 by its second payment, though created first of the closed ones.
	_, poA := newProject("2026-09-01", &step{"2026-12-03", "2026-12-05", []string{"2026-12-06", "2026-12-10"}})
	// QA0002: closed 22/11, created last.
	newProject("2026-11-01", &step{"2026-11-20", "2026-11-21", []string{"2026-11-22"}})
	// QA0003: closed 01/12 by its factura, the latest of its three dates.
	newProject("2026-10-01", &step{"2026-12-01", "2026-11-25", []string{"2026-11-30"}})
	// QA0004: invoiced and paid but not delivered: still en curso.
	newProject("2026-08-01", &step{"2026-12-12", "", []string{"2026-12-12"}})
	// QA0005 and QA0006: the newest, then lost and cancelled.
	lost, _ := newProject("2026-12-14", nil)
	cancelled, _ := newProject("2026-12-13", nil)
	if _, err := s.db.Exec(`UPDATE projects SET status = 'perdido' WHERE id = ?`, lost); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`UPDATE projects SET status = 'cancelado' WHERE id = ?`, cancelled); err != nil {
		t.Fatal(err)
	}

	folios := func(sort string, f Filters) string {
		t.Helper()
		ps, err := s.ListProjects(ctx, "", sort, "asc", f)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, p := range ps {
			out = append(out, p.Folio)
		}
		return strings.Join(out, ",")
	}
	for _, c := range []struct {
		name, sort string
		f          Filters
		want       string
	}{
		{"default: newest first, Perdidos and Cancelados last", "", nil, "QA0002,QA0003,QA0001,QA0004,QA0005,QA0006"},
		{"only Cerrado · Ganado: last closed first", "", Filters{"etapa": {StageCerrado}}, "QA0001,QA0003,QA0002"},
		{"Cerrado · Ganado and En curso: by creation", "", Filters{"etapa": {StageCerrado, StageEnCurso}}, "QA0002,QA0003,QA0001,QA0004"},
		{"Perdido and Cancelado: newest first", "", Filters{"etapa": {StagePerdido, StageCancelado}}, "QA0005,QA0006"},
		{"a column sort wins", "folio", nil, "QA0001,QA0002,QA0003,QA0004,QA0005,QA0006"},
		{"a column sort wins over closing day", "folio", Filters{"etapa": {StageCerrado}}, "QA0001,QA0002,QA0003"},
	} {
		if got := folios(c.sort, c.f); got != c.want {
			t.Errorf("%s = %s, want %s", c.name, got, c.want)
		}
	}

	// Undoing QA0001's delivery takes it out of Cerrado · Ganado; delivering it again on
	// a later day puts it back first, closed that day.
	if err := s.UndoDelivery(ctx, poA, user, "Faltó material"); err != nil {
		t.Fatal(err)
	}
	if got := folios("", Filters{"etapa": {StageCerrado}}); got != "QA0003,QA0002" {
		t.Errorf("after undoing QA0001's delivery = %s", got)
	}
	if err := s.MarkDelivered(ctx, poA, user, "2026-11-01", nil); err != nil {
		t.Fatal(err)
	}
	if got := folios("", Filters{"etapa": {StageCerrado}}); got != "QA0001,QA0003,QA0002" {
		t.Errorf("redelivered before its last payment = %s, want QA0001 still closed 10/12", got)
	}
}
