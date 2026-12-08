package web

import (
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gerrygoo/cladex-web/internal/cfdi"
	"github.com/gerrygoo/cladex-web/internal/facturacion"
	"github.com/gerrygoo/cladex-web/internal/facturoporti"
	"github.com/gerrygoo/cladex-web/internal/store"
	"github.com/gerrygoo/cladex-web/internal/views"
)

// Payables holds the handlers of the cuentas por pagar (#94): the list, and what an admin
// records on an O.C.'s cuenta under /proyectos/{folio}/ordenes-de-compra/{id}/cuenta. The
// router lets only admins in.
type Payables struct {
	store *store.Store
	pos   *PurchaseOrders
	// fact asks the SAT about the suppliers' CFDIs and RFCs (#94 C).
	fact *facturacion.Service
}

// NewPayables builds the handlers; fact nil is facturación off: nothing is checked.
func NewPayables(s *store.Store, fact *facturacion.Service) *Payables {
	if fact == nil {
		fact = facturacion.New(s, nil, facturoporti.Status{Problem: "no está configurada"})
	}
	return &Payables{store: s, pos: NewPurchaseOrders(s), fact: fact}
}

// cfdiFacts are what the SAT check needs of an uploaded CFDI; ok false when it isn't one
// (the store then says what is wrong with it).
func cfdiFacts(doc []byte) (x *cfdi.Comprobante, ok bool) {
	x, err := cfdi.Parse(string(doc))
	return x, err == nil
}

// satOf asks the SAT about a parsed CFDI.
func (h *Payables) satOf(r *http.Request, x *cfdi.Comprobante) store.SATCheck {
	return h.fact.SATStatus(r.Context(), x.UUID(), x.Emisor.Rfc, x.Receptor.Rfc, x.Total)
}

// cancelledMsg refuses a CFDI the SAT has as cancelled.
func cancelledMsg(what, uuid string) string {
	return what + " está cancelada ante el SAT (folio fiscal " + uuid + "): pide al proveedor la vigente."
}

// List handles GET /cuentas-por-pagar: "estado" filters by state ("" pendientes, "todas",
// or a state), "moneda" by MXN or USD.
func (h *Payables) List(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	rows, err := h.store.ListPayables(ctx)
	if err != nil {
		serverError(w, r, err)
		return
	}
	q := r.URL.Query()
	page := views.PayablesPage{Today: today(r), Estado: q.Get("estado"), Moneda: q.Get("moneda")}
	if page.Estado != "todas" && !slices.Contains(store.PayableStates, page.Estado) {
		page.Estado = ""
	}
	if page.Moneda != "MXN" && page.Moneda != "USD" {
		page.Moneda = ""
	}
	for _, p := range rows {
		if page.Keep(p) {
			page.Rows = append(page.Rows, p)
		}
	}
	views.SortPayables(page.Rows, page.Today)
	user, _ := UserFromContext(ctx)
	views.PayablesListPage(page, navUserView(user)).Render(ctx, w)
}

// load finds the O.C. named by the path and its cuenta por pagar, writing a 404 when there
// is none.
func (h *Payables) load(w http.ResponseWriter, r *http.Request) (*store.Project, *store.PurchaseOrder, *store.Payable) {
	project, po := h.pos.loadPO(w, r)
	if po == nil {
		return nil, nil, nil
	}
	p, err := h.store.PayableOfPO(r.Context(), po.ID)
	if err != nil {
		serverError(w, r, err)
		return nil, nil, nil
	}
	if p == nil {
		http.NotFound(w, r)
		return nil, nil, nil
	}
	return project, po, p
}

// done sends the admin back to the O.C.'s cuenta with what happened.
func (h *Payables) done(w http.ResponseWriter, r *http.Request, project *store.Project, po *store.PurchaseOrder, ok string) {
	http.Redirect(w, r, views.POPath(project.Folio, po.ID, "")+"?cuenta="+ok+"#cuenta-por-pagar", http.StatusSeeOther)
}

