package web

import (
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"time"

	"github.com/gerrygoo/cladex-web/internal/appenv"
	"github.com/gerrygoo/cladex-web/internal/facturacion"
	"github.com/gerrygoo/cladex-web/internal/facturoporti"
	"github.com/gerrygoo/cladex-web/internal/guia"
	"github.com/gerrygoo/cladex-web/internal/jobs"
	"github.com/gerrygoo/cladex-web/internal/notify"
	"github.com/gerrygoo/cladex-web/internal/store"
	"github.com/gerrygoo/cladex-web/internal/views"
)

// Build identifies the running binary and instance: the commit it was built from and
// when (a zero Time means a local dev build), which instance it is (production, staging,
// development; see internal/appenv), and whether facturación is set up.
type Build struct {
	SHA         string
	Time        time.Time
	Env         appenv.Env
	Facturacion facturoporti.Status
	// Notificaciones is which notification channels are on (internal/notify).
	Notificaciones notify.Status
}

// NewMux builds the application router. build.SHA is surfaced on /healthz; the home
// page shows build.Time instead. cookieSecure
// controls the session cookie's Secure flag — true in production (behind the
// TLS-terminating proxy), false for local plain-HTTP dev. logger receives the access
// log; pass nil to discard it, as the handler tests do. guide is the pre-rendered
// user guide served under /ayuda.
//
// fact is facturación (internal/facturacion); nil builds one that is off, as when the
// Facturoporti secrets aren't installed. runner is the background job runner the server
// runs; nil builds one that nothing runs, so queued jobs just wait, as in the handler tests.
func NewMux(build Build, staticFS fs.FS, guide *guia.Guide, db *store.Store, cookieSecure bool, logger *slog.Logger, fact *facturacion.Service, runner *jobs.Runner) http.Handler {
	if logger == nil {
		logger = slog.New(slog.DiscardHandler)
	}
	if fact == nil {
		fact = facturacion.New(db, nil, build.Facturacion)
	}
	if runner == nil {
		runner = jobs.New(db, logger)
	}
	mux := http.NewServeMux()
	auth := NewAuth(db, cookieSecure)
	products := NewProducts(db)
	customers := NewCustomers(db)
	suppliers := NewSuppliers(db)
	suppliers.fact = fact
	quotes := NewQuotes(db, logger)
	quotes.watermark = build.Env.Watermark()
	projects := NewProjects(db)
	projects.fact = fact
	purchaseOrders := NewPurchaseOrders(db)
	payables := NewPayables(db, fact)
	purchaseOrders.watermark = build.Env.Watermark()
	facturas := NewFacturas(db, fact, logger)
	users := NewUsers(db)
	gastos := NewGastos(db, fact)
	settings := NewSettings(db)
	settings.facturacion = build.Facturacion
	settings.notificaciones = build.Notificaciones
	units := NewUnits(db)
	calendario := NewCalendario(db)
	familias := NewFamilias(db)
	tipos := NewTipos(db)
	leads := NewLeads(db)
	priceLists := NewPriceLists(quotes)
	documentos := NewDocumentos(db)
	help := NewHelp(guide)
	trabajos := NewTrabajos(db, runner)
	notificaciones := NewNotificaciones(db, runner, build.Notificaciones)
	dashboard := NewDashboard(db, build)

	static, err := newStaticHandler(staticFS)
	if err != nil {
		panic("static assets: " + err.Error())
	}
	mux.Handle("GET /static/", http.StripPrefix("/static/", static))

	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		fmt.Fprintf(w, "ok %s", build.SHA)
	})

	// Every route outside these two wrappers is public on purpose (see TestPublicRoutes).
	authed := func(h http.HandlerFunc) http.Handler { return auth.RequireAuth(h) }
	admin := func(h http.HandlerFunc) http.Handler { return auth.RequireAuth(auth.RequireAdmin(h)) }

	mux.HandleFunc("GET /login", auth.LoginPage)
	mux.HandleFunc("POST /login", auth.LoginSubmit)
	mux.HandleFunc("POST /logout", auth.Logout)
	mux.Handle("GET /mi-cuenta", authed(auth.MiCuentaPage))
	mux.Handle("POST /mi-cuenta", authed(auth.MiCuentaSubmit))
	mux.Handle("POST /mi-cuenta/avisos", authed(auth.MiCuentaAvisos))

	// A vendedor may add products but not change them once created, conversions and
	// materials included since they change the price, nor delete a customer (issue #41).
	mux.Handle("GET /productos", authed(products.List))
	mux.Handle("GET /productos/nuevo", authed(products.NewPage))
	mux.Handle("POST /productos/nuevo", authed(products.Create))
	// The product form's SAT code lookups (issue #62); a vendedor fills them in when adding one.
	mux.Handle("GET /productos/sat/clave", authed(products.SATClave))
	mux.Handle("GET /productos/sat/claves", authed(products.SATClaves))
	mux.Handle("GET /productos/sat/unidades", authed(products.SATUnidades))
	mux.Handle("GET /productos/{id}", authed(products.EditPage))
	mux.Handle("POST /productos/{id}", admin(products.Update))
	mux.Handle("POST /productos/{id}/eliminar", admin(products.Delete))
	mux.Handle("POST /productos/{id}/conversiones", admin(products.CreateConversion))
	mux.Handle("POST /productos/{id}/conversiones/{cid}/eliminar", admin(products.DeleteConversion))
	mux.Handle("POST /productos/{id}/materiales", admin(products.AddMaterial))
	mux.Handle("POST /productos/{id}/materiales/{mid}/eliminar", admin(products.DeleteMaterial))

	mux.Handle("GET /clientes", authed(customers.List))
	mux.Handle("GET /clientes/nuevo", authed(customers.NewPage))
	mux.Handle("POST /clientes/nuevo", authed(customers.Create))
	mux.Handle("GET /clientes/{id}", authed(customers.EditPage))
	mux.Handle("POST /clientes/{id}", authed(customers.Update))
	mux.Handle("POST /clientes/{id}/eliminar", admin(customers.Delete))

	// Proveedores (issue #64): a vendedor only looks them up.
	mux.Handle("GET /proveedores", authed(suppliers.List))
	mux.Handle("GET /proveedores/nuevo", admin(suppliers.NewPage))
	mux.Handle("POST /proveedores/nuevo", admin(suppliers.Create))
	mux.Handle("GET /proveedores/{id}", authed(suppliers.Page))
	mux.Handle("POST /proveedores/{id}", admin(suppliers.Update))
	mux.Handle("POST /proveedores/{id}/eliminar", admin(suppliers.Delete))
	mux.Handle("POST /proveedores/{id}/inactivar", admin(suppliers.SetInactive(true)))
	mux.Handle("POST /proveedores/{id}/reactivar", admin(suppliers.SetInactive(false)))
	mux.Handle("POST /proveedores/{id}/revisar-efos", admin(suppliers.RevisarEFOS))

	mux.Handle("GET /cotizaciones", authed(quotes.List))
	mux.Handle("GET /cotizaciones/nueva", authed(quotes.NewPage))
	mux.Handle("POST /cotizaciones/nueva", authed(quotes.Create))
	mux.Handle("GET /cotizaciones/{folio}", authed(quotes.Builder))
	mux.Handle("POST /cotizaciones/{folio}/recalcular", authed(quotes.Recalcular))
	mux.Handle("GET /cotizaciones/{folio}/productos", authed(quotes.BuscarProductos))
	mux.Handle("POST /cotizaciones/{folio}/guardar", authed(quotes.Guardar))
	mux.Handle("POST /cotizaciones/{folio}/emitir", authed(quotes.Emitir))
	mux.Handle("POST /cotizaciones/{folio}/revisar", authed(quotes.Revisar))
	mux.Handle("GET /cotizaciones/{folio}/duplicar", authed(quotes.DuplicarPage))
	mux.Handle("POST /cotizaciones/{folio}/duplicar", authed(quotes.Duplicar))
	mux.Handle("GET /cotizaciones/{folio}/pdf", authed(quotes.PDF))
	mux.Handle("GET /cotizaciones/{folio}/pdf/{name}", authed(quotes.PDF))
	mux.Handle("POST /cotizaciones/{folio}/reasignar", admin(quotes.Reasignar))
	mux.Handle("POST /cotizaciones/{folio}/eliminar", admin(quotes.Eliminar))
	mux.Handle("POST /cotizaciones/{folio}/eliminar-revision", authed(quotes.EliminarRevision))
	mux.Handle("POST /cotizaciones/{folio}/proveedor", authed(quotes.Proveedor))
	mux.Handle("GET /cotizaciones/{folio}/proveedor/{id}", authed(quotes.ProveedorArchivo))
	mux.Handle("POST /cotizaciones/{folio}/proveedor/{id}/eliminar", authed(quotes.ProveedorEliminar))

	mux.Handle("GET /proyectos", authed(projects.List))
	mux.Handle("GET /listas-de-precios", authed(priceLists.List))
	mux.Handle("GET /listas-de-precios/nueva", authed(priceLists.NewPage))
	mux.Handle("POST /listas-de-precios/nueva", authed(priceLists.Build))
	mux.Handle("GET /listas-de-precios/{id}/pdf/{name}", authed(priceLists.PDF))
	mux.Handle("GET /leads", authed(leads.List))
	mux.Handle("GET /leads/nuevo", authed(leads.NewPage))
	mux.Handle("POST /leads", authed(leads.Create))
	mux.Handle("GET /leads/{id}", authed(leads.Page))
	mux.Handle("POST /leads/{id}", authed(leads.Update))
	mux.Handle("POST /leads/{id}/seguimiento", authed(leads.Seguimiento))
	mux.Handle("POST /leads/{id}/perdido", authed(leads.Perdido))
	mux.Handle("POST /leads/{id}/reabrir", authed(leads.Reabrir))
	mux.Handle("POST /leads/{id}/cliente", authed(leads.Cliente))
	mux.Handle("POST /leads/{id}/cerrar", authed(leads.Cerrar))
	mux.Handle("GET /proyectos/{folio}", authed(projects.Page))
	mux.Handle("POST /proyectos/{folio}/seguimiento", authed(projects.Seguimiento))
	mux.Handle("GET /pronostico", authed(projects.Pronostico))
	mux.Handle("POST /proyectos/{folio}/comentarios", authed(projects.Comentar))
	mux.Handle("POST /proyectos/{folio}/nombre", authed(projects.Nombre))
	mux.Handle("POST /proyectos/{folio}/oc", authed(projects.OC))
	mux.Handle("POST /proyectos/{folio}/pagos", authed(projects.Pagos))
	mux.Handle("POST /proyectos/{folio}/condiciones", admin(projects.Condiciones))
	mux.Handle("POST /proyectos/{folio}/lista-negra/descartar", admin(dashboard.DescartarListaNegra))
	mux.Handle("POST /proyectos/{folio}/pagos/{id}/eliminar", admin(projects.EliminarPago))
	mux.Handle("POST /proyectos/{folio}/pagos/{id}/complemento", admin(facturas.Complemento))
	mux.Handle("GET /proyectos/{folio}/archivos/{id}", authed(projects.Archivo))
	mux.Handle("POST /proyectos/{folio}/proveedor", authed(projects.Proveedor))
	mux.Handle("POST /proyectos/{folio}/reasignar", admin(projects.Reasignar))
	mux.Handle("POST /proyectos/{folio}/eliminar", admin(projects.Eliminar))
	mux.Handle("POST /proyectos/{folio}/perder", authed(projects.Perder))
	mux.Handle("POST /proyectos/{folio}/reabrir", authed(projects.Reabrir))
	mux.Handle("POST /proyectos/{folio}/cancelar", admin(projects.Cancelar))
	mux.Handle("POST /proyectos/{folio}/reactivar", admin(projects.Reactivar))
	mux.Handle("POST /proyectos/{folio}/deshacer-oc", admin(projects.DeshacerOC))

	// Órdenes de compra a proveedor (issue #65): the proyecto's vendedor or an admin
	// generates and edits a borrador (checked in the handlers); only an admin confirms one,
	// opens a revision, or adds a supplier from it.
	mux.Handle("POST /proyectos/{folio}/ordenes-de-compra", authed(purchaseOrders.Generar))
	mux.Handle("GET /proyectos/{folio}/ordenes-de-compra/{id}", authed(purchaseOrders.Page))
	mux.Handle("POST /proyectos/{folio}/ordenes-de-compra/{id}", authed(purchaseOrders.Guardar))
	mux.Handle("POST /proyectos/{folio}/ordenes-de-compra/{id}/ver-pdf", authed(purchaseOrders.VerPDF))
	mux.Handle("GET /proyectos/{folio}/ordenes-de-compra/{id}/pdf", authed(purchaseOrders.PDF))
	mux.Handle("POST /proyectos/{folio}/ordenes-de-compra/{id}/eliminar", authed(purchaseOrders.Eliminar))
	mux.Handle("POST /proyectos/{folio}/ordenes-de-compra/{id}/confirmar", admin(purchaseOrders.Confirmar))
	mux.Handle("POST /proyectos/{folio}/ordenes-de-compra/{id}/revision", admin(purchaseOrders.Revision))
	mux.Handle("POST /proyectos/{folio}/ordenes-de-compra/{id}/proveedor-nuevo", admin(purchaseOrders.ProveedorNuevo))
	mux.Handle("POST /proyectos/{folio}/ordenes-de-compra/{id}/cancelar", admin(purchaseOrders.Cancelar))
	mux.Handle("POST /proyectos/{folio}/ordenes-de-compra/{id}/tiempo-de-entrega", admin(purchaseOrders.TiempoEntrega))
	mux.Handle("POST /proyectos/{folio}/ordenes-de-compra/{id}/entregar", authed(purchaseOrders.Entregar))
	mux.Handle("POST /proyectos/{folio}/ordenes-de-compra/{id}/comprobante-entrega", authed(purchaseOrders.ComprobanteEntrega))
	mux.Handle("POST /proyectos/{folio}/ordenes-de-compra/{id}/deshacer-entrega", admin(purchaseOrders.DeshacerEntrega))

	// Cuentas por pagar (#94): only admins see and record them.
	mux.Handle("GET /cuentas-por-pagar", admin(payables.List))
	mux.Handle("GET /cuentas-por-cobrar", admin(facturas.CuentasPorCobrar))
	// Gastos de operación (#96): every user uploads them and sees everyone's.
	mux.Handle("GET /gastos", authed(gastos.List))
	mux.Handle("POST /gastos", authed(gastos.Subir))
	mux.Handle("GET /gastos/{id}", authed(gastos.Ver))
	mux.Handle("GET /gastos/{id}/{tipo}", authed(gastos.Archivo))
	mux.Handle("POST /gastos/{id}/aprobar", authed(gastos.Aprobar))
	mux.Handle("POST /gastos/{id}/rechazar", authed(gastos.Rechazar))
	mux.Handle("POST /gastos/{id}/reembolso", authed(gastos.Reembolsar))
	mux.Handle("POST /gastos/{id}/corregir", authed(gastos.Corregir))
	mux.Handle("POST /gastos/{id}/eliminar", authed(gastos.Eliminar))
	mux.Handle("POST /gastos/intentos/{id}/subir", authed(gastos.SubirIntento))
	mux.Handle("POST /gastos/intentos/{id}/cancelar", authed(gastos.CancelarIntento))
	// Flujo de efectivo (#95): both cuentas in one list, admins only.
	mux.Handle("GET /flujo-de-efectivo", admin(facturas.FlujoDeEfectivo))
	mux.Handle("GET /flujo-de-efectivo/excel", admin(facturas.FlujoDeEfectivoExcel))
	mux.Handle("POST /flujo-de-efectivo/saldo", admin(facturas.SaldoEnBancos))
	mux.Handle("POST /proyectos/{folio}/ordenes-de-compra/{id}/cuenta/condiciones", admin(payables.Condiciones))
	mux.Handle("POST /proyectos/{folio}/ordenes-de-compra/{id}/cuenta/factura", admin(payables.Factura))
	mux.Handle("POST /proyectos/{folio}/ordenes-de-compra/{id}/cuenta/factura/ignorar", admin(payables.Ignorar))
	mux.Handle("POST /proyectos/{folio}/ordenes-de-compra/{id}/cuenta/factura/quitar", admin(payables.Quitar))
	mux.Handle("GET /proyectos/{folio}/ordenes-de-compra/{id}/cuenta/factura/{tipo}", admin(payables.Archivo))
	mux.Handle("POST /proyectos/{folio}/ordenes-de-compra/{id}/cuenta/pagos", admin(payables.Pagos))
	mux.Handle("POST /proyectos/{folio}/ordenes-de-compra/{id}/cuenta/pagos/{pago}/eliminar", admin(payables.EliminarPago))
	mux.Handle("GET /proyectos/{folio}/ordenes-de-compra/{id}/cuenta/pagos/{pago}/comprobante", admin(payables.Archivo))
	mux.Handle("POST /proyectos/{folio}/ordenes-de-compra/{id}/cuenta/complementos", admin(payables.Complemento))
	mux.Handle("POST /proyectos/{folio}/ordenes-de-compra/{id}/cuenta/complementos/{comp}/quitar", admin(payables.QuitarComplemento))
	mux.Handle("POST /proyectos/{folio}/ordenes-de-compra/{id}/cuenta/complementos/{comp}/revisar", admin(payables.RevisarComplemento))
	mux.Handle("POST /proyectos/{folio}/ordenes-de-compra/{id}/cuenta/factura/revisar", admin(payables.RevisarFactura))
	mux.Handle("GET /proyectos/{folio}/ordenes-de-compra/{id}/cuenta/complementos/{comp}/{tipo}", admin(payables.Archivo))

	mux.Handle("GET /facturas", authed(facturas.List))
	mux.Handle("GET /facturas/{id}", authed(facturas.Page))
	mux.Handle("GET /facturas/{id}/xml", authed(facturas.XML))
	mux.Handle("GET /facturas/{id}/pdf", authed(facturas.PDF))
	mux.Handle("POST /proyectos/{folio}/factura/nueva", admin(facturas.Crear))
	mux.Handle("POST /proyectos/{folio}/factura/manual", admin(facturas.Manual))
	mux.Handle("POST /facturas/{id}/cancelar-manual", admin(facturas.CancelarManual))
	mux.Handle("POST /facturas/{id}/complemento-manual", admin(facturas.ComplementoManual))
	mux.Handle("POST /facturas/{id}", admin(facturas.Guardar))
	mux.Handle("POST /facturas/{id}/validar", admin(facturas.Validar))
	mux.Handle("POST /facturas/{id}/ver-pdf", admin(facturas.VerPDF))
	mux.Handle("POST /facturas/{id}/editar", admin(facturas.Editar))
	mux.Handle("POST /facturas/{id}/timbrar", admin(facturas.Timbrar))
	mux.Handle("POST /facturas/{id}/cancelar", admin(facturas.Cancelar))
	mux.Handle("POST /facturas/{id}/consultar", admin(facturas.Consultar))
	mux.Handle("POST /facturas/{id}/sustituir", admin(facturas.Sustituir))

	mux.Handle("GET /documentos", authed(documentos.List))
	mux.Handle("GET /documentos/{id}", authed(documentos.Archivo))
	mux.Handle("POST /documentos", admin(documentos.Subir))
	mux.Handle("POST /documentos/{id}/eliminar", admin(documentos.Eliminar))
	mux.Handle("POST /documentos/{id}/editar", admin(documentos.Editar))
	mux.Handle("POST /documentos/secciones/{id}/editar", admin(documentos.RenombrarSeccion))
	mux.Handle("POST /documentos/secciones/{id}/eliminar", admin(documentos.EliminarSeccion))
	mux.Handle("POST /documentos/secciones/{id}/mover", admin(documentos.MoverSeccion))

	mux.Handle("GET /usuarios", admin(users.List))
	mux.Handle("POST /usuarios/{id}/rol", admin(users.SetRole))
	mux.Handle("POST /usuarios/{id}/gastos", admin(users.SetApprovesExpenses))
	mux.Handle("POST /usuarios/{id}/deshabilitar", admin(users.SetDisabled(true)))
	mux.Handle("POST /usuarios/{id}/habilitar", admin(users.SetDisabled(false)))

	mux.Handle("GET /ajustes", admin(settings.Page))
	mux.Handle("POST /ajustes/margenes", admin(settings.CreateMargen))
	mux.Handle("POST /ajustes/margenes/{id}", admin(settings.UpdateMargen))
	mux.Handle("POST /ajustes/margenes/{id}/predeterminado", admin(settings.PredeterminarMargen))
	mux.Handle("POST /ajustes/margenes/{id}/retirar", admin(settings.RetirarMargen))
	mux.Handle("POST /ajustes/margenes/{id}/restaurar", admin(settings.RestaurarMargen))
	mux.Handle("POST /ajustes/margenes/{id}/eliminar", admin(settings.EliminarMargen))
	mux.Handle("POST /ajustes/margenes/tipo/{id}/propios", admin(settings.MargenesPropios))
	mux.Handle("POST /ajustes/emisor", admin(settings.Emisor))
	mux.Handle("POST /ajustes/ordenes-de-compra", admin(settings.POBilling))
	mux.Handle("POST /ajustes/materiales", admin(settings.CreateMaterial))
	mux.Handle("POST /ajustes/materiales/{id}", admin(settings.UpdateMaterial))
	mux.Handle("GET /ajustes/trabajos", admin(trabajos.Page))
	mux.Handle("POST /ajustes/trabajos/prueba", admin(trabajos.Prueba))
	mux.Handle("POST /ajustes/trabajos/{id}/reintentar", admin(trabajos.Reintentar))
	mux.Handle("GET /ajustes/notificaciones", admin(notificaciones.List))
	mux.Handle("POST /ajustes/notificaciones/prueba", admin(notificaciones.Prueba))
	mux.Handle("GET /ajustes/notificaciones/{id}", admin(notificaciones.Page))
	mux.Handle("POST /ajustes/notificaciones/{id}/reintentar", admin(notificaciones.Reintentar))
	mux.Handle("POST /ajustes/notificaciones/{id}/cancelar", admin(notificaciones.Cancelar))

	mux.Handle("GET /dias-inhabiles", admin(calendario.Page))
	mux.Handle("POST /dias-inhabiles", admin(calendario.Cambiar))
	mux.Handle("GET /unidades", admin(units.List))
	mux.Handle("POST /unidades", admin(units.Create))
	mux.Handle("POST /unidades/{id}/sat", admin(units.SetSAT))

	mux.Handle("GET /familias", admin(familias.List))
	mux.Handle("POST /familias", admin(familias.Create))
	mux.Handle("GET /familias/{id}", admin(familias.EditPage))
	mux.Handle("POST /familias/{id}", admin(familias.Update))
	mux.Handle("GET /tipos-de-cotizacion", admin(tipos.List))
	mux.Handle("POST /tipos-de-cotizacion", admin(tipos.Create))
	mux.Handle("GET /tipos-de-cotizacion/nuevo", admin(tipos.NewPage))
	mux.Handle("GET /tipos-de-cotizacion/{id}", admin(tipos.EditPage))
	mux.Handle("POST /tipos-de-cotizacion/{id}", admin(tipos.Update))

	mux.Handle("GET /ayuda", authed(help.Page))
	mux.Handle("GET /ayuda/{pagina}", authed(help.Page))

	// The Dashboard tab (docs/planning/dashboard.md): Mis pendientes is the home page.
	mux.Handle("GET /{$}", authed(dashboard.MisPendientes))
	mux.Handle("POST /pendientes", authed(dashboard.AgregarPendiente))
	mux.Handle("POST /pendientes/completados", authed(dashboard.Completados))
	mux.Handle("POST /pendientes/{id}/prioridad", authed(dashboard.Prioridad))
	mux.Handle("POST /pendientes/{id}/completar", authed(dashboard.Completar))
	mux.Handle("POST /pendientes/{id}/reabrir", authed(dashboard.Reabrir))
	mux.Handle("GET /dashboard/equipo", admin(dashboard.Equipo))

	// Outermost first: the access log has to see the status the CSRF check produces, and
	// its panic recovery has to cover everything below it.
	csrf := http.NewCrossOriginProtection()
	banner := build.Env.Banner()
	withBanner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mux.ServeHTTP(w, r.WithContext(views.WithEnvironmentBanner(r.Context(), banner)))
	})
	return AccessLog(logger)(securityHeaders(csrf.Handler(withBanner)))
}

// securityHeaders forbids framing any page, so another site can't overlay the app's
// buttons with its own (clickjacking). Nothing in the app frames its own pages either.
// A handler that sets its own Content-Security-Policy has to keep frame-ancestors in it.
func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Content-Security-Policy", "frame-ancestors 'none'")
		next.ServeHTTP(w, r)
	})
}
