package web

import (
	"context"
	"database/sql"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	cladex "github.com/gerrygoo/cladex-web"
	"github.com/gerrygoo/cladex-web/internal/store"
)

// dashboardFixture is a store with its own file, so a test can write history behind the
// store's back (comment times, follow-up days), and the Dashboard handlers on it.
type dashboardFixture struct {
	a   *Auth
	raw *sql.DB
	d   *Dashboard
}

func newDashboardFixture(t *testing.T) *dashboardFixture {
	t.Helper()
	dsn := filepath.Join(t.TempDir(), "test.db")
	st, err := store.Open(context.Background(), dsn, cladex.MigrationsFS)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { st.Close() })
	raw, err := sql.Open("sqlite", dsn)
	if err != nil {
		t.Fatalf("open raw: %v", err)
	}
	t.Cleanup(func() { raw.Close() })
	return &dashboardFixture{a: NewAuth(st, false), raw: raw, d: NewDashboard(st, Build{})}
}

func (f *dashboardFixture) exec(t *testing.T, q string, args ...any) {
	t.Helper()
	if _, err := f.raw.Exec(q, args...); err != nil {
		t.Fatalf("exec %q: %v", q, err)
	}
}

func assertContains(t *testing.T, body string, wants ...string) {
	t.Helper()
	for _, w := range wants {
		if !strings.Contains(body, w) {
			t.Errorf("missing %q", w)
		}
	}
}

// stamp is t as the database writes timestamps.
func stamp(t time.Time) string { return t.UTC().Format("2006-01-02T15:04:05.000Z") }

// mxDay is the Mexico City midnight offset days from today.
func mxDay(offset int) time.Time {
	n := store.InMexicoCity(time.Now())
	return time.Date(n.Year(), n.Month(), n.Day(), 0, 0, 0, 0, store.MexicoCity()).AddDate(0, 0, offset)
}

// prospecto opens a proyecto of userID's for customer, worth subtotal centavos before IVA
// at probability, whose follow-up day is next, with every comment dated a month back
// (so none counts as attending it) plus the given ones. It returns the folio.
func (f *dashboardFixture) prospecto(t *testing.T, userID, customerID int64, next time.Time, probability int, subtotal int64, comments ...time.Time) string {
	t.Helper()
	ctx := context.Background()
	s := f.a.store
	q, err := s.CreateDraftQuote(ctx, customerID, userID, "QA")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.IssueQuote(ctx, q.ID, store.Issue{IssuedAt: stamp(mxDay(-40)), TermsSnapshot: "t",
		CustomerNameSnapshot: "c", VendedorSnapshot: "v", PDFSHA256: "x"}); err != nil {
		t.Fatal(err)
	}
	q, _ = s.QuoteByID(ctx, q.ID)
	f.exec(t, `UPDATE quotes SET subtotal = ?, total = ? WHERE id = ?`, subtotal, subtotal*116/100, q.ID)
	f.exec(t, `UPDATE projects SET next_followup_date = ?, probability = ? WHERE id = ?`, next.Format("2006-01-02"), probability, *q.ProjectID)
	f.exec(t, `UPDATE quote_comments SET created_at = ? WHERE quote_id = ?`, stamp(mxDay(-40)), q.ID)
	for _, c := range comments {
		f.exec(t, `INSERT INTO quote_comments (quote_id, user_id, body, created_at) VALUES (?, ?, 'Llamé', ?)`, q.ID, userID, stamp(c))
	}
	return q.Folio
}

