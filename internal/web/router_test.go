package web

import (
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	cladex "github.com/gerrygoo/cladex-web"
	"github.com/gerrygoo/cladex-web/internal/appenv"
	"github.com/gerrygoo/cladex-web/internal/guia"
)

// route mirrors one mux.Handle line in router.go. The point of the table is that it is
// maintained by hand: adding a route to NewMux without adding it here, or gating it
// differently than it is gated there, is what these tests are for. The handler tests
// elsewhere in this package wrap RequireAuth/RequireAdmin themselves, so they prove the
// middleware works — only these tests prove the router actually applies it.
type route struct {
	method    string
	path      string
	adminOnly bool
}

var appRoutes = []route{
	{"GET", "/", false},
	{"POST", "/pendientes", false},
	{"POST", "/pendientes/1/prioridad", false},
	{"POST", "/pendientes/1/completar", false},
	{"POST", "/pendientes/1/reabrir", false},
	{"GET", "/dashboard/equipo", true},
	{"GET", "/mi-cuenta", false},
	{"POST", "/mi-cuenta", false},
	{"POST", "/mi-cuenta/avisos", false},

	{"GET", "/productos", false},
	{"GET", "/productos/nuevo", false},
	{"POST", "/productos/nuevo", false},
	{"GET", "/productos/sat/clave", false},
	{"GET", "/productos/sat/claves", false},
	{"GET", "/productos/sat/unidades", false},
	{"GET", "/productos/1", false},
	{"POST", "/productos/1", true},
	{"POST", "/productos/1/eliminar", true},
	{"POST", "/productos/1/conversiones", true},
	{"POST", "/productos/1/conversiones/1/eliminar", true},
	{"POST", "/productos/1/materiales", true},
	{"POST", "/productos/1/materiales/1/eliminar", true},

	{"GET", "/clientes", false},
	{"GET", "/clientes/nuevo", false},
	{"POST", "/clientes/nuevo", false},
	{"GET", "/clientes/1", false},
	{"POST", "/clientes/1", false},
	{"POST", "/clientes/1/eliminar", true},

	{"GET", "/leads", false},
	{"GET", "/leads/nuevo", false},
	{"POST", "/leads", false},
	{"GET", "/leads/1", false},
	{"POST", "/leads/1", false},
	{"POST", "/leads/1/seguimiento", false},
	{"POST", "/leads/1/perdido", false},
	{"POST", "/leads/1/reabrir", false},
	{"POST", "/leads/1/cliente", false},
	{"POST", "/leads/1/cerrar", false},
	{"GET", "/listas-de-precios", false},
	{"GET", "/listas-de-precios/nueva", false},
	{"POST", "/listas-de-precios/nueva", false},
	{"GET", "/listas-de-precios/1/pdf/x.pdf", false},

	{"GET", "/proveedores", false},
	{"GET", "/proveedores/nuevo", true},
	{"POST", "/proveedores/nuevo", true},
	{"GET", "/proveedores/1", false},
	{"POST", "/proveedores/1", true},
	{"POST", "/proveedores/1/eliminar", true},
	{"POST", "/proveedores/1/inactivar", true},
	{"POST", "/proveedores/1/reactivar", true},
	{"POST", "/proveedores/1/revisar-efos", true},

	{"GET", "/cotizaciones", false},
	{"GET", "/cotizaciones/nueva", false},
	{"POST", "/cotizaciones/nueva", false},
	{"GET", "/cotizaciones/QA0001", false},
	{"POST", "/cotizaciones/QA0001/recalcular", false},
	{"GET", "/cotizaciones/QA0001/productos", false},
	{"POST", "/cotizaciones/QA0001/guardar", false},
	{"POST", "/cotizaciones/QA0001/emitir", false},
	{"POST", "/cotizaciones/QA0001/revisar", false},
	{"GET", "/proyectos", false},
	{"GET", "/proyectos/QA0001", false},
	{"POST", "/proyectos/QA0001/seguimiento", false},
	{"GET", "/pronostico", false},
	{"POST", "/proyectos/QA0001/comentarios", false},
	{"POST", "/proyectos/QA0001/nombre", false},
	{"POST", "/proyectos/QA0001/oc", false},
	{"POST", "/proyectos/QA0001/factura/manual", true},
	{"POST", "/facturas/1/cancelar-manual", true},
	{"POST", "/facturas/1/complemento-manual", true},
	{"POST", "/proyectos/QA0001/pagos", false},
	{"POST", "/proyectos/QA0001/condiciones", true}, // #92: admins only
	{"POST", "/proyectos/QA0001/pagos/1/eliminar", true},
	{"GET", "/proyectos/QA0001/archivos/1", false},
	{"POST", "/proyectos/QA0001/perder", false},
	{"POST", "/proyectos/QA0001/reabrir", false},
	{"POST", "/proyectos/QA0001/cancelar", true},
	{"POST", "/proyectos/QA0001/reactivar", true},
	{"POST", "/proyectos/QA0001/deshacer-oc", true},
	{"GET", "/cotizaciones/QA0001/pdf", false},
	{"GET", "/cotizaciones/QA0001/pdf/QA0001_Cliente.pdf", false},
	{"POST", "/cotizaciones/QL0001/proveedor", false},
	{"GET", "/cotizaciones/QL0001/proveedor/1", false},
	{"POST", "/cotizaciones/QL0001/proveedor/1/eliminar", false},
	{"POST", "/proyectos/QL0001/proveedor", false},
	{"GET", "/cuentas-por-pagar", true},
	{"GET", "/cuentas-por-cobrar", true},
	{"GET", "/flujo-de-efectivo", true},
	{"GET", "/gastos", false},
	{"POST", "/gastos", false},
	{"GET", "/gastos/1", false},
	{"GET", "/gastos/1/xml", false},
	{"POST", "/gastos/1/aprobar", false},
	{"POST", "/gastos/1/rechazar", false},
	{"POST", "/gastos/1/reembolso", false},
	{"POST", "/gastos/1/corregir", false},
	{"POST", "/gastos/1/eliminar", false},
	{"POST", "/gastos/intentos/1/subir", false},
	{"POST", "/gastos/intentos/1/cancelar", false},
	{"GET", "/flujo-de-efectivo/excel", true},
	{"POST", "/flujo-de-efectivo/saldo", true},
	{"POST", "/proyectos/QA0001/ordenes-de-compra/1/cuenta/condiciones", true},
	{"POST", "/proyectos/QA0001/ordenes-de-compra/1/cuenta/factura", true},
	{"POST", "/proyectos/QA0001/ordenes-de-compra/1/cuenta/factura/ignorar", true},
	{"POST", "/proyectos/QA0001/ordenes-de-compra/1/cuenta/factura/quitar", true},
	{"GET", "/proyectos/QA0001/ordenes-de-compra/1/cuenta/factura/xml", true},
	{"POST", "/proyectos/QA0001/ordenes-de-compra/1/cuenta/pagos", true},
	{"POST", "/proyectos/QA0001/ordenes-de-compra/1/cuenta/pagos/1/eliminar", true},
	{"GET", "/proyectos/QA0001/ordenes-de-compra/1/cuenta/pagos/1/comprobante", true},
	{"POST", "/proyectos/QA0001/ordenes-de-compra/1/cuenta/complementos", true},
	{"POST", "/proyectos/QA0001/ordenes-de-compra/1/cuenta/complementos/1/quitar", true},
	{"POST", "/proyectos/QA0001/ordenes-de-compra/1/cuenta/complementos/1/revisar", true},
	{"POST", "/proyectos/QA0001/ordenes-de-compra/1/cuenta/factura/revisar", true},
	{"GET", "/proyectos/QA0001/ordenes-de-compra/1/cuenta/complementos/1/xml", true},
	{"POST", "/proyectos/QA0001/ordenes-de-compra", false},
	{"GET", "/proyectos/QA0001/ordenes-de-compra/1", false},
	{"POST", "/proyectos/QA0001/ordenes-de-compra/1", false},
	{"POST", "/proyectos/QA0001/ordenes-de-compra/1/ver-pdf", false},
	{"GET", "/proyectos/QA0001/ordenes-de-compra/1/pdf", false},
	{"POST", "/proyectos/QA0001/ordenes-de-compra/1/eliminar", false},
	{"POST", "/proyectos/QA0001/ordenes-de-compra/1/confirmar", true},
	{"POST", "/proyectos/QA0001/ordenes-de-compra/1/revision", true},
	{"POST", "/proyectos/QA0001/ordenes-de-compra/1/proveedor-nuevo", true},
	{"POST", "/proyectos/QA0001/ordenes-de-compra/1/cancelar", true},
	{"POST", "/proyectos/QA0001/ordenes-de-compra/1/entregar", false},
	{"POST", "/proyectos/QA0001/ordenes-de-compra/1/comprobante-entrega", false},
	{"POST", "/proyectos/QA0001/ordenes-de-compra/1/deshacer-entrega", true},

	{"GET", "/usuarios", true},
	{"POST", "/usuarios/1/rol", true},
	{"POST", "/usuarios/1/gastos", true},
	{"POST", "/usuarios/1/deshabilitar", true},
	{"POST", "/usuarios/1/habilitar", true},

	{"GET", "/ajustes", true},
	{"POST", "/ajustes/margenes", true},
	{"POST", "/ajustes/margenes/1", true},
	{"POST", "/ajustes/margenes/1/predeterminado", true},
	{"POST", "/ajustes/margenes/1/retirar", true},
	{"POST", "/ajustes/margenes/1/restaurar", true},
	{"POST", "/ajustes/materiales", true},
	{"POST", "/ajustes/materiales/1", true},
	{"POST", "/ajustes/ordenes-de-compra", true},
	{"GET", "/ajustes/trabajos", true},
	{"POST", "/ajustes/trabajos/prueba", true},
	{"POST", "/ajustes/trabajos/1/reintentar", true},
	{"GET", "/ajustes/notificaciones", true},
	{"POST", "/ajustes/notificaciones/prueba", true},
	{"GET", "/ajustes/notificaciones/1", true},
	{"POST", "/ajustes/notificaciones/1/reintentar", true},
	{"POST", "/ajustes/notificaciones/1/cancelar", true},

	{"GET", "/unidades", true},
	{"POST", "/unidades", true},

	{"GET", "/familias", true},
	{"POST", "/familias", true},
	{"GET", "/familias/1", true},
	{"POST", "/familias/1", true},
	{"GET", "/tipos-de-cotizacion", true},
	{"POST", "/tipos-de-cotizacion", true},
	{"GET", "/tipos-de-cotizacion/nuevo", true},
	{"GET", "/tipos-de-cotizacion/1", true},
	{"POST", "/tipos-de-cotizacion/1", true},

	{"GET", "/documentos", false},
	{"GET", "/documentos/1", false},
	{"POST", "/documentos", true},
	{"POST", "/documentos/1/eliminar", true},
	{"POST", "/documentos/1/editar", true},
	{"POST", "/documentos/secciones/1/editar", true},
	{"POST", "/documentos/secciones/1/eliminar", true},
	{"POST", "/documentos/secciones/1/mover", true},

	{"GET", "/ayuda", false},
	{"GET", "/ayuda/cotizaciones", false},
}

