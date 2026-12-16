package web

import (
	"net/http"
	"net/url"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gerrygoo/cladex-web/internal/store"
)

// gastoTestXML is a gasolinera's factura to Cladex on day fecha.
func gastoTestXML(uuid, fecha string) string {
	return `<?xml version="1.0" encoding="UTF-8"?>
<cfdi:Comprobante xmlns:cfdi="http://www.sat.gob.mx/cfd/4" xmlns:tfd="http://www.sat.gob.mx/TimbreFiscalDigital" Version="4.0" Serie="G" Folio="901" Fecha="` + fecha + `T08:00:00" FormaPago="28" SubTotal="500.00" Moneda="MXN" Total="580.00" TipoDeComprobante="I" Exportacion="01" MetodoPago="PUE" LugarExpedicion="76000" Sello="a" NoCertificado="1">
  <cfdi:Emisor Rfc="GAS010101AB1" Nombre="GASOLINERA QRO" RegimenFiscal="601"/>
  <cfdi:Receptor Rfc="CLA260326Q19" Nombre="CLADEX" DomicilioFiscalReceptor="52930" RegimenFiscalReceptor="601" UsoCFDI="G03"/>
  <cfdi:Conceptos><cfdi:Concepto ClaveProdServ="15101514" Cantidad="20" ClaveUnidad="LTR" Descripcion="Gasolina Magna" ValorUnitario="25.00" Importe="500.00"/></cfdi:Conceptos>
  <cfdi:Impuestos TotalImpuestosTrasladados="80.00"/>
  <cfdi:Complemento><tfd:TimbreFiscalDigital Version="1.1" UUID="` + uuid + `" FechaTimbrado="` + fecha + `T08:01:00" RfcProvCertif="SPR190613I52" SelloCFD="a" NoCertificadoSAT="1" SelloSAT="b"/></cfdi:Complemento>
</cfdi:Comprobante>`
}

