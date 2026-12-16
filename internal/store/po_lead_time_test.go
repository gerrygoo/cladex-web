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

	for _, c := range [][2]int{{0, 5}, {10, 5}, {366, 0}, {-1, 0}, {5, 400}} {
		if err := s.SetPOLeadTime(ctx, id, user, c[0], c[1]); !errors.Is(err, ErrBadLeadTime) {
			t.Errorf("%v = %v, want ErrBadLeadTime", c, err)
		}
	}
	if err := s.SetPOLeadTime(ctx, id, user, 5, 10); err != nil {
		t.Fatal(err)
	}
	p := po(id)
	if p.LeadTimeText() != "5 a 10 días hábiles" || window(p) != "11/01-18/01" {
		t.Errorf("5 a 10 = %q, %s", p.LeadTimeText(), window(p))
	}
	proj, _ := s.ProjectByFolio(ctx, "QA0001")
	if want := "Tiempo de entrega de la orden de compra OC-QA0001-040127: 5 a 10 días hábiles, registrado por Rodolfo."; proj.LastBody != want {
		t.Errorf("history = %q, want %q", proj.LastBody, want)
	}
	// A single number: max = min counts as none.
	if err := s.SetPOLeadTime(ctx, id, user, 5, 5); err != nil {
		t.Fatal(err)
	}
	if p = po(id); p.LeadMaxDays != 0 || p.LeadTimeText() != "5 días hábiles" || window(p) != "11/01-11/01" {
		t.Errorf("5 = %+v, %s", p.LeadTimeText(), window(p))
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
	if rev := po(revID); rev.LeadMinDays != 5 || window(rev) != "11/01-11/01" {
		t.Errorf("revision = %d, %s", rev.LeadMinDays, window(rev))
	}
	// The replaced one no longer takes changes; clearing the revision's is noted.
	if err := s.SetPOLeadTime(ctx, id, user, 3, 0); !errors.Is(err, ErrPONotAllowed) {
		t.Errorf("on the replaced O.C. = %v", err)
	}
	if err := s.SetPOLeadTime(ctx, revID, user, 0, 0); err != nil {
		t.Fatal(err)
	}
	if proj, _ = s.ProjectByFolio(ctx, "QA0001"); proj.LastBody != "Tiempo de entrega de la orden de compra OC-QA0001-040127-R1: se quitó, registrado por Rodolfo." {
		t.Errorf("cleared = %q", proj.LastBody)
	}
}