func TestMisPendientes(t *testing.T) {
	f := newDashboardFixture(t)
	ana := createTestUser(t, f.a, "ana", "vendedor", "hunter2")
	beto := createTestUser(t, f.a, "beto", "admin", "hunter2")
	emsa, _ := f.a.store.CreateCustomer(context.Background(), store.Customer{Name: "EMSA"})
	overdue := f.prospecto(t, ana, emsa, mxDay(-7), 50, 1_000_00)
	f.prospecto(t, beto, emsa, mxDay(-7), 50, 1_000_00) // Beto's: not on Ana's list
	f.prospecto(t, ana, emsa, mxDay(3), 50, 1_000_00)   // not due

	get := func(user int64, query string) string {
		t.Helper()
		rec := doForm(t, f.a, user, f.d.MisPendientes, "GET", "/"+query, nil, nil, false)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET /%s = %d", query, rec.Code)
		}
		return rec.Body.String()
	}
	post := func(user int64, path string, pv map[string]string, h http.HandlerFunc, form url.Values) int {
		t.Helper()
		rec := doForm(t, f.a, user, h, "POST", path, pv, form, false)
		return rec.Code
	}

	body := get(ana, "")
	assertContains(t, body, "<h1>Mis pendientes</h1>", "Seguimiento de <a href=\"/proyectos/"+overdue+"\">"+overdue+"</a> · EMSA",
		`<span class="prioridad prioridad-muy_alta">Muy alta</span>`, "Agregar pendiente", "Completados", "Nada todavía.",
		`<tr id="nuevo-pendiente" class="new-row" hidden>`, "<h2 id=\"vendedores-titulo\">Vendedores</h2>")
	if strings.Count(body, "Seguimiento de ") != 1 {
		t.Errorf("Ana should see only her one overdue seguimiento: %s", body)
	}
	if strings.Contains(get(ana, "?agregar=1"), `<tr id="nuevo-pendiente" class="new-row" hidden>`) {
		t.Error("?agregar=1 should show the new row")
	}

	// Adding: an empty description is refused, with the row still open.
	rec := doForm(t, f.a, ana, f.d.AgregarPendiente, "POST", "/pendientes", nil, url.Values{"descripcion": {"  "}, "prioridad": {"alta"}}, false)
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "Escribe qué tienes pendiente.") ||
		!strings.Contains(rec.Body.String(), `<option value="alta" selected>`) {
		t.Fatalf("empty pendiente = %d: %s", rec.Code, rec.Body.String())
	}
	if rec := doForm(t, f.a, ana, f.d.AgregarPendiente, "POST", "/pendientes", nil, url.Values{"descripcion": {"x"}}, true); rec.Code != http.StatusSeeOther {
		t.Errorf("htmx add = %d", rec.Code)
	}
	if code := post(ana, "/pendientes", nil, f.d.AgregarPendiente, url.Values{"descripcion": {strings.Repeat("a", 501)}}); code != http.StatusUnprocessableEntity {
		t.Errorf("a 501-character pendiente = %d", code)
	}
	rec = doForm(t, f.a, ana, f.d.AgregarPendiente, "POST", "/pendientes", nil, url.Values{"descripcion": {"Mandarle mail a Sonepar"}, "prioridad": {"baja"}, "orden": {"asc"}}, false)
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/?dir=asc&hecho=agregado&sort=prioridad" {
		t.Fatalf("add = %d → %q", rec.Code, rec.Header().Get("Location"))
	}
	open, _ := f.a.store.OpenPendientes(context.Background(), ana)
	if len(open) != 2 || open[1].Body != "Mandarle mail a Sonepar" || open[1].Priority != "baja" || open[0].Priority != "media" {
		t.Fatalf("Ana's pendientes = %+v", open)
	}
	mail := strconv.FormatInt(open[1].ID, 10)
	pv := map[string]string{"id": mail}

	// Highest priority first by default, lowest first on asking; the seguimiento is muy alta.
	desc := get(ana, "")
	if strings.Index(desc, "Seguimiento de ") > strings.Index(desc, "Mandarle mail a Sonepar") {
		t.Error("descending: the muy alta seguimiento should come before the baja pendiente")
	}
	asc := get(ana, "?sort=prioridad&dir=asc")
	if strings.Index(asc, "Seguimiento de ") < strings.Index(asc, "Mandarle mail a Sonepar") {
		t.Error("ascending: the baja pendiente should come first")
	}
	assertContains(t, desc, `aria-label="Prioridad de: Mandarle mail a Sonepar"`, `aria-label="Completar: Mandarle mail a Sonepar"`)

	// The priority select saves.
	if code := post(ana, "/pendientes/"+mail+"/prioridad", pv, f.d.Prioridad, url.Values{"prioridad": {"muy_alta"}}); code != http.StatusSeeOther {
		t.Fatalf("priority = %d", code)
	}
	if code := post(ana, "/pendientes/"+mail+"/prioridad", pv, f.d.Prioridad, url.Values{"prioridad": {"urgente"}}); code != http.StatusBadRequest {
		t.Errorf("unknown priority = %d", code)
	}

	// Beto, an admin, can neither see nor touch Ana's pendiente, whatever id he tries.
	if strings.Contains(get(beto, ""), "Sonepar") {
		t.Error("Beto sees Ana's pendiente")
	}
	for _, c := range []struct {
		action string
		h      http.HandlerFunc
		form   url.Values
	}{
		{"prioridad", f.d.Prioridad, url.Values{"prioridad": {"baja"}}},
		{"completar", f.d.Completar, nil},
		{"reabrir", f.d.Reabrir, nil},
	} {
		if code := post(beto, "/pendientes/"+mail+"/"+c.action, pv, c.h, c.form); code != http.StatusNotFound {
			t.Errorf("Beto's %s on Ana's pendiente = %d, want 404", c.action, code)
		}
		if code := post(beto, "/pendientes/x/"+c.action, map[string]string{"id": "x"}, c.h, c.form); code != http.StatusNotFound {
			t.Errorf("%s on a malformed id = %d, want 404", c.action, code)
		}
	}
	if open, _ := f.a.store.OpenPendientes(context.Background(), ana); open[1].Priority != "muy_alta" {
		t.Errorf("after Beto's tries, Ana's pendiente = %+v", open[1])
	}

	// Completing moves it to Completados, in green, where it can be reopened.
	if code := post(ana, "/pendientes/"+mail+"/completar", pv, f.d.Completar, nil); code != http.StatusSeeOther {
		t.Fatalf("complete = %d", code)
	}
	body = get(ana, "?hecho=completado")
	assertContains(t, body, `data-announce="Pendiente completado."`, `<ul class="completados-list">`, `aria-label="Reabrir: Mandarle mail a Sonepar"`)
	if strings.Contains(body, `aria-label="Completar: Mandarle mail a Sonepar"`) {
		t.Error("a completed pendiente is still on the list")
	}
	if strings.Contains(get(beto, ""), "Sonepar") {
		t.Error("Beto sees Ana's completed pendiente")
	}
	if code := post(ana, "/pendientes/"+mail+"/reabrir", pv, f.d.Reabrir, nil); code != http.StatusSeeOther {
		t.Fatalf("reopen = %d", code)
	}
	if body := get(ana, ""); !strings.Contains(body, `aria-label="Completar: Mandarle mail a Sonepar"`) {
		t.Error("a reopened pendiente should be back on the list")
	}
}

