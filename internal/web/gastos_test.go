package web

import (
	"net/http"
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
  <cfdi:Receptor Rfc="CLA010101AB1" Nombre="CLADEX" DomicilioFiscalReceptor="64000" RegimenFiscalReceptor="601" UsoCFDI="G03"/>
  <cfdi:Conceptos><cfdi:Concepto ClaveProdServ="15101514" Cantidad="20" ClaveUnidad="LTR" Descripcion="Gasolina Magna" ValorUnitario="25.00" Importe="500.00"/></cfdi:Conceptos>
  <cfdi:Impuestos TotalImpuestosTrasladados="80.00"/>
  <cfdi:Complemento><tfd:TimbreFiscalDigital Version="1.1" UUID="` + uuid + `" FechaTimbrado="` + fecha + `T08:01:00" RfcProvCertif="SPR190613I52" SelloCFD="a" NoCertificadoSAT="1" SelloSAT="b"/></cfdi:Complemento>
</cfdi:Comprobante>`
}

// Any user uploads a gasto and sees it in its month with its files; a problem comes back
// on the page with the form as sent. Backs docs/guia/gastos.md.
func TestGastos(t *testing.T) {
	a := newTestAuth(t)
	g := NewGastos(a.store)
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
	if rec.Code != http.StatusSeeOther || !strings.HasPrefix(rec.Header().Get("Location"), "/gastos?mes="+today[:7]+"&guardado=1#g-") {
		t.Fatalf("upload = %d %s %s", rec.Code, rec.Header().Get("Location"), rec.Body.String())
	}
	list := doForm(t, a, vendedor, g.List, "GET", "/gastos?guardado=1", nil, nil, false).Body.String()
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