// Any user uploads a gasto and sees it in its month with its files; a problem comes back
// on the page with the form as sent. Backs docs/guia/gastos.md.
func TestGastos(t *testing.T) {
	a := newTestAuth(t)
	g := NewGastos(a.store, nil)
	vendedor := createTestUser(t, a, "emilio", "vendedor", "hunter2")
	today := store.MexicoCityToday()
	xml := gastoTestXML("ffffffff-1111-2222-3333-444444444444", today)
	upload := func(fields map[string]string, files map[string][2]string) *httptest.ResponseRecorder {
		t.Helper()
		return postMultipart(t, a, vendedor, g.Subir, "/gastos", nil, fields, files)
	}

	rec := upload(map[string]string{"categoria": "gasolina", "comentario": "Visita a Copperclad"},
		map[string][2]string{"xml": {"magna.xml", xml}})
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "Elige cómo pagaste.") ||
		!strings.Contains(rec.Body.String(), "Visita a Copperclad") || !strings.Contains(rec.Body.String(), `value="gasolina" selected`) {
		t.Errorf("missing pago = %d, the form isn't kept", rec.Code)
	}
	rec = upload(map[string]string{"categoria": "gasolina", "pagado_con": "debito_personal"}, nil)
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "Sube el XML de la factura: es obligatorio.") {
		t.Errorf("no XML = %d", rec.Code)
	}

	rec = upload(map[string]string{"categoria": "gasolina", "pagado_con": "debito_personal", "comentario": "Visita a Copperclad"},
		map[string][2]string{"xml": {"magna.xml", xml}, "pdf": {"magna.pdf", "%PDF-1.4 x"}})
	if rec.Code != http.StatusSeeOther || !strings.HasPrefix(rec.Header().Get("Location"), "/gastos?mes="+today[:7]+"&guardado=") {
		t.Fatalf("upload = %d %s %s", rec.Code, rec.Header().Get("Location"), rec.Body.String())
	}
	list := doForm(t, a, vendedor, g.List, "GET", pathOf(rec), nil, nil, false).Body.String()
	for _, want := range []string{"Gasto guardado.", "GASOLINERA QRO", "Gasolina Magna", "$580.00 MXN", "Tarjeta de débito personal",
		"Pendiente de aprobación", "Visita a Copperclad", `/gastos/`, `/xml?descargar=1"`, `/pdf"`} {
		if !strings.Contains(list, want) {
			t.Errorf("list missing %q", want)
		}
	}
	rec = upload(map[string]string{"categoria": "gasolina", "pagado_con": "efectivo"}, map[string][2]string{"xml": {"magna.xml", xml}})
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "ya está registrada como gasto") {
		t.Errorf("twice = %d", rec.Code)
	}

	gastos, _ := a.store.ListGastos(t.Context(), today[:7])
	if len(gastos) != 1 {
		t.Fatalf("%d gastos", len(gastos))
	}
	pv := map[string]string{"id": itoa(gastos[0].ID), "tipo": "pdf"}
	if rec := doForm(t, a, vendedor, g.Archivo, "GET", "/gastos/x/pdf", pv, nil, false); rec.Code != http.StatusOK || rec.Body.String() != "%PDF-1.4 x" {
		t.Errorf("pdf = %d", rec.Code)
	}
	pv["tipo"] = "otro"
	if rec := doForm(t, a, vendedor, g.Archivo, "GET", "/gastos/x/otro", pv, nil, false); rec.Code != http.StatusNotFound {
		t.Errorf("unknown file = %d", rec.Code)
	}

	// A closed month's factura: only someone with the permission uploads it.
	old := gastoTestXML("abababab-1111-2222-3333-444444444444", "2020-01-15")
	rec = upload(map[string]string{"categoria": "casetas", "pagado_con": "efectivo"}, map[string][2]string{"xml": {"caseta.xml", old}})
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "El mes de esa factura ya cerró") {
		t.Errorf("closed month = %d", rec.Code)
	}
	gerardo := createTestUser(t, a, "gerardo", "vendedor", "hunter2")
	if err := a.store.SetUserApprovesExpenses(t.Context(), gerardo, true); err != nil {
		t.Fatal(err)
	}
	rec = postMultipart(t, a, gerardo, g.Subir, "/gastos", nil, map[string]string{"categoria": "casetas", "pagado_con": "efectivo"},
		map[string][2]string{"xml": {"caseta.xml", old}})
	if rec.Code != http.StatusSeeOther || !strings.HasPrefix(rec.Header().Get("Location"), "/gastos?mes=2020-01&") {
		t.Errorf("approver, closed month = %d %s", rec.Code, rec.Header().Get("Location"))
	}
	if body := doForm(t, a, gerardo, g.List, "GET", "/gastos?mes=2020-01", nil, nil, false).Body.String(); !strings.Contains(body, "Aprobado") ||
		!strings.Contains(body, "Este mes ya cerró") || !strings.Contains(body, "Enero 2020") {
		t.Error("the approver's gasto isn't approved, or the month isn't shown closed")
	}
}