// A seguimiento leaves the list when it is attended, and shows in Completados with why.
func TestMisPendientesSeguimientoCompletes(t *testing.T) {
	f := newDashboardFixture(t)
	ana := createTestUser(t, f.a, "ana", "vendedor", "hunter2")
	emsa, _ := f.a.store.CreateCustomer(context.Background(), store.Customer{Name: "EMSA"})
	folio := f.prospecto(t, ana, emsa, mxDay(-7), 50, 1_000_00)
	project, _ := f.a.store.ProjectByFolio(context.Background(), folio)
	if err := f.a.store.AddQuoteComment(context.Background(), project.CurrentQuoteID, ana, "Llamé, quedó de responder."); err != nil {
		t.Fatal(err)
	}
	body := doForm(t, f.a, ana, f.d.MisPendientes, "GET", "/", nil, nil, false).Body.String()
	if strings.Contains(body, "prioridad prioridad-muy_alta") {
		t.Error("an attended seguimiento is still on the list")
	}
	assertContains(t, body, `<a href="/proyectos/`+folio+`">`+folio+`</a>`, "Completado con un comentario el ")
}

func TestEquipo(t *testing.T) {
	f := newDashboardFixture(t)
	ctx := context.Background()
	ana := createTestUser(t, f.a, "ana", "vendedor", "hunter2")
	beto := createTestUser(t, f.a, "beto", "vendedor", "hunter2")
	createTestUser(t, f.a, "carla", "vendedor", "hunter2") // nothing to show
	gerry := createTestUser(t, f.a, "gerry", "admin", "hunter2")
	emsa, _ := f.a.store.CreateCustomer(ctx, store.Customer{Name: "EMSA"})
	anas := f.prospecto(t, ana, emsa, mxDay(-7), 50, 1_000_00)    // 5 weekdays late
	betos := f.prospecto(t, beto, emsa, mxDay(-14), 75, 2_000_00) // 10 weekdays late
	if _, err := f.a.store.AddPendiente(ctx, ana, "Pendiente secreto de Ana", store.PriorityAlta); err != nil {
		t.Fatal(err)
	}
	equipo := func(user int64, query string) *http.Response {
		t.Helper()
		req := httptest.NewRequest("GET", "/dashboard/equipo"+query, nil)
		req.AddCookie(&http.Cookie{Name: sessionCookieName, Value: mustSessionToken(t, f.a, user)})
		rec := httptest.NewRecorder()
		f.a.RequireAuth(f.a.RequireAdmin(http.HandlerFunc(f.d.Equipo))).ServeHTTP(rec, req)
		return rec.Result()
	}
	read := func(res *http.Response) string {
		t.Helper()
		var b strings.Builder
		if _, err := io.Copy(&b, res.Body); err != nil {
			t.Fatal(err)
		}
		return b.String()
	}

	// Only admins.
	if res := equipo(ana, ""); res.StatusCode != http.StatusForbidden {
		t.Errorf("a vendedor gets %d, want 403", res.StatusCode)
	}
	if body := doForm(t, f.a, ana, f.d.MisPendientes, "GET", "/", nil, nil, false).Body.String(); strings.Contains(body, `href="/dashboard/equipo"`) {
		t.Error("a vendedor's menu links to Equipo")
	}
	if body := doForm(t, f.a, gerry, f.d.MisPendientes, "GET", "/", nil, nil, false).Body.String(); !strings.Contains(body, `<li><a href="/dashboard/equipo">Equipo</a></li>`) {
		t.Error("an admin's Dashboard menu lacks Equipo")
	}

	res := equipo(gerry, "")
	body := read(res)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("admin gets %d: %s", res.StatusCode, body)
	}
	assertContains(t, body, "<h1>Equipo</h1>", `<option value="mes" selected>Este mes</option>`, "Seguimiento por persona",
		`<th scope="row">ana</th>`, `<th scope="row">beto</th>`, "Proyectos vencidos hoy",
		`<a href="/proyectos/`+betos+`">`+betos+`</a>`, "10 días hábiles", "5 días hábiles", "$3,000.00",
		`<a href="/ajustes/notificaciones?tipo=seguimiento_vencido">Ver el historial de avisos</a>`, `<th scope="row">Equipo</th>`)
	overdue := body[strings.Index(body, "Proyectos vencidos hoy"):]
	if strings.Index(overdue, `href="/proyectos/`+betos+`"`) > strings.Index(overdue, `href="/proyectos/`+anas+`"`) {
		t.Error("the most days late should come first")
	}
	// Each person's Vencidos hoy opens the list of theirs (issue #70).
	people := body[:strings.Index(body, "Proyectos vencidos hoy")]
	assertContains(t, people, `<summary aria-label="Vencidos hoy de ana: 1">1</summary>`,
		`<li><a href="/proyectos/`+anas+`">`+anas+`</a> · EMSA · $1,000.00</li>`,
		`<li><a href="/proyectos/`+betos+`">`+betos+`</a> · EMSA · $2,000.00</li>`)
	anaRow := people[strings.Index(people, `<th scope="row">ana</th>`):]
	anaRow = anaRow[:strings.Index(anaRow, "</tr>")]
	if strings.Contains(anaRow, betos) {
		t.Error("Ana's Vencidos hoy lists Beto's proyecto")
	}
	for _, gone := range []string{`<th scope="row">carla</th>`, `<th scope="row">gerry</th>`, "Pendiente secreto"} {
		if strings.Contains(body, gone) {
			t.Errorf("Equipo shows %q", gone)
		}
	}

	// Probabilidad mínima Alta: Ana's Media proyecto drops out.
	body = read(equipo(gerry, "?prob=75"))
	assertContains(t, body, `<option value="75" selected>Alta 75% o más</option>`, `href="/proyectos/`+betos+`"`, "$2,000.00")
	if strings.Contains(body, `href="/proyectos/`+anas+`"`) {
		t.Error("prob=75 still lists a Media proyecto")
	}

	// Persona: only Beto's line and proyectos, with both still to choose from.
	body = read(equipo(gerry, "?f.persona.is=beto"))
	assertContains(t, body, `<th scope="row">beto</th>`, `value="ana"`, "Filtros activos en la tabla.")
	if strings.Contains(body, `<th scope="row">ana</th>`) || strings.Contains(body, `href="/proyectos/`+anas+`"`) {
		t.Error("the Persona filter still shows Ana")
	}

	// This week, and a range: the overdue ones are today's either way.
	body = read(equipo(gerry, "?periodo=semana"))
	assertContains(t, body, `<option value="semana" selected>Esta semana</option>`, `href="/proyectos/`+anas+`"`)
	from, to := mxDay(-30).Format("2006-01-02"), mxDay(0).Format("2006-01-02")
	body = read(equipo(gerry, "?periodo=rango&desde="+from+"&hasta="+to))
	assertContains(t, body, `<option value="rango" selected>Rango de fechas</option>`, `value="`+from+`"`)
	body = read(equipo(gerry, "?periodo=rango&desde="+to+"&hasta="+from))
	assertContains(t, body, "Para un rango, elige el día Desde y el día Hasta, el primero antes del segundo.",
		`<option value="mes" selected>Este mes</option>`)
}