// refused answers a write the store turned down.
func (h *Payables) refused(w http.ResponseWriter, r *http.Request, err error, what string) {
	var me *store.ManualError
	switch {
	case errors.As(err, &me):
		http.Error(w, me.Msg, http.StatusBadRequest)
	case errors.Is(err, store.ErrPayableClosed):
		http.Error(w, "la orden de compra está cancelada: su cuenta por pagar ya no se modifica", http.StatusConflict)
	case errors.Is(err, store.ErrPaymentOverBalance):
		http.Error(w, "el monto no puede ser mayor al saldo", http.StatusConflict)
	case errors.Is(err, store.ErrBadTransition):
		http.Error(w, what, http.StatusConflict)
	default:
		serverError(w, r, err)
	}
}

// Condiciones handles POST …/cuenta/condiciones: "dias" (0 for contado, up to
// store.MaxCreditDays) and "vence", a day typed by hand or "" to compute it.
func (h *Payables) Condiciones(w http.ResponseWriter, r *http.Request) {
	project, po, p := h.load(w, r)
	if p == nil {
		return
	}
	days, err := strconv.ParseInt(strings.TrimSpace(r.FormValue("dias")), 10, 64)
	if err != nil || days < 0 || days > store.MaxCreditDays {
		http.Error(w, "escribe los días de crédito: 0 para contado, hasta "+strconv.Itoa(store.MaxCreditDays), http.StatusBadRequest)
		return
	}
	due := strings.TrimSpace(r.FormValue("vence"))
	if due != "" {
		if _, err := time.Parse("2006-01-02", due); err != nil {
			http.Error(w, "el vencimiento debe ser una fecha", http.StatusBadRequest)
			return
		}
	}
	user, _ := UserFromContext(r.Context())
	if err := h.store.SetPayableTerms(r.Context(), p.ID, user.ID, days, due); err != nil {
		h.refused(w, r, err, "no se pudo guardar la condición")
		return
	}
	h.done(w, r, project, po, "condiciones")
}

// Factura handles POST …/cuenta/factura: "xml", the supplier's stamped factura (required,
// up to 1 MB), and "pdf" (optional, up to 10 MB).
func (h *Payables) Factura(w http.ResponseWriter, r *http.Request) {
	project, po, p := h.load(w, r)
	if p == nil {
		return
	}
	limit := int64(store.MaxCFDISize + maxOCFileBytes + 1<<20)
	r.Body = http.MaxBytesReader(w, r.Body, limit)
	if err := r.ParseMultipartForm(limit); err != nil {
		http.Error(w, "sube el XML de la factura (hasta 1 MB) y, si quieres, su PDF (hasta 10 MB)", http.StatusBadRequest)
		return
	}
	xmlFile, msg, status := uploadedFile(r, "xml", store.MaxCFDISize, cfdiXMLTypes,
		"el XML no puede pesar más de 1 MB", "el archivo de la factura debe ser su XML", "factura.xml")
	if msg != "" {
		http.Error(w, msg, status)
		return
	}
	if xmlFile == nil {
		http.Error(w, "sube el XML de la factura: es obligatorio", http.StatusBadRequest)
		return
	}
	pdfFile, msg, status := uploadedFile(r, "pdf", maxOCFileBytes, pdfOnly,
		"el PDF no puede pesar más de 10 MB", "el PDF de la factura debe ser un archivo PDF", "factura.pdf")
	if msg != "" {
		http.Error(w, msg, status)
		return
	}
	user, _ := UserFromContext(r.Context())
	var sat store.SATCheck
	x, parsed := cfdiFacts(xmlFile.Data)
	if parsed && x.TipoDeComprobante == "I" && p.Invoice == nil {
		if sat = h.satOf(r, x); sat.Estado == store.SATCancelado {
			http.Error(w, cancelledMsg("La factura", x.UUID()), http.StatusBadRequest)
			return
		}
	}
	if err := h.store.RecordSupplierInvoice(r.Context(), p.ID, user.ID, xmlFile.Data, pdfFile); err != nil {
		h.refused(w, r, err, "esta cuenta ya tiene factura: quítala antes de subir otra")
		return
	}
	if err := h.store.SetSupplierInvoiceChecks(r.Context(), p.ID, user.ID, sat, h.fact.EFOS(r.Context(), x.Emisor.Rfc)); err != nil {
		serverError(w, r, err)
		return
	}
	h.done(w, r, project, po, "factura")
}