func newTestMux(t *testing.T, a *Auth) http.Handler {
	t.Helper()
	staticFS, err := fs.Sub(cladex.StaticFS, "static")
	if err != nil {
		t.Fatalf("fs.Sub: %v", err)
	}
	guide, err := guia.New(os.DirFS("../../docs/guia"))
	if err != nil {
		t.Fatalf("guia.New: %v", err)
	}
	return NewMux(Build{SHA: "testsha"}, staticFS, guide, a.store, false, nil, nil, nil)
}

// TestRoutesRequireAuth walks every application route signed out. Every one of them must
// bounce to /login — a route accidentally registered without RequireAuth would answer
// instead, and that is the failure this catches.
func TestRoutesRequireAuth(t *testing.T) {
	a := newTestAuth(t)
	mux := newTestMux(t, a)

	for _, rt := range appRoutes {
		t.Run(rt.method+" "+rt.path, func(t *testing.T) {
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, httptest.NewRequest(rt.method, rt.path, nil))

			if rec.Code != http.StatusFound {
				t.Fatalf("status = %d, want 302 for a signed-out request", rec.Code)
			}
			if loc := rec.Header().Get("Location"); loc != "/login" {
				t.Fatalf("Location = %q, want /login", loc)
			}
		})
	}
}

// TestRoutesEnforceAdminGate walks every application route as a vendedor. The admin-only
// routes must 403; the rest must not — the table is asserted in both directions so that
// dropping RequireAdmin from a route and wrapping an ordinary route in it are both
// failures.
func TestRoutesEnforceAdminGate(t *testing.T) {
	a := newTestAuth(t)
	mux := newTestMux(t, a)
	vendedorID := createTestUser(t, a, "rodolfo", "vendedor", "hunter2")

	for _, rt := range appRoutes {
		t.Run(rt.method+" "+rt.path, func(t *testing.T) {
			req := withAuthCookie(t, a, vendedorID, httptest.NewRequest(rt.method, rt.path, nil))
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, req)

			// RequireAdmin's own 403, not a handler's (the gastos permission answers 403
			// with its own message, as a permission other than admin).
			gated := rec.Code == http.StatusForbidden && strings.TrimSpace(rec.Body.String()) == forbiddenMessage
			switch {
			case rt.adminOnly && !gated:
				t.Fatalf("status = %d, want RequireAdmin's 403: an admin-only route answered a vendedor", rec.Code)
			case !rt.adminOnly && gated:
				t.Fatalf("status = 403: a vendedor route is gated behind RequireAdmin")
			}
			// A signed-in vendedor must never be bounced back to the login page either —
			// that would mean the session did not survive the middleware chain.
			if loc := rec.Header().Get("Location"); loc == "/login" {
				t.Fatalf("redirected to /login with a valid vendedor session")
			}
		})
	}
}