func TestEquipoRange(t *testing.T) {
	now := time.Date(2026, 11, 12, 15, 0, 0, 0, time.UTC) // Thursday in Mexico City
	for _, c := range []struct{ periodo, desde, hasta, from, to string }{
		{"mes", "", "", "2026-11-01", "2026-11-30"},
		{"semana", "", "", "2026-11-09", "2026-11-15"},
		{"rango", "2026-10-01", "2026-10-15", "2026-10-01", "2026-10-15"},
	} {
		from, to, msg := equipoRange(c.periodo, c.desde, c.hasta, now)
		if from != c.from || to != c.to || msg != "" {
			t.Errorf("equipoRange(%s) = %s, %s, %q", c.periodo, from, to, msg)
		}
	}
	// Sunday belongs to the week that started on Monday.
	if from, to, _ := equipoRange("semana", "", "", time.Date(2026, 11, 15, 20, 0, 0, 0, time.UTC)); from != "2026-11-09" || to != "2026-11-15" {
		t.Errorf("Sunday's week = %s to %s", from, to)
	}
}

// #90: Completados is a box of its own with all of them, and each user hides or shows it
// for themselves, remembered.
func TestCompletadosToggle(t *testing.T) {
	f := newDashboardFixture(t)
	ctx := context.Background()
	ana := createTestUser(t, f.a, "ana", "vendedor", "hunter2")
	beto := createTestUser(t, f.a, "beto", "vendedor", "hunter2")
	get := func(user int64) string {
		return doForm(t, f.a, user, f.d.MisPendientes, "GET", "/", nil, nil, false).Body.String()
	}
	toggle := func(user int64, ocultar string) *httptest.ResponseRecorder {
		return doForm(t, f.a, user, f.d.Completados, "POST", "/pendientes/completados", nil, url.Values{"ocultar": {ocultar}}, false)
	}
	for i := 0; i < 7; i++ {
		id, err := f.a.store.AddPendiente(ctx, ana, "Pendiente "+strconv.Itoa(i), "media")
		if err != nil {
			t.Fatal(err)
		}
		// Long ago: Completados keeps them all, not only the last 30 days.
		if err := f.a.store.CompletePendiente(ctx, ana, id, time.Now().AddDate(0, -3, 0)); err != nil {
			t.Fatal(err)
		}
	}
	body := get(ana)
	assertContains(t, body, `data-max-items="5"`, "Ocultar pendientes completados", "Pendiente 0", "Pendiente 6")
	if rec := toggle(ana, "1"); rec.Code != http.StatusSeeOther {
		t.Fatalf("hide = %d", rec.Code)
	}
	body = get(ana)
	assertContains(t, body, "Mostrar pendientes completados (7)")
	if strings.Contains(body, "Pendiente 0") {
		t.Error("hidden Completados still lists them")
	}
	if !strings.Contains(get(beto), "Ocultar pendientes completados") {
		t.Error("Ana hiding hers hid Beto's")
	}
	if rec := toggle(ana, "0"); rec.Code != http.StatusSeeOther {
		t.Fatalf("show = %d", rec.Code)
	}
	assertContains(t, get(ana), "Ocultar pendientes completados", "Pendiente 6")
}

