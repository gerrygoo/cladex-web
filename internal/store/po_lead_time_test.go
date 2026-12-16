package store

import (
	"context"
	"errors"
	"testing"
)

// TestPOLeadTime covers the tiempo de entrega of a supplier O.C. (#100 A.7): what is
// refused, the history note of each change, the expected window in días hábiles from
// the first confirmation, and a revision keeping it.
func TestPOLeadTime(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	q, user := poFixture(t, s)
	lines, _ := s.ListQuoteLines(ctx, q.ID)
	l, _ := LineFromQuote(lines[0], false)
	id := confirmTestPO(t, s, q, user, []PurchaseOrderLine{l}, "OC-QA0001-040127", 1)
	// Confirmed Monday 4/01/2027 at noon in Mexico City.
	if _, err := s.db.ExecContext(ctx, `UPDATE purchase_orders SET confirmed_at = '2027-01-04T18:00:00.000Z' WHERE id = ?`, id); err != nil {
		t.Fatal(err)
	}
	cal, err := s.LoadCalendar(ctx, 2027, 2027)
	if err != nil {
		t.Fatal(err)
	}
	po := func(id int64) *PurchaseOrder {
		t.Helper()
		p, err := s.PurchaseOrderByID(ctx, id)
		if err != nil || p == nil {
			t.Fatal(err)
		}
		return p
	}
	window := func(p *PurchaseOrder) string {
		from, to, ok := p.ExpectedDelivery(cal)
		if !ok {
			return "none"
		}
		return from.Format("02/01") + "-" + to.Format("02/01")
	}
	if got := window(po(id)); got != "none" {
		t.Errorf("without a tiempo de entrega = %s", got)
	}

	for _, lt := range []LeadTime{{0, 5, false}, {10, 5, false}, {366, 0, false}, {-1, 0, false}, {5, 400, false},
		{53, 0, true}, {2, 53, true}, {3, 2, true}} {
		if err := s.SetPOLeadTime(ctx, id, user, lt); !errors.Is(err, ErrBadLeadTime) {
			t.Errorf("%+v = %v, want ErrBadLeadTime", lt, err)
		}
	}
	if err := s.SetPOLeadTime(ctx, id, user, LeadTime{Min: 5, Max: 10}); err != nil {
		t.Fatal(err)
	}
	p := po(id)
	if p.LeadTimeText() != "5 a 10 días" || window(p) != "11/01-18/01" {
		t.Errorf("5 a 10 = %q, %s", p.LeadTimeText(), window(p))
	}
	proj, _ := s.ProjectByFolio(ctx, "QA0001")
	if want := "Tiempo de entrega de la orden de compra OC-QA0001-040127: 5 a 10 días, registrado por Rodolfo."; proj.LastBody != want {
		t.Errorf("history = %q, want %q", proj.LastBody, want)
	}
	// Semanas are 5 días hábiles each: 2 a 3 semanas from Monday 4/01 is 18/01 to 25/01.
	if err := s.SetPOLeadTime(ctx, id, user, LeadTime{Min: 2, Max: 3, Weeks: true}); err != nil {
		t.Fatal(err)
	}
	if p = po(id); p.LeadTimeText() != "2 a 3 semanas" || window(p) != "18/01-25/01" {
		t.Errorf("2 a 3 semanas = %q, %s", p.LeadTimeText(), window(p))
	}
	if proj, _ = s.ProjectByFolio(ctx, "QA0001"); proj.LastBody != "Tiempo de entrega de la orden de compra OC-QA0001-040127: 2 a 3 semanas, registrado por Rodolfo." {
		t.Errorf("history = %q", proj.LastBody)
	}
	if err := s.SetPOLeadTime(ctx, id, user, LeadTime{Min: 1, Weeks: true}); err != nil {
		t.Fatal(err)
	}
	if p = po(id); p.LeadTimeText() != "1 semana" || window(p) != "11/01-11/01" {
		t.Errorf("1 semana = %q, %s", p.LeadTimeText(), window(p))
	}
	// A single number: max = min counts as none.
	if err := s.SetPOLeadTime(ctx, id, user, LeadTime{Min: 5, Max: 5}); err != nil {
		t.Fatal(err)
	}
	if p = po(id); p.Lead.Max != 0 || p.Lead.Weeks || p.LeadTimeText() != "5 días" || window(p) != "11/01-11/01" {
		t.Errorf("5 = %q, %s", p.LeadTimeText(), window(p))
	}
	// A revision keeps it and counts from the original's confirmation.
	revID, err := s.CreatePurchaseOrderRevision(ctx, id, user, "Dirección")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.ConfirmPurchaseOrder(ctx, revID, PODraft{Lines: []PurchaseOrderLine{l}},
		POConfirmation{Number: "OC-QA0001-040127-R1", Seq: 1, ConfirmedAt: "2027-01-08T18:00:00.000Z", Document: "{}", UserID: user}); err != nil {
		t.Fatal(err)
	}
	if rev := po(revID); rev.Lead.Min != 5 || window(rev) != "11/01-11/01" {
		t.Errorf("revision = %d, %s", rev.Lead.Min, window(rev))
	}
	// The replaced one no longer takes changes; clearing the revision's is noted.
	if err := s.SetPOLeadTime(ctx, id, user, LeadTime{Min: 3}); !errors.Is(err, ErrPONotAllowed) {
		t.Errorf("on the replaced O.C. = %v", err)
	}
	if err := s.SetPOLeadTime(ctx, revID, user, LeadTime{}); err != nil {
		t.Fatal(err)
	}
	if proj, _ = s.ProjectByFolio(ctx, "QA0001"); proj.LastBody != "Tiempo de entrega de la orden de compra OC-QA0001-040127-R1: se quitó, registrado por Rodolfo." {
		t.Errorf("cleared = %q", proj.LastBody)
	}
}
