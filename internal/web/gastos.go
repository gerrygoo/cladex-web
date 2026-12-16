package web

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gerrygoo/cladex-web/internal/cfdi"
	"github.com/gerrygoo/cladex-web/internal/facturacion"
	"github.com/gerrygoo/cladex-web/internal/store"
	"github.com/gerrygoo/cladex-web/internal/views"
)

// Gastos holds the /gastos handlers (#96): every user uploads gastos de operación and sees
// everyone's.
type Gastos struct {
	store *store.Store
	// fact asks the SAT about each factura and its emisor (#94's checks); nil skips them.
	fact *facturacion.Service
}

func NewGastos(s *store.Store, fact *facturacion.Service) *Gastos { return &Gastos{store: s, fact: fact} }

// List handles GET /gastos: the upload form and the gastos of "mes" (YYYY-MM), this
// month in Mexico City by default.
func (g *Gastos) List(w http.ResponseWriter, r *http.Request) {
	g.render(w, r, http.StatusOK, views.GastosForm{}, "")
}

// render shows the page with form as it was sent and msg as its error.
func (g *Gastos) render(w http.ResponseWriter, r *http.Request, status int, form views.GastosForm, msg string) {
	ctx := r.Context()
	today := store.MexicoCityToday()
	month := r.URL.Query().Get("mes")
	if _, err := time.Parse("2006-01", month); err != nil {
		month = today[:7]
	}
	rows, err := g.store.ListGastos(ctx, month)
	if err != nil {
		serverError(w, r, err)
		return
	}
	user, _ := UserFromContext(ctx)
	page := views.GastosPage{Rows: rows, Month: month, Today: today, Form: form, Error: msg, Approver: user.ApprovesExpenses}
	if saved, err := strconv.ParseInt(r.URL.Query().Get("guardado"), 10, 64); err == nil {
		if page.Saved, err = g.store.GastoByID(ctx, saved); err != nil {
			serverError(w, r, err)
			return
		}
	}
	if user.ApprovesExpenses {
		if page.PorAprobar, err = g.store.GastosPorAprobar(ctx); err != nil {
			serverError(w, r, err)
			return
		}
		if page.Reembolsos, err = g.store.ReembolsosPendientes(ctx); err != nil {
			serverError(w, r, err)
			return
		}
	}
	if c, ok := ctx.Value(gastoConfirmKey{}).(*views.GastoConfirm); ok {
		page.Confirm = c
	}
	page.Refacturacion = r.URL.Query().Get("refacturacion") == "1"
	w.WriteHeader(status)
	views.GastosListPage(page, navUserView(user)).Render(ctx, w)
}

// Subir handles POST /gastos: "xml" (required, up to 1 MB), "pdf" (optional, up to 10
// MB), "categoria", "pagado_con" and "comentario". A problem is shown on the page with the
// form as sent; once saved it goes to the gasto's month.
func (g *Gastos) Subir(w http.ResponseWriter, r *http.Request) {
	limit := int64(store.MaxCFDISize + maxOCFileBytes + 1<<20)
	r.Body = http.MaxBytesReader(w, r.Body, limit)
	if err := r.ParseMultipartForm(limit); err != nil {
		g.render(w, r, http.StatusBadRequest, views.GastosForm{}, "Sube el XML de la factura (hasta 1 MB) y, si quieres, su PDF (hasta 10 MB).")
		return
	}
	form := views.GastosForm{Categoria: r.FormValue("categoria"), PagadoCon: r.FormValue("pagado_con"), Comentario: r.FormValue("comentario")}
	xmlFile, msg, _ := uploadedFile(r, "xml", store.MaxCFDISize, cfdiXMLTypes,
		"El XML no puede pesar más de 1 MB.", "El archivo de la factura debe ser su XML.", "factura.xml")
	if msg == "" && xmlFile == nil {
		msg = "Sube el XML de la factura: es obligatorio."
	}
	if msg != "" {
		g.render(w, r, http.StatusBadRequest, form, msg)
		return
	}
	pdfFile, msg, _ := uploadedFile(r, "pdf", maxOCFileBytes, pdfOnly,
		"El PDF no puede pesar más de 10 MB.", "El PDF de la factura debe ser un archivo PDF.", "factura.pdf")
	if msg != "" {
		g.render(w, r, http.StatusBadRequest, form, msg)
		return
	}
	ng := store.NewGasto{XML: xmlFile.Data, PDF: pdfFile, Categoria: form.Categoria, PagadoCon: form.PagadoCon, Comentario: form.Comentario}
	if x, err := cfdi.Parse(string(xmlFile.Data)); err == nil && x.TipoDeComprobante == "I" && g.fact != nil {
		ng.SAT = g.fact.SATStatus(r.Context(), x.UUID(), x.Emisor.Rfc, x.Receptor.Rfc, x.Total)
		if ng.SAT.Estado != store.SATCancelado {
			ng.EFOS = g.fact.EFOS(r.Context(), x.Emisor.Rfc)
		}
	}
	g.record(w, r, form, ng)
}