// A vendedor's Mis pendientes lists the cobros vencidos of their own proyectos (#100):
// from the day after the vencimiento, Alta the first week and Muy alta from day 8, never
// for Contado, never someone else's, and gone once paid in full.
func TestMisPendientesCobroVencido(t *testing.T) {
	f := newDashboardFixture(t)
	ctx := context.Background()
	s := f.a.store
	ana := createTestUser(t, f.a, "ana", "vendedor", "hunter2")
	beto := createTestUser(t, f.a, "beto", "vendedor", "hunter2")
	emsa, _ := s.CreateCustomer(ctx, store.Customer{Name: "EMSA"})
	// enCurso makes a proyecto of userID's en curso, invoiced invoicedAgo days back, on
	// credit days of credit (0: Contado), worth $1,160.00 with IVA.
	enCurso := func(userID int64, invoicedAgo, credit int) (folio string, projectID int64) {
		t.Helper()
		folio = f.prospecto(t, userID, emsa, mxDay(3), 50, 1_000_00)
		p, err := s.ProjectByFolio(ctx, folio)
		if err != nil || p == nil {
			t.Fatal(err)
		}
		if err := s.ReceiveOC(ctx, p.ID, userID, store.OC{Number: "OC-" + folio, Date: mxDay(-50).Format("2006-01-02")}, nil, ""); err != nil {
			t.Fatal(err)
		}
		if credit > 0 {
			if err := s.SetCreditTerms(ctx, p.ID, userID, credit); err != nil {
				t.Fatal(err)
			}
		}
		f.exec(t, `UPDATE projects SET invoice_ref = ?, invoice_date = ? WHERE id = ?`, "F-"+folio, mxDay(-invoicedAgo).Format("2006-01-02"), p.ID)
		return folio, p.ID
	}
	late10, late10ID := enCurso(ana, 40, 30)
	late3, _ := enCurso(ana, 33, 30)
	contado, _ := enCurso(ana, 40, 0)
	notDue, _ := enCurso(ana, 20, 30)
	betos, _ := enCurso(beto, 40, 30)

	get := func(user int64) string {
		t.Helper()
		rec := doForm(t, f.a, user, f.d.MisPendientes, "GET", "/", nil, nil, false)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET / = %d", rec.Code)
		}
		return rec.Body.String()
	}
	row := func(folio string) string {
		return `Cobro vencido · <a href="/proyectos/` + folio + `#cobro">` + folio + `</a> · EMSA`
	}
	body := get(ana)
	assertContains(t, body, row(late10), row(late3), "Saldo $1,160.00 MXN",
		"Venció el "+mxDay(-10).Format("02/01/2006"), "<td>10 días</td>", "<td>3 días</td>")
	for _, folio := range []string{contado, notDue, betos} {
		if strings.Contains(body, row(folio)) {
			t.Errorf("Ana sees %s's cobro", folio)
		}
	}
	// Muy alta (10 days late) sorts before Alta (3 days).
	if i, j := strings.Index(body, row(late10)), strings.Index(body, row(late3)); i > j {
		t.Error("the 10 days late cobro should come first")
	}
	if !strings.Contains(body[:strings.Index(body, row(late10))], `prioridad-muy_alta">Muy alta`) ||
		!strings.Contains(body[strings.Index(body, row(late10)):strings.Index(body, row(late3))], `prioridad-alta">Alta`) {
		t.Error("want Muy alta at 10 days and Alta at 3")
	}
	if !strings.Contains(get(beto), row(betos)) {
		t.Error("Beto doesn't see his own cobro vencido")
	}

	// A partial payment keeps it, with what is left; the rest takes it off.
	if err := s.RecordPayment(ctx, late10ID, ana, 160_00, mxDay(-1).Format("2006-01-02"), "03", nil); err != nil {
		t.Fatal(err)
	}
	assertContains(t, get(ana), row(late10), "Saldo $1,000.00 MXN")
	if err := s.RecordPayment(ctx, late10ID, ana, 1_000_00, mxDay(0).Format("2006-01-02"), "03", nil); err != nil {
		t.Fatal(err)
	}
	if body := get(ana); strings.Contains(body, row(late10)) || !strings.Contains(body, row(late3)) {
		t.Error("paid in full: its cobro should be gone, the other one kept")
	}
}