// TestRoutesAdminReachesAdminRoutes is the positive half: an admin gets past the gate.
// Statuses beyond "not 403" are the individual handler tests' business.
func TestRoutesAdminReachesAdminRoutes(t *testing.T) {
	a := newTestAuth(t)
	mux := newTestMux(t, a)
	adminID := createTestUser(t, a, "ana", "admin", "hunter2")

	for _, rt := range appRoutes {
		if !rt.adminOnly {
			continue
		}
		t.Run(rt.method+" "+rt.path, func(t *testing.T) {
			req := withAuthCookie(t, a, adminID, httptest.NewRequest(rt.method, rt.path, nil))
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, req)

			if rec.Code == http.StatusForbidden {
				t.Fatalf("status = 403 for an admin")
			}
		})
	}
}

// The banner belongs to the mux that was built for staging, not to the process: a
// production mux built alongside it shows none.
func TestEnvironmentBannerIsPerMux(t *testing.T) {
	a := newTestAuth(t)
	staging, err := appenv.Parse("staging")
	if err != nil {
		t.Fatal(err)
	}
	staticFS, _ := fs.Sub(cladex.StaticFS, "static")
	guide, err := guia.New(os.DirFS("../../docs/guia"))
	if err != nil {
		t.Fatal(err)
	}
	stagingMux := NewMux(Build{Env: staging}, staticFS, guide, a.store, false, nil, nil, nil)
	prodMux := newTestMux(t, a)

	page := func(h http.Handler) string {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest("GET", "/login", nil))
		return rec.Body.String()
	}
	if !strings.Contains(page(stagingMux), "env-banner") {
		t.Error("staging login page has no environment banner")
	}
	if strings.Contains(page(prodMux), "env-banner") {
		t.Error("production login page shows an environment banner")
	}
}

// No page may be framed, including the login page and responses RequireAuth redirects.
func TestPagesRefuseFraming(t *testing.T) {
	a := newTestAuth(t)
	mux := newTestMux(t, a)

	for _, path := range []string{"/login", "/cotizaciones"} {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest("GET", path, nil))
		if rec.Header().Get("X-Frame-Options") != "DENY" || rec.Header().Get("Content-Security-Policy") != "frame-ancestors 'none'" {
			t.Errorf("%s headers = %v, want framing refused", path, rec.Header())
		}
	}
}

// TestPublicRoutes pins the routes that are deliberately outside RequireAuth. /healthz in
// particular is hit by the NAS deploy check, which has no session.
func TestPublicRoutes(t *testing.T) {
	a := newTestAuth(t)
	mux := newTestMux(t, a)

	for _, path := range []string{"/healthz", "/login"} {
		t.Run(path, func(t *testing.T) {
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, httptest.NewRequest("GET", path, nil))
			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d, want 200 without a session", rec.Code)
			}
		})
	}
}