// Ignorar handles POST …/cuenta/factura/ignorar: the factura's difference against the O.C.
// is accepted.
func (h *Payables) Ignorar(w http.ResponseWriter, r *http.Request) {
	project, po, p := h.load(w, r)
	if p == nil {
		return
	}
	user, _ := UserFromContext(r.Context())
	if err := h.store.AcceptInvoiceDifference(r.Context(), p.ID, user.ID); err != nil {
		h.refused(w, r, err, "no hay una diferencia por aceptar")
		return
	}
	h.done(w, r, project, po, "diferencia")
}

// Quitar handles POST …/cuenta/factura/quitar: takes the factura off, with "motivo"
// (required).
func (h *Payables) Quitar(w http.ResponseWriter, r *http.Request) {
	project, po, p := h.load(w, r)
	if p == nil {
		return
	}
	reason := strings.TrimSpace(r.FormValue("motivo"))
	if reason == "" || utf8.RuneCountInString(reason) > maxCommentLen {
		http.Error(w, "escribe por qué se quita la factura (hasta 2000 caracteres)", http.StatusBadRequest)
		return
	}
	user, _ := UserFromContext(r.Context())
	if err := h.store.RemoveSupplierInvoice(r.Context(), p.ID, user.ID, reason); err != nil {
		h.refused(w, r, err, "esta cuenta no tiene factura")
		return
	}
	h.done(w, r, project, po, "quitada")
}

// Pagos handles POST …/cuenta/pagos: "fecha" (not after today), "monto" (more than $0, up
// to the saldo), "forma_pago" (c_FormaPago other than 99), and "comprobante" sí or no;
// with sí, "archivo" (PDF, JPG or PNG up to 10 MB).
func (h *Payables) Pagos(w http.ResponseWriter, r *http.Request) {
	project, po, p := h.load(w, r)
	if p == nil {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxOCFileBytes+1<<20)
	if err := r.ParseMultipartForm(maxOCFileBytes + 1<<20); err != nil && !errors.Is(err, http.ErrNotMultipart) {
		http.Error(w, "el comprobante no puede pesar más de 10 MB", http.StatusRequestEntityTooLarge)
		return
	}
	day := strings.TrimSpace(r.FormValue("fecha"))
	if _, err := time.Parse("2006-01-02", day); err != nil {
		http.Error(w, "escribe la fecha de pago", http.StatusBadRequest)
		return
	}
	if day > today(r) {
		http.Error(w, "la fecha de pago no puede ser futura", http.StatusBadRequest)
		return
	}
	amount, ok := centavosInput(r.FormValue("monto"))
	if !ok || amount <= 0 {
		http.Error(w, "escribe el monto pagado, mayor a $0.00", http.StatusBadRequest)
		return
	}
	formaPago := r.FormValue("forma_pago")
	if !store.PaymentFormKnown(formaPago) {
		http.Error(w, "elige la forma de pago", http.StatusBadRequest)
		return
	}
	var file *store.NewFile
	switch r.FormValue("comprobante") {
	case "si":
		f, msg, status := uploadedFile(r, "archivo", maxOCFileBytes, ocFileTypes,
			"el comprobante no puede pesar más de 10 MB", "el comprobante debe ser PDF, JPG o PNG", "comprobante-de-pago")
		if msg != "" {
			http.Error(w, msg, status)
			return
		}
		if f == nil {
			http.Error(w, "adjunta el comprobante de pago: PDF, JPG o PNG de hasta 10 MB", http.StatusBadRequest)
			return
		}
		file = f
	case "no", "":
	default:
		http.Error(w, "elige si quieres subir un comprobante de pago", http.StatusBadRequest)
		return
	}
	user, _ := UserFromContext(r.Context())
	if err := h.store.RecordSupplierPayment(r.Context(), p.ID, user.ID, amount, day, formaPago, file); err != nil {
		h.refused(w, r, err, "no se pudo registrar el pago")
		return
	}
	h.done(w, r, project, po, "pago")
}