// An admin's Mis pendientes has one row per proyecto en curso with what it still needs
// (#100 A); a vendedor's doesn't, and a prospecto never has one.
func TestMisPendientesOperaciones(t *testing.T) {
	f := newDashboardFixture(t)
	ctx := context.Background()
	s := f.a.store
	ana := createTestUser(t, f.a, "ana", "vendedor", "hunter2")
	efs := createTestUser(t, f.a, "efs", "admin", "hunter2")
	emsa, _ := s.CreateCustomer(ctx, store.Customer{Name: "EMSA"})
	placed := f.prospecto(t, ana, emsa, mxDay(3), 50, 1_000_00)
	prospecto := f.prospecto(t, ana, emsa, mxDay(3), 50, 1_000_00)
	p, _ := s.ProjectByFolio(ctx, placed)
	if err := s.ReceiveOC(ctx, p.ID, efs, store.OC{Number: "4411", Date: mxDay(-2).Format("2006-01-02")}, nil, ""); err != nil {
		t.Fatal(err)
	}
	get := func(user int64) string {
		t.Helper()
		return doForm(t, f.a, user, f.d.MisPendientes, "GET", "/", nil, nil, false).Body.String()
	}
	body := get(efs)
	assertContains(t, body, `<a href="/proyectos/`+placed+`">`+placed+`</a> · EMSA`,
		`<a href="/proyectos/`+placed+`#oc-proveedor">Generar y confirmar la orden de compra al proveedor</a>`,
		`<a href="/proyectos/`+placed+`#facturacion">Timbrar la factura</a>`, "O.C. del "+mxDay(-2).Format("02/01/2006"))
	if strings.Contains(body, `<a href="/proyectos/`+prospecto+`">`) {
		t.Error("a prospecto has no operations row")
	}
	if strings.Contains(get(ana), "Generar y confirmar la orden de compra") {
		t.Error("a vendedor doesn't get operations rows")
	}
	// Invoiced: Timbrar goes, the cobro (contado) comes.
	if err := s.RecordInvoice(ctx, p.ID, efs, store.Document{Ref: "F-1", Date: mxDay(-1).Format("2006-01-02")}, "PUE", ""); err != nil {
		t.Fatal(err)
	}
	body = get(efs)
	if strings.Contains(body, "Timbrar la factura") || !strings.Contains(body, "Cobrar $1,160.00 MXN · de contado") {
		t.Error("after invoicing: want the cobro instead of Timbrar")
	}
}
