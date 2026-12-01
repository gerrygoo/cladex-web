package store

import (
	"context"
	"errors"
	"strings"
	"testing"
)

// convertLead leaves lead id as Convertir en proyecto did before #82 replaced it with
// Agregar como cliente: production still has leads like this.
func convertLead(t *testing.T, s *Store, id, customerID, userID int64) *Quote {
	t.Helper()
	ctx := context.Background()
	qaID, _ := s.QuoteTypeIDByPrefix(ctx, "QA")
	q, err := s.CreateDraftQuoteOfType(ctx, customerID, userID, qaID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.ExecContext(ctx, `UPDATE leads SET status = 'convertido', customer_id = ?, quote_id = ?,
		closed_at = '2026-11-19T00:00:00.000Z' WHERE id = ?`, customerID, q.ID, id); err != nil {
		t.Fatal(err)
	}
	return q
}

// A lead is created, followed up, lost and reopened, added as a customer (staying open),
// closed and reopened (#82).
func TestLeadLifecycle(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	customerID, userID, _, _ := seedQuoteFixtures(t, s, ctx)
	adminID, err := s.CreateUser(ctx, "ana", "Ana", "hash", "admin")
	if err != nil {
		t.Fatal(err)
	}

	if errs := (LeadInput{ContactName: " ", UserID: userID}).Errors(); errs["contact_name"] == "" || errs["phone"] == "" {
		t.Errorf("empty lead errors = %v", errs)
	}
	if errs := (LeadInput{ContactName: "Juan", Email: "juan@", UserID: userID}).Errors(); errs["email"] == "" {
		t.Errorf("bad email errors = %v", errs)
	}

	id, err := s.CreateLead(ctx, LeadInput{ContactName: "Juan Pérez", Company: "Eléctrica Norte", Phone: "5512345678",
		UserID: userID, NextFollowUp: "2026-11-20"}, "Pidió precios de CCA.", adminID)
	if err != nil {
		t.Fatal(err)
	}
	l, err := s.LeadByID(ctx, id)
	if err != nil || l == nil || l.Label() != "Juan Pérez · Eléctrica Norte" || !l.Open() || l.LastBody != "Pidió precios de CCA." {
		t.Fatalf("new lead = %+v, %v", l, err)
	}
	if !l.FollowUpDue("2026-11-20") || l.FollowUpDue("2026-11-19") {
		t.Error("FollowUpDue is off")
	}

	// A new contact of an existing customer.
	other, err := s.CreateLead(ctx, LeadInput{ContactName: "Carla", CustomerID: &customerID, Company: "ignorada", Email: "carla@peme.mx", UserID: adminID}, "", adminID)
	if err != nil {
		t.Fatal(err)
	}
	if o, _ := s.LeadByID(ctx, other); o.Company != "" || o.CompanyName() == "" || o.CustomerID == nil {
		t.Errorf("customer lead = %+v", o)
	}
	if mine, _ := s.ListLeads(ctx, LeadAbierto, userID); len(mine) != 1 || mine[0].ID != id {
		t.Errorf("ListLeads(mine) = %+v", mine)
	}
	if all, _ := s.ListLeads(ctx, "", 0); len(all) != 2 || all[0].ID != id {
		t.Errorf("ListLeads(all) = %d leads, first %+v; want the one with a date first", len(all), all)
	}
	if due, _ := s.LeadsFollowUpBefore(ctx, "2026-11-21"); len(due) != 1 || due[0].ID != id {
		t.Errorf("LeadsFollowUpBefore = %+v", due)
	}

	next := "2026-11-25"
	if err := s.FollowUpLead(ctx, id, userID, &next, "Le mandé la lista."); err != nil {
		t.Fatal(err)
	}
	if err := s.UpdateLead(ctx, id, LeadInput{ContactName: "Juan Pérez", Company: "Eléctrica Norte", Phone: "5512345678", UserID: adminID}, adminID); err != nil {
		t.Fatal(err)
	}
	comments, _ := s.ListLeadComments(ctx, id)
	if len(comments) != 3 || comments[0].Body != "Vendedor responsable: Vendedor Uno → Ana." ||
		comments[1].Body != "Próximo seguimiento: 25/11/2026.\nLe mandé la lista." {
		var bodies []string
		for _, c := range comments {
			bodies = append(bodies, c.Body)
		}
		t.Errorf("history = %q", bodies)
	}

	if err := s.LoseLead(ctx, id, adminID, "Compró en otro lado"); err != nil {
		t.Fatal(err)
	}
	if err := s.FollowUpLead(ctx, id, adminID, nil, "x"); !errors.Is(err, ErrLeadState) {
		t.Errorf("follow-up on a lost lead: %v", err)
	}
	if l, _ = s.LeadByID(ctx, id); l.Status != LeadPerdido || l.NextFollowUp != "" || l.LostReason != "Compró en otro lado" {
		t.Errorf("lost lead = %+v", l)
	}
	if err := s.ReopenLead(ctx, id, adminID); err != nil {
		t.Fatal(err)
	}

	// It can't be closed before it's a customer.
	if err := s.CloseLead(ctx, id, adminID); !errors.Is(err, ErrLeadState) {
		t.Errorf("closing a lead that isn't a customer: %v", err)
	}
	newID, err := s.AddLeadCustomer(ctx, id, adminID, 0)
	if err != nil {
		t.Fatal(err)
	}
	if c, _ := s.CustomerByID(ctx, newID); c == nil || c.Name != "Eléctrica Norte" || c.ContactName != "Juan Pérez" || c.Phone != "5512345678" {
		t.Errorf("new customer = %+v", c)
	}
	if l, _ = s.LeadByID(ctx, id); !l.Open() || l.CustomerID == nil || *l.CustomerID != newID || l.CustomerAddedAt == "" || l.LastBody != "Agregado como cliente: Eléctrica Norte." {
		t.Errorf("lead added as a customer = %+v", l)
	}
	if _, err := s.AddLeadCustomer(ctx, id, adminID, 0); !errors.Is(err, ErrLeadState) {
		t.Errorf("adding it twice: %v", err)
	}
	if err := s.FollowUpLead(ctx, id, adminID, &next, ""); err != nil {
		t.Errorf("follow-up once it's a customer: %v", err)
	}

	if err := s.CloseLead(ctx, id, adminID); err != nil {
		t.Fatal(err)
	}
	if l, _ = s.LeadByID(ctx, id); l.Status != LeadCerrado || l.NextFollowUp != "" || l.ClosedAt == "" {
		t.Errorf("closed lead = %+v", l)
	}
	if due, _ := s.LeadsFollowUpBefore(ctx, "2099-01-01"); len(due) != 0 {
		t.Errorf("a closed lead still gets avisos: %+v", due)
	}
	if closed, _ := s.ListLeads(ctx, LeadCerrado, 0); len(closed) != 1 || closed[0].ID != id {
		t.Errorf("ListLeads(cerrado) = %+v", closed)
	}
	if converted, _ := s.ListLeads(ctx, LeadConvertido, 0); len(converted) != 0 {
		t.Errorf("ListLeads(convertido) has the closed lead: %+v", converted)
	}
	if err := s.ReopenLead(ctx, id, adminID); err != nil {
		t.Errorf("reopening a closed lead: %v", err)
	}
}

// A lead of an existing customer adds its person as one more contact, once, and leaves
// the main contact alone.
func TestAddLeadCustomerContact(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	customerID, userID, _, _ := seedQuoteFixtures(t, s, ctx)
	before, _ := s.CustomerByID(ctx, customerID)
	before.ContactName, before.Phone = "Carlos", "551"
	if err := s.UpdateCustomer(ctx, *before); err != nil {
		t.Fatal(err)
	}
	add := func(name, phone string, own *int64, chosen int64) {
		t.Helper()
		id, err := s.CreateLead(ctx, LeadInput{ContactName: name, Phone: phone, CustomerID: own, Company: "Otra", UserID: userID}, "", userID)
		if err != nil {
			t.Fatal(err)
		}
		if got, err := s.AddLeadCustomer(ctx, id, userID, chosen); err != nil || got != customerID {
			t.Fatalf("AddLeadCustomer(%s) = %d, %v", name, got, err)
		}
		if l, _ := s.LeadByID(ctx, id); !strings.HasPrefix(l.LastBody, "Agregado como contacto del cliente ") || l.Company != "" {
			t.Errorf("lead = %+v", l)
		}
	}
	add("Juan", "552", &customerID, 0)
	add("Juan", "552", &customerID, 0)   // already there
	add("Carlos", "551", &customerID, 0) // the main contact
	add("Ana", "553", nil, customerID)   // one picked from the similar customers
	contacts, err := s.ListCustomerContacts(ctx, customerID)
	if err != nil || len(contacts) != 2 || contacts[0].Name != "Juan" || contacts[1].Name != "Ana" || contacts[0].LeadID == nil {
		t.Errorf("contacts = %+v, %v", contacts, err)
	}
	if after, _ := s.CustomerByID(ctx, customerID); after.ContactName != "Carlos" || after.Phone != "551" {
		t.Errorf("main contact changed: %+v", after)
	}

	// Moved to another customer, a lead can be added to that one; not to a deleted one,
	// and then nothing is written.
	otherID, _ := s.CreateCustomer(ctx, Customer{Name: "Otro cliente"})
	in := LeadInput{ContactName: "Eva", Phone: "554", CustomerID: &customerID, UserID: userID}
	id, _ := s.CreateLead(ctx, in, "", userID)
	if _, err := s.AddLeadCustomer(ctx, id, userID, 0); err != nil {
		t.Fatal(err)
	}
	if err := s.UpdateLead(ctx, id, in, userID); err != nil {
		t.Fatal(err)
	}
	if l, _ := s.LeadByID(ctx, id); l.CustomerAddedAt == "" {
		t.Error("saving the lead's data without changes forgot it was added")
	}
	in.CustomerID = &otherID
	if err := s.UpdateLead(ctx, id, in, userID); err != nil {
		t.Fatal(err)
	}
	if err := s.SoftDeleteCustomer(ctx, otherID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddLeadCustomer(ctx, id, userID, 0); !errors.Is(err, ErrLeadCustomer) {
		t.Errorf("adding to a deleted customer: %v", err)
	}
	if l, _ := s.LeadByID(ctx, id); l.CustomerAddedAt != "" {
		t.Error("the lead says it was added to a deleted customer")
	}
}

// A lead converted before #82's change keeps its status and its proyecto's link, and
// can't be reopened by hand; deleting its draft opens it again.
func TestOldConvertedLeads(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	customerID, userID, _, _ := seedQuoteFixtures(t, s, ctx)
	lead := func() int64 {
		id, err := s.CreateLead(ctx, LeadInput{ContactName: "Juan", Phone: "55", UserID: userID}, "", userID)
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	id := lead()
	q := convertLead(t, s, id, customerID, userID)
	if l, _ := s.LeadByID(ctx, id); l.Status != LeadConvertido || l.QuoteFolio != q.Folio {
		t.Errorf("converted lead = %+v", l)
	}
	if err := s.ReopenLead(ctx, id, userID); !errors.Is(err, ErrLeadState) {
		t.Errorf("reopening a converted lead: %v", err)
	}
	if err := s.IssueQuote(ctx, q.ID, testIssue("sha")); err != nil {
		t.Fatal(err)
	}
	q, _ = s.QuoteByID(ctx, q.ID)
	if from, err := s.LeadOfProject(ctx, *q.ProjectID); err != nil || from == nil || from.ID != id || from.ProjectFolio == "" {
		t.Errorf("LeadOfProject = %+v, %v", from, err)
	}

	id = lead()
	q = convertLead(t, s, id, customerID, userID)
	if err := s.DeleteDraftQuote(ctx, q.ID); err != nil {
		t.Fatalf("DeleteDraftQuote: %v", err)
	}
	if l, _ := s.LeadByID(ctx, id); l.Status != LeadAbierto || l.QuoteID != nil {
		t.Errorf("lead after deleting its draft = %+v", l)
	}
}