// EliminarPago handles POST …/cuenta/pagos/{pago}/eliminar, with "motivo" (required).
func (h *Payables) EliminarPago(w http.ResponseWriter, r *http.Request) {
	project, po, p := h.load(w, r)
	if p == nil {
		return
	}
	paymentID, err := strconv.ParseInt(r.PathValue("pago"), 10, 64)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	reason := strings.TrimSpace(r.FormValue("motivo"))
	if reason == "" || utf8.RuneCountInString(reason) > maxCommentLen {
		http.Error(w, "escribe por qué se elimina el pago (hasta 2000 caracteres)", http.StatusBadRequest)
		return
	}
	user, _ := UserFromContext(r.Context())
	if err := h.store.DeleteSupplierPayment(r.Context(), p.ID, paymentID, user.ID, reason); err != nil {
		if errors.Is(err, store.ErrBadTransition) {
			http.NotFound(w, r)
			return
		}
		serverError(w, r, err)
		return
	}
	h.done(w, r, project, po, "pago-eliminado")
}

// Archivo handles GET …/cuenta/factura/{tipo} and …/cuenta/complementos/{comp}/{tipo}
// (xml or pdf), and GET …/cuenta/pagos/{pago}/comprobante.
func (h *Payables) Archivo(w http.ResponseWriter, r *http.Request) {
	_, _, p := h.load(w, r)
	if p == nil {
		return
	}
	var name, ctype string
	var data []byte
	var err error
	if comp := r.PathValue("comp"); comp != "" {
		id, perr := strconv.ParseInt(comp, 10, 64)
		if perr != nil {
			http.NotFound(w, r)
			return
		}
		name, ctype, data, err = h.store.SupplierComplementFile(r.Context(), p.ID, id, r.PathValue("tipo"))
	} else if pago := r.PathValue("pago"); pago != "" {
		id, perr := strconv.ParseInt(pago, 10, 64)
		if perr != nil {
			http.NotFound(w, r)
			return
		}
		name, ctype, data, err = h.store.SupplierPaymentFile(r.Context(), p.ID, id)
	} else {
		name, ctype, data, err = h.store.SupplierInvoiceFile(r.Context(), p.ID, r.PathValue("tipo"))
	}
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

// Complemento handles POST …/cuenta/complementos: "xml", the supplier's complemento de pago
// (required, up to 1 MB), and "pdf" (optional, up to 10 MB). It links itself to the
// payments it covers, or records them.
func (h *Payables) Complemento(w http.ResponseWriter, r *http.Request) {
	project, po, p := h.load(w, r)
	if p == nil {
		return
	}
	limit := int64(store.MaxCFDISize + maxOCFileBytes + 1<<20)
	r.Body = http.MaxBytesReader(w, r.Body, limit)
	if err := r.ParseMultipartForm(limit); err != nil {
		http.Error(w, "sube el XML del complemento (hasta 1 MB) y, si quieres, su PDF (hasta 10 MB)", http.StatusBadRequest)
		return
	}
	xmlFile, msg, status := uploadedFile(r, "xml", store.MaxCFDISize, cfdiXMLTypes,
		"el XML no puede pesar más de 1 MB", "el archivo del complemento debe ser su XML", "complemento.xml")
	if msg != "" {
		http.Error(w, msg, status)
		return
	}
	if xmlFile == nil {
		http.Error(w, "sube el XML del complemento: es obligatorio", http.StatusBadRequest)
		return
	}
	pdfFile, msg, status := uploadedFile(r, "pdf", maxOCFileBytes, pdfOnly,
		"el PDF no puede pesar más de 10 MB", "el PDF del complemento debe ser un archivo PDF", "complemento.pdf")
	if msg != "" {
		http.Error(w, msg, status)
		return
	}
	user, _ := UserFromContext(r.Context())
	var sat store.SATCheck
	x, parsed := cfdiFacts(xmlFile.Data)
	if parsed && x.TipoDeComprobante == "P" {
		if sat = h.satOf(r, x); sat.Estado == store.SATCancelado {
			http.Error(w, cancelledMsg("El complemento", x.UUID()), http.StatusBadRequest)
			return
		}
	}
	res, err := h.store.RecordSupplierComplement(r.Context(), p.ID, user.ID, xmlFile.Data, pdfFile)
	if err != nil {
		h.refused(w, r, err, "no se pudo registrar el complemento")
		return
	}
	if err := h.store.SetSupplierComplementChecks(r.Context(), res.ID, sat); err != nil {
		serverError(w, r, err)
		return
	}
	http.Redirect(w, r, views.POPath(project.Folio, po.ID, "")+"?cuenta=complemento&ligados="+strconv.Itoa(res.Linked)+
		"&nuevos="+strconv.Itoa(res.Created)+"#cuenta-por-pagar", http.StatusSeeOther)
}

// complementResultText says what a complemento did with its payments.
func complementResultText(linked, created string) string {
	l, _ := strconv.Atoi(linked)
	n, _ := strconv.Atoi(created)
	msg := "Complemento de pago registrado."
	switch {
	case l == 1:
		msg += " Se ligó a 1 pago ya registrado."
	case l > 1:
		msg += " Se ligó a " + strconv.Itoa(l) + " pagos ya registrados."
	}
	switch {
	case n == 1:
		msg += " Registró 1 pago nuevo con sus datos."
	case n > 1:
		msg += " Registró " + strconv.Itoa(n) + " pagos nuevos con sus datos."
	}
	return msg
}

// QuitarComplemento handles POST …/cuenta/complementos/{comp}/quitar, with "motivo"
// (required).
func (h *Payables) QuitarComplemento(w http.ResponseWriter, r *http.Request) {
	project, po, p := h.load(w, r)
	if p == nil {
		return
	}
	compID, err := strconv.ParseInt(r.PathValue("comp"), 10, 64)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	reason := strings.TrimSpace(r.FormValue("motivo"))
	if reason == "" || utf8.RuneCountInString(reason) > maxCommentLen {
		http.Error(w, "escribe por qué se quita el complemento (hasta 2000 caracteres)", http.StatusBadRequest)
		return
	}
	user, _ := UserFromContext(r.Context())
	if err := h.store.RemoveSupplierComplement(r.Context(), p.ID, compID, user.ID, reason); err != nil {
		if errors.Is(err, store.ErrBadTransition) {
			http.NotFound(w, r)
			return
		}
		h.refused(w, r, err, "no se pudo quitar el complemento")
		return
	}
	h.done(w, r, project, po, "complemento-quitado")
}

// RevisarFactura handles POST …/cuenta/factura/revisar: asks the SAT again about the
// factura in force and its emisor's RFC.
func (h *Payables) RevisarFactura(w http.ResponseWriter, r *http.Request) {
	project, po, p := h.load(w, r)
	if p == nil {
		return
	}
	_, _, doc, err := h.store.SupplierInvoiceFile(r.Context(), p.ID, "xml")
	if err != nil {
		serverError(w, r, err)
		return
	}
	x, ok := cfdiFacts(doc)
	if !ok {
		http.Error(w, "esta cuenta no tiene factura", http.StatusConflict)
		return
	}
	user, _ := UserFromContext(r.Context())
	if err := h.store.SetSupplierInvoiceChecks(r.Context(), p.ID, user.ID, h.satOf(r, x), h.fact.EFOS(r.Context(), x.Emisor.Rfc)); err != nil {
		h.refused(w, r, err, "esta cuenta no tiene factura")
		return
	}
	h.done(w, r, project, po, "revisada")
}

// RevisarComplemento handles POST …/cuenta/complementos/{comp}/revisar.
func (h *Payables) RevisarComplemento(w http.ResponseWriter, r *http.Request) {
	project, po, p := h.load(w, r)
	if p == nil {
		return
	}
	compID, err := strconv.ParseInt(r.PathValue("comp"), 10, 64)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	_, _, doc, err := h.store.SupplierComplementFile(r.Context(), p.ID, compID, "xml")
	if err != nil {
		serverError(w, r, err)
		return
	}
	x, ok := cfdiFacts(doc)
	if !ok {
		http.NotFound(w, r)
		return
	}
	if err := h.store.SetSupplierComplementChecks(r.Context(), compID, h.satOf(r, x)); err != nil {
		serverError(w, r, err)
		return
	}
	h.done(w, r, project, po, "revisada")
}