// record saves the gasto and answers as Subir and SubirIntento do.
func (g *Gastos) record(w http.ResponseWriter, r *http.Request, form views.GastosForm, ng store.NewGasto) {
	user, _ := UserFromContext(r.Context())
	id, err := g.store.RecordGasto(r.Context(), user.ID, user.ApprovesExpenses, store.MexicoCityToday(), ng)
	var me *store.ManualError
	var refused *store.GastoRefused
	var confirm *store.GastoNeedsConfirm
	switch {
	case errors.As(err, &me):
		g.render(w, r, http.StatusBadRequest, form, me.Msg)
		return
	case errors.As(err, &refused):
		g.render(w, r, http.StatusBadRequest, views.GastosForm{}, "No se puede subir esta factura. "+strings.Join(refused.Motivos, " ")+
			" Se te creó el pendiente urgente «Pedir refacturación» en Mis pendientes: pide la factura corregida y súbela.")
		return
	case errors.As(err, &confirm):
		ctx := context.WithValue(r.Context(), gastoConfirmKey{}, &views.GastoConfirm{IntentoID: confirm.IntentoID, Motivo: confirm.Motivo})
		g.render(w, r.WithContext(ctx), http.StatusOK, views.GastosForm{}, "")
		return
	case errors.Is(err, store.ErrMonthClosed):
		g.render(w, r, http.StatusConflict, form, "El mes de esa factura ya cerró. Solo quien tiene permiso para aprobar gastos puede subirla; pídeselo.")
		return
	case errors.Is(err, store.ErrBadTransition):
		g.render(w, r, http.StatusConflict, views.GastosForm{}, "Esa factura ya no espera confirmación.")
		return
	case err != nil:
		serverError(w, r, err)
		return
	}
	saved, err := g.store.GastoByID(r.Context(), id)
	if err != nil || saved == nil {
		serverError(w, r, err)
		return
	}
	http.Redirect(w, r, "/gastos?mes="+saved.Month()+"&guardado="+strconv.FormatInt(id, 10)+"#g-"+strconv.FormatInt(id, 10), http.StatusSeeOther)
}

// gastoConfirmKey carries the G03 confirmation to render.
type gastoConfirmKey struct{}

// SubirIntento handles POST /gastos/intentos/{id}/subir: "No me permitieron refacturar",
// the viewer's upload whose uso de CFDI isn't G03, saved as it is and marked so.
func (g *Gastos) SubirIntento(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	user, _ := UserFromContext(r.Context())
	ng, err := g.store.IntentoPorConfirmarOf(r.Context(), user.ID, id)
	if err != nil {
		serverError(w, r, err)
		return
	}
	if ng == nil {
		g.render(w, r, http.StatusConflict, views.GastosForm{}, "Esa factura ya no espera confirmación.")
		return
	}
	g.record(w, r, views.GastosForm{}, *ng)
}

// CancelarIntento handles POST /gastos/intentos/{id}/cancelar: the viewer will ask for a
// refacturación instead, so it becomes their "Pedir refacturación" pendiente.
func (g *Gastos) CancelarIntento(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	user, _ := UserFromContext(r.Context())
	switch err := g.store.CancelIntento(r.Context(), user.ID, id); {
	case errors.Is(err, store.ErrBadTransition):
		g.render(w, r, http.StatusConflict, views.GastosForm{}, "Esa factura ya no espera confirmación.")
		return
	case err != nil:
		serverError(w, r, err)
		return
	}
	http.Redirect(w, r, "/gastos?refacturacion=1", http.StatusSeeOther)
}

// Archivo handles GET /gastos/{id}/{tipo}: the gasto's XML, PDF or reembolso's
// comprobante, for any user.
func (g *Gastos) Archivo(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	name, ctype, data, err := g.store.GastoFile(r.Context(), id, r.PathValue("tipo"))
	if err != nil {
		serverError(w, r, err)
		return
	}
	if name == "" {
		http.NotFound(w, r)
		return
	}
	serveUploadedFile(w, r, name, ctype, data)
}

// Ver handles GET /gastos/{id}: one gasto, its history and, for whoever has the gastos
// permission, what they can do with it.
func (g *Gastos) Ver(w http.ResponseWriter, r *http.Request) {
	g.renderGasto(w, r, http.StatusOK, "")
}

