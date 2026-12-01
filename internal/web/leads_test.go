package web

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"github.com/gerrygoo/cladex-web/internal/store"
)

// A vendedor adds a lead, sees everyone's, follows it up, adds it as a customer
// (choosing between a similar one and a new one), and closes it (#82).
func TestLeadsFlow(t *testing.T) {
	a := newTestAuth(t)
	h := NewLeads(a.store)
	vendedorID := createTestUser(t, a, "vendedor1", "vendedor", "hunter2")
	otherID := createTestUser(t, a, "rodolfo", "vendedor", "hunter2")
	ctx := context.Background()

	// Errors keep what was typed.
	rec := doForm(t, a, vendedorID, h.Create, "POST", "/leads", nil, url.Values{
		"contact_name": {"Juan Pérez"}, "company": {"Eléctrica Norte"}, "user_id": {strconv.FormatInt(vendedorID, 10)}}, false)
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "Escribe un teléfono o un correo") ||
		!strings.Contains(rec.Body.String(), `value="Eléctrica Norte"`) {
		t.Fatalf("lead without phone or email = %d", rec.Code)
	}

	rec = doForm(t, a, vendedorID, h.Create, "POST", "/leads", nil, url.Values{
		"contact_name": {"Juan Pérez"}, "company": {"Eléctrica Norte"}, "phone": {"55 1234 5678"},
		"user_id": {strconv.FormatInt(otherID, 10)}, "next_followup": {"2026-12-01"}, "note": {"Pidió precios de CCA."}}, false)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("Create = %d: %s", rec.Code, rec.Body.String())
	}
	loc := rec.Header().Get("Location")
	id := strings.TrimSuffix(strings.TrimPrefix(loc, "/leads/"), "?guardado=1")
	idPath := map[string]string{"id": id}

	// Everyone sees every lead.
	rec = doForm(t, a, vendedorID, h.List, "GET", "/leads", nil, nil, false)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Juan Pérez") {
		t.Fatalf("List = %d", rec.Code)
	}
	rec = doForm(t, a, vendedorID, h.List, "GET", "/leads?mios=1", nil, nil, false)
	if strings.Contains(rec.Body.String(), "Juan Pérez") {
		t.Error("Ver solo los míos lists Rodolfo's lead")
	}
	rec = doForm(t, a, vendedorID, h.Page, "GET", "/leads/"+id, idPath, nil, false)
	if body := rec.Body.String(); rec.Code != http.StatusOK || !strings.Contains(body, "Pidió precios de CCA.") || !strings.Contains(body, "Agregar como cliente") || strings.Contains(body, "Convertir en proyecto") {
		t.Fatalf("Page = %d", rec.Code)
	}

	// Emilio's order (#82): what's sent to the lead, then seguimiento, its data, and last
	// what it becomes.
	last := 0
	for _, section := range []string{`<dl class="quote-info">`, `id="informativas"`, `id="listas"`, `id="historial"`, `id="datos"`, `id="cliente"`} {
		at := strings.Index(rec.Body.String(), section)
		if at <= last {
			t.Errorf("lead page: %s is missing or out of order", section)
		}
		last = at
	}

	rec = doForm(t, a, vendedorID, h.Seguimiento, "POST", "/leads/"+id+"/seguimiento", idPath, url.Values{"proximo_seguimiento": {"2026-12-15"}}, false)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("follow-up without a comment = %d", rec.Code)
	}
	rec = doForm(t, a, vendedorID, h.Seguimiento, "POST", "/leads/"+id+"/seguimiento", idPath, url.Values{"proximo_seguimiento": {"2099-12-15"}, "note": {"Le mandé la lista."}}, false)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("Seguimiento = %d: %s", rec.Code, rec.Body.String())
	}
	rec = doForm(t, a, vendedorID, h.Perdido, "POST", "/leads/"+id+"/perdido", idPath, url.Values{}, false)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("Perdido without a reason = %d", rec.Code)
	}

	post := func(h http.HandlerFunc, action string, form url.Values) (int, string) {
		t.Helper()
		rec := doForm(t, a, vendedorID, h, "POST", "/leads/"+id+"/"+action, idPath, form, false)
		return rec.Code, rec.Body.String()
	}
	if code, _ := post(h.Cerrar, "cerrar", nil); code != http.StatusConflict {
		t.Errorf("closing a lead that isn't a customer = %d, want 409", code)
	}

	// A customer like it already exists: nothing is created until the user chooses.
	similarID, err := a.store.CreateCustomer(ctx, store.Customer{Name: "ELECTRICA NORTE S.A. de C.V.", ContactName: "Carlos"})
	if err != nil {
		t.Fatal(err)
	}
	code, body := post(h.Cliente, "cliente", nil)
	if code != http.StatusUnprocessableEntity || !strings.Contains(body, "Este cliente podría estar duplicado.") ||
		!strings.Contains(body, `tabindex="-1" autofocus`) || !strings.Contains(body, "Usar este cliente") || !strings.Contains(body, "Sí, darlo de alta de todos modos") {
		t.Fatalf("Cliente with a similar one = %d:\n%s", code, body)
	}
	if all, _ := a.store.ListCustomers(ctx, "", "name", "asc", nil); len(all) != 1 {
		t.Errorf("%d customers before choosing, want 1", len(all))
	}
	if code, body := post(h.Cliente, "cliente", url.Values{"customer_id": {"9999"}}); code != http.StatusUnprocessableEntity {
		t.Errorf("Cliente with an unknown customer = %d:\n%s", code, body)
	}
	if code, body := post(h.Cliente, "cliente", url.Values{"customer_id": {strconv.FormatInt(similarID, 10)}}); code != http.StatusSeeOther {
		t.Fatalf("Usar este cliente = %d:\n%s", code, body)
	}
	if code, _ := post(h.Cliente, "cliente", url.Values{"confirmar": {"1"}}); code != http.StatusConflict {
		t.Errorf("adding it twice = %d, want 409", code)
	}
	cid := strconv.FormatInt(similarID, 10)
	body = doForm(t, a, vendedorID, NewCustomers(a.store).EditPage, "GET", "/clientes/"+cid, map[string]string{"id": cid}, nil, false).Body.String()
	for _, want := range []string{"Otros contactos", "Juan Pérez", "55 1234 5678", `name="contact_name" value="Carlos"`, `href="/leads/` + id + `"`} {
		if !strings.Contains(body, want) {
			t.Errorf("customer page missing %q", want)
		}
	}

	if l, _ := a.store.ListLeads(ctx, "", 0); len(l) != 1 || l[0].LastBody != "Agregado como contacto del cliente ELECTRICA NORTE S.A. de C.V." {
		t.Errorf("lead history = %+v", l)
	}

	// It stays open until it's closed, and can be reopened.
	body = doForm(t, a, vendedorID, h.Page, "GET", "/leads/"+id, idPath, nil, false).Body.String()
	for _, want := range []string{"<dd>Abierto</dd>", "Guardar seguimiento", "Cerrar lead", "/cotizaciones/nueva?cliente=" + cid} {
		if !strings.Contains(body, want) {
			t.Errorf("lead added as a customer: page missing %q", want)
		}
	}
	if code, body := post(h.Cerrar, "cerrar", nil); code != http.StatusSeeOther {
		t.Fatalf("Cerrar = %d:\n%s", code, body)
	}
	body = doForm(t, a, vendedorID, h.Page, "GET", "/leads/"+id, idPath, nil, false).Body.String()
	if !strings.Contains(body, "Cerrado · ya es cliente") || !strings.Contains(body, "Reabrir lead") || strings.Contains(body, "Guardar seguimiento") {
		t.Errorf("closed lead's page:\n%s", body)
	}
	if body := doForm(t, a, vendedorID, h.List, "GET", "/leads?estado=cerrado", nil, nil, false).Body.String(); !strings.Contains(body, "Juan Pérez") {
		t.Error("Cerrados doesn't list it")
	}
	if code, _ := post(h.Reabrir, "reabrir", nil); code != http.StatusSeeOther {
		t.Errorf("Reabrir a closed lead = %d", code)
	}
}

// Without a similar customer, Agregar como cliente creates it right away.
func TestLeadNewCustomer(t *testing.T) {
	a := newTestAuth(t)
	h := NewLeads(a.store)
	ctx := context.Background()
	userID := createTestUser(t, a, "vendedor1", "vendedor", "hunter2")
	leadID, err := a.store.CreateLead(ctx, store.LeadInput{ContactName: "Eva Ríos", Email: "eva@x.mx", UserID: userID}, "", userID)
	if err != nil {
		t.Fatal(err)
	}
	id := strconv.FormatInt(leadID, 10)
	rec := doForm(t, a, userID, h.Cliente, "POST", "/leads/"+id+"/cliente", map[string]string{"id": id}, nil, false)
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/leads/"+id+"?cliente=1" {
		t.Fatalf("Cliente = %d → %q", rec.Code, rec.Header().Get("Location"))
	}
	if all, _ := a.store.ListCustomers(ctx, "", "name", "asc", nil); len(all) != 1 || all[0].Name != "Eva Ríos" || all[0].Email != "eva@x.mx" {
		t.Errorf("customers = %+v", all)
	}
}
