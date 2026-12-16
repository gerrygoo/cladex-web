package web

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/gerrygoo/cladex-web/internal/store"
	"github.com/gerrygoo/cladex-web/internal/views"
)

// Gastos holds the /gastos handlers (#96): every user uploads gastos de operación and sees
// everyone's.
type Gastos struct {
	store *store.Store
}

func NewGastos(s *store.Store) *Gastos { return &Gastos{store: s} }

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
	page := views.GastosPage{Rows: rows, Month: month, Today: today, Form: form, Error: msg,
		Saved: r.URL.Query().Get("guardado") == "1", Approver: user.ApprovesExpenses}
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
	user, _ := UserFromContext(r.Context())
	id, err := g.store.RecordGasto(r.Context(), user.ID, user.ApprovesExpenses, store.MexicoCityToday(), store.NewGasto{
		XML: xmlFile.Data, PDF: pdfFile, Categoria: form.Categoria, PagadoCon: form.PagadoCon, Comentario: form.Comentario})
	var me *store.ManualError
	switch {
	case errors.As(err, &me):
		g.render(w, r, http.StatusBadRequest, form, me.Msg)
		return
	case errors.Is(err, store.ErrMonthClosed):
		g.render(w, r, http.StatusConflict, form, "El mes de esa factura ya cerró. Solo quien tiene permiso para aprobar gastos puede subirla; pídeselo.")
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
	http.Redirect(w, r, "/gastos?mes="+saved.Month()+"&guardado=1#g-"+strconv.FormatInt(id, 10), http.StatusSeeOther)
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
