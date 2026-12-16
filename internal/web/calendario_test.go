package web

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"
)

// /dias-inhabiles (#100 C): admins only; the year's official days, adding one with its
// motivo, taking one off, and the refusals on the right form.
func TestCalendarioPage(t *testing.T) {
	a := newTestAuth(t)
	mux := newTestMux(t, a)
	ctx := context.Background()
	admin := createNamedUser(t, a, "efs", "Emilio", "admin")
	vendedor := createNamedUser(t, a, "ana", "Ana", "vendedor")

	if rec := muxDo(t, a, mux, vendedor, "GET", "/dias-inhabiles", nil); rec.Code != http.StatusForbidden && rec.Code != http.StatusNotFound {
		t.Errorf("vendedor GET = %d", rec.Code)
	}
	if rec := muxDo(t, a, mux, vendedor, "POST", "/dias-inhabiles", url.Values{"fecha": {"2027-01-29"}, "inhabil": {"1"}, "motivo": {"x"}}); rec.Code != http.StatusForbidden && rec.Code != http.StatusNotFound {
		t.Errorf("vendedor POST = %d", rec.Code)
	}

	body := muxDo(t, a, mux, admin, "GET", "/dias-inhabiles?anio=2027", nil).Body.String()
	assertContains(t, body, "<h1>Días inhábiles 2027</h1>", "lunes 01/02/2027", "Día de la Constitución", "lunes 15/03/2027",
		"lunes 15/11/2027", `href="/dias-inhabiles?anio=2026"`, `href="/dias-inhabiles?anio=2028"`, "Agregar día inhábil")
	if strings.Contains(body, "01/05/2027") { // 1 de mayo 2027 is a Saturday
		t.Error("a holiday on a weekend shouldn't be listed")
	}
	if body := muxDo(t, a, mux, admin, "GET", "/dias-inhabiles", nil).Body.String(); !strings.Contains(body, "<h1>Días inhábiles "+time.Now().Format("2006")) {
		t.Error("without ?anio it should open this year")
	}

	// Adding: a motivo is required; a weekend is refused.
	rec := muxDo(t, a, mux, admin, "POST", "/dias-inhabiles", url.Values{"fecha": {"2027-01-29"}, "inhabil": {"1"}, "motivo": {" "}})
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "Escribe el motivo") || !strings.Contains(rec.Body.String(), `value="2027-01-29"`) {
		t.Errorf("no motivo = %d", rec.Code)
	}
	if rec := muxDo(t, a, mux, admin, "POST", "/dias-inhabiles", url.Values{"fecha": {"2027-01-30"}, "inhabil": {"1"}, "motivo": {"Puente"}}); !strings.Contains(rec.Body.String(), "sábado o domingo") {
		t.Errorf("weekend = %d", rec.Code)
	}
	rec = muxDo(t, a, mux, admin, "POST", "/dias-inhabiles", url.Values{"fecha": {"2027-01-29"}, "inhabil": {"1"}, "motivo": {"Puente de fin de mes"}})
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/dias-inhabiles?anio=2027&hecho=agregado" {
		t.Fatalf("add = %d → %q", rec.Code, rec.Header().Get("Location"))
	}
	assertContains(t, muxDo(t, a, mux, admin, "GET", "/dias-inhabiles?anio=2027&hecho=agregado", nil).Body.String(),
		"Día inhábil agregado.", "viernes 29/01/2027", "Puente de fin de mes", "(Emilio)")
	cal, err := a.store.LoadCalendar(ctx, 2027, 2027)
	if err != nil || cal.IsWorkday(time.Date(2027, 1, 29, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("29/01/2027 should be inhábil: %v", err)
	}

	// Taking an official day off needs a motivo too, shown on its row.
	rec = muxDo(t, a, mux, admin, "POST", "/dias-inhabiles", url.Values{"fecha": {"2027-02-01"}, "inhabil": {"0"}, "motivo": {""}, "anio": {"2027"}})
	if rec.Code != http.StatusUnprocessableEntity || strings.Count(rec.Body.String(), `aria-invalid="true"`) != 1 {
		t.Errorf("take off without motivo = %d", rec.Code)
	}
	if rec := muxDo(t, a, mux, admin, "POST", "/dias-inhabiles", url.Values{"fecha": {"2027-02-01"}, "inhabil": {"0"}, "motivo": {"Se trabaja"}}); rec.Code != http.StatusSeeOther {
		t.Fatalf("take off = %d", rec.Code)
	}
	body = muxDo(t, a, mux, admin, "GET", "/dias-inhabiles?anio=2027", nil).Body.String()
	assertContains(t, body, "Se trabaja", "Hacer inhábil")
}