// #96 §3 on the page: a refused factura says why and creates the pendiente; a uso de
// CFDI other than G03 asks first, then is uploaded anyway or cancelled; a forma de pago
// that doesn't match and cash over $2,000 warn loudly once saved.
func TestGastosValidacion(t *testing.T) {
	a := newTestAuth(t)
	g := NewGastos(a.store, nil)
	vendedor := createTestUser(t, a, "emilio", "vendedor", "hunter2")
	today := store.MexicoCityToday()
	xmlWith := func(uuid, old, nuevo string) string {
		return strings.Replace(gastoTestXML(uuid, today), old, nuevo, 1)
	}
	upload := func(xml, pagadoCon string) *httptest.ResponseRecorder {
		t.Helper()
		return postMultipart(t, a, vendedor, g.Subir, "/gastos", nil, map[string]string{"categoria": "gasolina", "pagado_con": pagadoCon},
			map[string][2]string{"xml": {"f.xml", xml}})
	}

	// PPD: refused, with the reason and the pendiente.
	rec := upload(xmlWith("10000000-0000-0000-0000-000000000001", `MetodoPago="PUE"`, `MetodoPago="PPD"`), "debito_personal")
	if body := rec.Body.String(); rec.Code != http.StatusBadRequest || !strings.Contains(body, "Viene en PPD; debe ser PUE.") ||
		!strings.Contains(body, "Pedir refacturación") {
		t.Errorf("PPD = %d", rec.Code)
	}
	if open, _ := a.store.OpenPendientes(t.Context(), vendedor); len(open) != 1 || open[0].Priority != store.PriorityMuyAlta {
		t.Errorf("pendientes after PPD: %+v", open)
	}

	// G01: the question, then "No me permitieron refacturar".
	rec = upload(xmlWith("10000000-0000-0000-0000-000000000002", `UsoCFDI="G03"`, `UsoCFDI="G01"`), "debito_personal")
	body := rec.Body.String()
	if rec.Code != http.StatusOK || !strings.Contains(body, "¿Estás seguro de que quieres subir la factura así?") ||
		!strings.Contains(body, "El uso de CFDI es G01; debe ser G03.") {
		t.Fatalf("G01 = %d", rec.Code)
	}
	i := strings.Index(body, "/gastos/intentos/")
	intento := body[i+len("/gastos/intentos/") : i+len("/gastos/intentos/")+strings.Index(body[i+len("/gastos/intentos/"):], "/")]
	rec = doForm(t, a, vendedor, g.SubirIntento, "POST", "/gastos/intentos/x/subir", map[string]string{"id": intento}, nil, false)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("subir intento = %d %s", rec.Code, rec.Body.String())
	}
	if body := doForm(t, a, vendedor, g.List, "GET", pathOf(rec), nil, nil, false).Body.String(); !strings.Contains(body, "No me permitieron refacturar") {
		t.Error("the gasto isn't marked No me permitieron refacturar")
	}
	if rec := doForm(t, a, vendedor, g.SubirIntento, "POST", "/gastos/intentos/x/subir", map[string]string{"id": intento}, nil, false); rec.Code != http.StatusConflict {
		t.Errorf("twice = %d", rec.Code)
	}
	// … or cancelled into a pendiente.
	rec = upload(xmlWith("10000000-0000-0000-0000-000000000003", `UsoCFDI="G03"`, `UsoCFDI="G01"`), "debito_personal")
	body = rec.Body.String()
	i = strings.Index(body, "/gastos/intentos/")
	intento = body[i+len("/gastos/intentos/") : i+len("/gastos/intentos/")+strings.Index(body[i+len("/gastos/intentos/"):], "/")]
	other := createTestUser(t, a, "rodolfo", "vendedor", "hunter2")
	if rec := doForm(t, a, other, g.CancelarIntento, "POST", "/gastos/intentos/x/cancelar", map[string]string{"id": intento}, nil, false); rec.Code != http.StatusConflict {
		t.Errorf("someone else's intento = %d", rec.Code)
	}
	rec = doForm(t, a, vendedor, g.CancelarIntento, "POST", "/gastos/intentos/x/cancelar", map[string]string{"id": intento}, nil, false)
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/gastos?refacturacion=1" {
		t.Errorf("cancelar = %d %s", rec.Code, rec.Header().Get("Location"))
	}

	// Paid with débito, the factura says crédito, in cash over $2,000 by the answer: saved, loud.
	rec = upload(xmlWith("10000000-0000-0000-0000-000000000004", `FormaPago="28"`, `FormaPago="04"`), "debito_personal")
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("forma mismatch = %d %s", rec.Code, rec.Body.String())
	}
	body = doForm(t, a, vendedor, g.List, "GET", pathOf(rec), nil, nil, false).Body.String()
	for _, want := range []string{"Gasto guardado.", "Revisa el gasto de GASOLINERA QRO", "La factura dice tarjeta de crédito; pagaste con tarjeta de débito personal.",
		"Refacturación pendiente"} {
		if !strings.Contains(body, want) {
			t.Errorf("forma mismatch: missing %q", want)
		}
	}
	big := strings.NewReplacer(`FormaPago="28"`, `FormaPago="01"`, `Total="580.00"`, `Total="9000.00"`).Replace(gastoTestXML("10000000-0000-0000-0000-000000000005", today))
	rec = postMultipart(t, a, vendedor, g.Subir, "/gastos", nil, map[string]string{"categoria": "hospedaje", "pagado_con": "efectivo"},
		map[string][2]string{"xml": {"f.xml", big}})
	if body := doForm(t, a, vendedor, g.List, "GET", pathOf(rec), nil, nil, false).Body.String(); !strings.Contains(body, "Posiblemente no deducible") {
		t.Error("$9,000 in cash doesn't warn")
	}
}

