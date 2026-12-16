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

// Archivo handles GET /gastos/{id}/{tipo}: the gasto's XML or PDF, for any user.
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