// renderGasto shows gasto {id} with msg as its error.
func (g *Gastos) renderGasto(w http.ResponseWriter, r *http.Request, status int, msg string) {
	ctx := r.Context()
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	gasto, err := g.store.GastoByID(ctx, id)
	if err != nil {
		serverError(w, r, err)
		return
	}
	if gasto == nil {
		http.NotFound(w, r)
		return
	}
	history, err := g.store.GastoEventos(ctx, id, "")
	if err != nil {
		serverError(w, r, err)
		return
	}
	user, _ := UserFromContext(ctx)
	page := views.GastoPage{Gasto: *gasto, History: history, Approver: user.ApprovesExpenses, Today: store.MexicoCityToday(),
		Error: msg, Done: gastoDone[r.URL.Query().Get("hecho")]}
	w.WriteHeader(status)
	views.GastoDetailPage(page, navUserView(user)).Render(ctx, w)
}

// gastoDone is the message after each action, by its "hecho" value.
var gastoDone = map[string]string{
	"aprobado":    "Gasto aprobado.",
	"rechazado":   "Gasto rechazado.",
	"reembolsado": "Reembolso registrado.",
	"corregido":   "Gasto corregido.",
	"eliminado":   "Gasto eliminado. Ya no cuenta en la tabla ni en los totales; su historial se conserva.",
}

// approverAction runs one of the actions only whoever has the gastos permission may take
// on gasto {id}, then shows the gasto with hecho's message, or the problem.
func (g *Gastos) approverAction(w http.ResponseWriter, r *http.Request, hecho string, act func(id, userID int64) error) {
	user, _ := UserFromContext(r.Context())
	if !user.ApprovesExpenses {
		http.Error(w, "Solo quien tiene permiso para aprobar gastos puede hacer esto.", http.StatusForbidden)
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	var me *store.ManualError
	switch err := act(id, user.ID); {
	case errors.As(err, &me):
		g.renderGasto(w, r, http.StatusBadRequest, me.Msg)
		return
	case errors.Is(err, store.ErrBadTransition):
		g.renderGasto(w, r, http.StatusConflict, "El gasto cambió mientras tanto (o ya no se puede hacer eso con él). Revisa cómo quedó.")
		return
	case err != nil:
		serverError(w, r, err)
		return
	}
	http.Redirect(w, r, "/gastos/"+strconv.FormatInt(id, 10)+"?hecho="+hecho, http.StatusSeeOther)
}

// Aprobar handles POST /gastos/{id}/aprobar.
func (g *Gastos) Aprobar(w http.ResponseWriter, r *http.Request) {
	g.approverAction(w, r, "aprobado", func(id, userID int64) error { return g.store.ApproveGasto(r.Context(), id, userID) })
}

// Rechazar handles POST /gastos/{id}/rechazar: "motivo", required.
func (g *Gastos) Rechazar(w http.ResponseWriter, r *http.Request) {
	g.approverAction(w, r, "rechazado", func(id, userID int64) error {
		return g.store.RejectGasto(r.Context(), id, userID, r.FormValue("motivo"))
	})
}

// Corregir handles POST /gastos/{id}/corregir: "categoria", "pagado_con", "comentario".
func (g *Gastos) Corregir(w http.ResponseWriter, r *http.Request) {
	g.approverAction(w, r, "corregido", func(id, userID int64) error {
		return g.store.CorrectGasto(r.Context(), id, userID, r.FormValue("categoria"), r.FormValue("pagado_con"), r.FormValue("comentario"))
	})
}

// Eliminar handles POST /gastos/{id}/eliminar: "motivo", required.
func (g *Gastos) Eliminar(w http.ResponseWriter, r *http.Request) {
	g.approverAction(w, r, "eliminado", func(id, userID int64) error {
		return g.store.DeleteGasto(r.Context(), id, userID, r.FormValue("motivo"))
	})
}

// reembolsoTypes are the comprobantes de reembolso accepted: a PDF or a screenshot.
var reembolsoTypes = map[string]bool{"application/pdf": true, "image/jpeg": true, "image/png": true}

// Reembolsar handles POST /gastos/{id}/reembolso (multipart): "fecha" (YYYY-MM-DD) and
// "comprobante", optional, a PDF or image up to 10 MB.
func (g *Gastos) Reembolsar(w http.ResponseWriter, r *http.Request) {
	limit := int64(maxOCFileBytes + 1<<20)
	r.Body = http.MaxBytesReader(w, r.Body, limit)
	if err := r.ParseMultipartForm(limit); err != nil {
		g.renderGasto(w, r, http.StatusBadRequest, "El comprobante puede pesar hasta 10 MB.")
		return
	}
	file, msg, _ := uploadedFile(r, "comprobante", maxOCFileBytes, reembolsoTypes,
		"El comprobante puede pesar hasta 10 MB.", "El comprobante debe ser un PDF o una imagen (JPG o PNG).", "comprobante")
	if msg != "" {
		g.renderGasto(w, r, http.StatusBadRequest, msg)
		return
	}
	g.approverAction(w, r, "reembolsado", func(id, userID int64) error {
		return g.store.MarkReembolsado(r.Context(), id, userID, r.FormValue("fecha"), file)
	})
}