// pathOf is the redirect's target as a browser requests it: without the fragment.
func pathOf(rec *httptest.ResponseRecorder) string {
	loc, _, _ := strings.Cut(rec.Header().Get("Location"), "#")
	return loc
}

// #96 §4 and §5 on the pages: only whoever has the gastos permission approves, rejects,
// marks reembolsado, corrects or deletes; the list shows them what waits on them; the
// gasto's page shows its history.
func TestGastosRevision(t *testing.T) {
	a := newTestAuth(t)
	g := NewGastos(a.store, nil)
	vendedor := createTestUser(t, a, "emilio", "vendedor", "hunter2")
	jefe := createTestUser(t, a, "rodolfo", "vendedor", "hunter2")
	if err := a.store.SetUserApprovesExpenses(t.Context(), jefe, true); err != nil {
		t.Fatal(err)
	}
	today := store.MexicoCityToday()
	rec := postMultipart(t, a, vendedor, g.Subir, "/gastos", nil, map[string]string{"categoria": "gasolina", "pagado_con": "debito_personal"},
		map[string][2]string{"xml": {"f.xml", gastoTestXML("20000000-0000-0000-0000-000000000001", today)}})
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("upload = %d %s", rec.Code, rec.Body.String())
	}
	id := strings.TrimPrefix(pathOf(rec)[strings.Index(pathOf(rec), "guardado="):], "guardado=")
	pv := map[string]string{"id": id}

	// The vendedor sees no approver sections and can't approve.
	if body := doForm(t, a, vendedor, g.List, "GET", "/gastos", nil, nil, false).Body.String(); strings.Contains(body, "Por aprobar") {
		t.Error("a vendedor sees Por aprobar")
	}
	if rec := doForm(t, a, vendedor, g.Aprobar, "POST", "/gastos/x/aprobar", pv, nil, false); rec.Code != http.StatusForbidden {
		t.Errorf("vendedor approves = %d", rec.Code)
	}
	if body := doForm(t, a, vendedor, g.Ver, "GET", "/gastos/x", pv, nil, false).Body.String(); strings.Contains(body, "Rechazar") ||
		!strings.Contains(body, "Pendiente de aprobación") || !strings.Contains(body, "Historial") {
		t.Error("vendedor's view of the gasto")
	}

	// The jefe sees it waiting, approves it, and it is owed back.
	body := doForm(t, a, jefe, g.List, "GET", "/gastos", nil, nil, false).Body.String()
	if !strings.Contains(body, "Por aprobar (1)") || !strings.Contains(body, "No se le debe ningún reembolso a nadie.") {
		t.Error("jefe's list before approval")
	}
	if rec := doForm(t, a, jefe, g.Rechazar, "POST", "/gastos/x/rechazar", pv, url.Values{"motivo": {""}}, false); rec.Code != http.StatusBadRequest ||
		!strings.Contains(rec.Body.String(), "Escribe por qué se rechaza") {
		t.Errorf("reject without reason = %d", rec.Code)
	}
	rec = doForm(t, a, jefe, g.Aprobar, "POST", "/gastos/x/aprobar", pv, nil, false)
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/gastos/"+id+"?hecho=aprobado" {
		t.Fatalf("approve = %d %s", rec.Code, rec.Header().Get("Location"))
	}
	if rec := doForm(t, a, jefe, g.Aprobar, "POST", "/gastos/x/aprobar", pv, nil, false); rec.Code != http.StatusConflict {
		t.Errorf("approved twice = %d", rec.Code)
	}
	body = doForm(t, a, jefe, g.List, "GET", "/gastos", nil, nil, false).Body.String()
	if !strings.Contains(body, "Por aprobar (0)") || !strings.Contains(body, "Reembolsos pendientes") || !strings.Contains(body, "$580.00") ||
		!strings.Contains(body, "Aprobado · Reembolso pendiente") {
		t.Error("jefe's list after approval")
	}

	// Correct, then mark reembolsado with a comprobante; after that it can't change.
	if rec := doForm(t, a, jefe, g.Corregir, "POST", "/gastos/x/corregir", pv,
		url.Values{"categoria": {"casetas"}, "pagado_con": {"debito_personal"}, "comentario": {"Caseta, no gasolina"}}, false); rec.Code != http.StatusSeeOther {
		t.Errorf("correct = %d %s", rec.Code, rec.Body.String())
	}
	rec = postMultipart(t, a, jefe, g.Reembolsar, "/gastos/x/reembolso", pv, map[string]string{"fecha": today},
		map[string][2]string{"comprobante": {"spei.pdf", "%PDF-1.4\n%%EOF"}})
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("reembolso = %d %s", rec.Code, rec.Body.String())
	}
	body = doForm(t, a, jefe, g.Ver, "GET", "/gastos/x?hecho=reembolsado", pv, nil, false).Body.String()
	for _, want := range []string{"Reembolso registrado.", "Reembolsado el", "Comprobante del reembolso", "Caseta, no gasolina",
		"Subido", "Aprobado", "Corregido", "categoría de Gasolina a Casetas", "Reembolsado"} {
		if !strings.Contains(body, want) {
			t.Errorf("gasto page missing %q", want)
		}
	}
	if strings.Contains(body, "Eliminar gasto") {
		t.Error("a reembolsado gasto offers Eliminar")
	}
	if rec := doForm(t, a, jefe, g.Eliminar, "POST", "/gastos/x/eliminar", pv, url.Values{"motivo": {"x"}}, false); rec.Code != http.StatusConflict {
		t.Errorf("delete once reembolsado = %d", rec.Code)
	}

	// Another gasto, deleted with its reason: out of the month's table.
	rec = postMultipart(t, a, vendedor, g.Subir, "/gastos", nil, map[string]string{"categoria": "otros", "pagado_con": "debito_cladex"},
		map[string][2]string{"xml": {"f.xml", gastoTestXML("20000000-0000-0000-0000-000000000002", today)}})
	other := strings.TrimPrefix(pathOf(rec)[strings.Index(pathOf(rec), "guardado="):], "guardado=")
	if rec := doForm(t, a, jefe, g.Eliminar, "POST", "/gastos/x/eliminar", map[string]string{"id": other}, url.Values{"motivo": {"Duplicado"}}, false); rec.Code != http.StatusSeeOther {
		t.Fatalf("delete = %d %s", rec.Code, rec.Body.String())
	}
	if body := doForm(t, a, jefe, g.List, "GET", "/gastos", nil, nil, false).Body.String(); strings.Contains(body, `id="g-`+other+`"`) {
		t.Error("a deleted gasto is in the month's table")
	}
	if body := doForm(t, a, jefe, g.Ver, "GET", "/gastos/x", map[string]string{"id": other}, nil, false).Body.String(); !strings.Contains(body, "Eliminado: Duplicado") {
		t.Error("deleted gasto's page")
	}
}
