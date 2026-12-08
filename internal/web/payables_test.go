package web

import (
	"bytes"
	"context"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gerrygoo/cladex-web/internal/facturacion"
	"github.com/gerrygoo/cladex-web/internal/facturoporti"
	"github.com/gerrygoo/cladex-web/internal/store"
)

// supplierCFDI is the supplier's stamped factura to Cladex (CLA260326Q19, the test emisor).
func supplierCFDI(uuid, emisorRFC, total, fecha string) []byte {
	return []byte(`<?xml version="1.0" encoding="UTF-8"?>
<cfdi:Comprobante xmlns:cfdi="http://www.sat.gob.mx/cfd/4" xmlns:tfd="http://www.sat.gob.mx/TimbreFiscalDigital" Version="4.0" Serie="B" Folio="77" Fecha="` + fecha + `T09:00:00" FormaPago="99" SubTotal="10244.00" Moneda="MXN" Total="` + total + `" TipoDeComprobante="I" Exportacion="01" MetodoPago="PPD" LugarExpedicion="64000" Sello="abc" NoCertificado="1">
  <cfdi:Emisor Rfc="` + emisorRFC + `" Nombre="CABLE ANTI ROBO" RegimenFiscal="601"/>
  <cfdi:Receptor Rfc="CLA260326Q19" Nombre="CLADEX" DomicilioFiscalReceptor="64000" RegimenFiscalReceptor="601" UsoCFDI="G01"/>
  <cfdi:Impuestos TotalImpuestosTrasladados="1639.04"/>
  <cfdi:Complemento>
    <tfd:TimbreFiscalDigital Version="1.1" UUID="` + uuid + `" FechaTimbrado="` + fecha + `T09:01:00" RfcProvCertif="SPR190613I52" SelloCFD="a" NoCertificadoSAT="1" SelloSAT="b"/>
  </cfdi:Complemento>
</cfdi:Comprobante>`)
}

// postMultipart posts fields and files (field → name and bytes) to h as userID.
func postMultipart(t *testing.T, a *Auth, userID int64, h http.HandlerFunc, path string, pv map[string]string,
	fields map[string]string, files map[string][2]string) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	for k, v := range fields {
		mw.WriteField(k, v)
	}
	for field, f := range files {
		fw, _ := mw.CreateFormFile(field, f[0])
		fw.Write([]byte(f[1]))
	}
	mw.Close()
	req := httptest.NewRequest("POST", path, &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	for k, v := range pv {
		req.SetPathValue(k, v)
	}
	req.AddCookie(&http.Cookie{Name: sessionCookieName, Value: mustSessionToken(t, a, userID)})
	rec := httptest.NewRecorder()
	a.RequireAuth(http.HandlerFunc(h)).ServeHTTP(rec, req)
	return rec
}

// #94, phase A: confirming QA0037's O.C. opens its cuenta por pagar; the admin uploads the
// supplier's factura, accepts its difference, pays it, and finds it in Cuentas por pagar.
// Vendedores see none of it. Backs docs/guia/ordenes-de-compra.md#cuentas-por-pagar.
func TestCuentasPorPagar(t *testing.T) {
	a := newTestAuth(t)
	q := newTestQuotes(t, a)
	p := NewProjects(a.store)
	h := NewPurchaseOrders(a.store)
	pay := NewPayables(a.store, nil)
	ctx := context.Background()
	ana := createTestUser(t, a, "ana", "vendedor", "hunter2")
	beto := createTestUser(t, a, "beto", "admin", "hunter2")
	customerID, _, _ := seedQuoteBuilderFixtures(t, a)
	seedPricingSettings(t, a, ana)
	folio := qa0037(t, a, q, ana, customerID)
	receiveClientOC(t, a, folio, ana)
	pv := map[string]string{"folio": folio}
	rec := doForm(t, a, ana, h.Generar, "POST", "/proyectos/"+folio+"/ordenes-de-compra", pv, url.Values{}, false)
	poPath := rec.Header().Get("Location")
	id, _ := strconv.ParseInt(poPath[strings.LastIndex(poPath, "/")+1:], 10, 64)
	ppv := map[string]string{"folio": folio, "id": strconv.FormatInt(id, 10)}
	po, _ := a.store.PurchaseOrderByID(ctx, id)
	sup := strconv.FormatInt(*po.SupplierID, 10)
	if rec := doForm(t, a, beto, adminOnly(a, h.Confirmar), "POST", poPath+"/confirmar", ppv,
		poFormValues(sup, allPartidas(6), map[string]string{"domicilio": "Bodega", "forma_pago": store.POPayCredit, "dias_credito": "30"}), false); rec.Code != http.StatusSeeOther {
		t.Fatalf("Confirmar = %d: %s", rec.Code, rec.Body.String())
	}
	po, _ = a.store.PurchaseOrderByID(ctx, id)

	poPage := func(userID int64, query string) string {
		return doForm(t, a, userID, h.Page, "GET", poPath+query, ppv, nil, false).Body.String()
	}
	body := poPage(beto, "")
	for _, want := range []string{`id="cuenta-por-pagar"`, "Cuenta por pagar", "Pendiente de factura", "$11,883.04 MXN",
		"el de la orden de compra, hasta que llegue la factura", "Crédito 30 días", "Vence 30 días después de la factura",
		"Cambiar condición o vencimiento", "Días de crédito (0 para contado)", "Subir la factura del proveedor",
		"XML de la factura (obligatorio)", "Subir factura", "Registrar pago al proveedor", "Guardar pago"} {
		if !strings.Contains(body, want) {
			t.Errorf("admin's O.C. page lacks %q", want)
		}
	}
	if strings.Contains(poPage(ana, ""), "Cuenta por pagar") {
		t.Error("a vendedor sees the cuenta por pagar")
	}
	projectPage := func(userID int64) string {
		return doForm(t, a, userID, p.Page, "GET", "/proyectos/"+folio, pv, nil, false).Body.String()
	}
	if body := projectPage(beto); !strings.Contains(body, "<th scope=\"col\">Cuenta por pagar</th>") || !strings.Contains(body, "Saldo $11,883.04 MXN") {
		t.Error("the proyecto's O.C. table lacks the cuenta's column for an admin")
	}
	if strings.Contains(projectPage(ana), "Cuenta por pagar") {
		t.Error("a vendedor sees the cuenta's column")
	}

	cuenta := poPath + "/cuenta"
	// The factura: $3 over the O.C.
	uuid := "CCCCCCCC-1111-2222-3333-444444444444"
	doc := string(supplierCFDI(uuid, "CAR191126QX6", "11886.04", "2026-12-01"))
	rec = postMultipart(t, a, beto, adminOnly(a, pay.Factura), cuenta+"/factura", ppv, nil,
		map[string][2]string{"xml": {"B-77.xml", doc}, "pdf": {"B-77.pdf", "%PDF-1.4 x"}})
	if rec.Code != http.StatusSeeOther || !strings.Contains(rec.Header().Get("Location"), "cuenta=factura") {
		t.Fatalf("Factura = %d: %s", rec.Code, rec.Body.String())
	}
	body = poPage(beto, "?cuenta=factura")
	for _, want := range []string{"Factura del proveedor registrada.", "B-77 · 01/12/2026", uuid, "CABLE ANTI ROBO · CAR191126QX6",
		"La factura tiene una diferencia de +$3.00 MXN contra la orden de compra", "Ignorar la diferencia", "Quitar la factura",
		"31/12/2026", "Por pagar", "Descargar XML", "Ver PDF"} {
		if !strings.Contains(body, want) {
			t.Errorf("after the factura, the page lacks %q", want)
		}
	}
	// The same XML again is refused, with why.
	rec = postMultipart(t, a, beto, adminOnly(a, pay.Factura), cuenta+"/factura", ppv, nil, map[string][2]string{"xml": {"B-77.xml", doc}})
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "quítala antes de subir otra") {
		t.Errorf("second factura = %d: %s", rec.Code, rec.Body.String())
	}
	if rec := doForm(t, a, beto, adminOnly(a, pay.Archivo), "GET", cuenta+"/factura/xml", map[string]string{"folio": folio, "id": ppv["id"], "tipo": "xml"}, nil, false); rec.Code != http.StatusOK || rec.Body.String() != doc {
		t.Errorf("XML download = %d", rec.Code)
	}

	if rec := doForm(t, a, beto, adminOnly(a, pay.Ignorar), "POST", cuenta+"/factura/ignorar", ppv, url.Values{}, false); rec.Code != http.StatusSeeOther {
		t.Fatalf("Ignorar = %d: %s", rec.Code, rec.Body.String())
	}
	if body := poPage(beto, "?cuenta=diferencia"); !strings.Contains(body, "Diferencia aceptada.") || !strings.Contains(body, "aceptada por beto") ||
		strings.Contains(body, "Ignorar la diferencia") {
		t.Error("Ignorar didn't take")
	}

	// Terms: contado with a vencimiento typed by hand.
	if rec := doForm(t, a, beto, adminOnly(a, pay.Condiciones), "POST", cuenta+"/condiciones", ppv, url.Values{"dias": {"-1"}}, false); rec.Code != http.StatusBadRequest {
		t.Errorf("negative días = %d", rec.Code)
	}
	if rec := doForm(t, a, beto, adminOnly(a, pay.Condiciones), "POST", cuenta+"/condiciones", ppv, url.Values{"dias": {"0"}, "vence": {"2026-12-10"}}, false); rec.Code != http.StatusSeeOther {
		t.Fatalf("Condiciones = %d: %s", rec.Code, rec.Body.String())
	}
	if body := poPage(beto, "?cuenta=condiciones"); !strings.Contains(body, "Condición de pago guardada.") || !strings.Contains(body, "Contado") ||
		!strings.Contains(body, "10/12/2026") || !strings.Contains(body, "escrito a mano") {
		t.Error("the terms didn't take")
	}

	// A payment: not over the saldo, not in the future; with its comprobante.
	payForm := func(monto, fecha string) map[string]string {
		return map[string]string{"fecha": fecha, "monto": monto, "forma_pago": "03", "comprobante": "si"}
	}
	receipt := map[string][2]string{"archivo": {"spei.pdf", "%PDF-1.4 spei"}}
	if rec := postMultipart(t, a, beto, adminOnly(a, pay.Pagos), cuenta+"/pagos", ppv, payForm("20000", "2026-12-01"), receipt); rec.Code != http.StatusConflict {
		t.Errorf("payment over the saldo = %d", rec.Code)
	}
	if rec := postMultipart(t, a, beto, adminOnly(a, pay.Pagos), cuenta+"/pagos", ppv, payForm("100", "2999-01-01"), receipt); rec.Code != http.StatusBadRequest {
		t.Errorf("future payment = %d", rec.Code)
	}
	if rec := postMultipart(t, a, beto, adminOnly(a, pay.Pagos), cuenta+"/pagos", ppv, payForm("10000", "2026-12-01"), receipt); rec.Code != http.StatusSeeOther {
		t.Fatalf("Pagos = %d: %s", rec.Code, rec.Body.String())
	}
	body = poPage(beto, "?cuenta=pago")
	for _, want := range []string{"Pago al proveedor registrado.", "$10,000.00 MXN", "spei.pdf", "03 - Transferencia electrónica de fondos", "$1,886.04 MXN"} {
		if !strings.Contains(body, want) {
			t.Errorf("after paying, the page lacks %q", want)
		}
	}

	// The list: admins only; the saldo per moneda; Pagado only under its filter.
	list := func(query string) string {
		return doForm(t, a, beto, adminOnly(a, pay.List), "GET", "/cuentas-por-pagar"+query, nil, nil, false).Body.String()
	}
	body = list("")
	for _, want := range []string{"Cuentas por pagar", "Cable Anti Robo", po.Number, folio, "B-77", "$11,886.04", "$10,000.00",
		"$1,886.04 MXN", "Saldo en MXN", "Pendientes", "Todas las monedas"} {
		if !strings.Contains(body, want) {
			t.Errorf("list lacks %q", want)
		}
	}
	if strings.Contains(list("?moneda=USD"), po.Number) {
		t.Error("the USD filter shows a cuenta in pesos")
	}
	if rec := doForm(t, a, ana, adminOnly(a, pay.List), "GET", "/cuentas-por-pagar", nil, nil, false); rec.Code != http.StatusForbidden {
		t.Errorf("a vendedor opened Cuentas por pagar: %d", rec.Code)
	}

	pays, _ := a.store.SupplierPayments(ctx, mustPayable(t, a, id).ID)
	rpv := map[string]string{"folio": folio, "id": ppv["id"], "pago": strconv.FormatInt(pays[0].ID, 10)}
	if rec := doForm(t, a, beto, adminOnly(a, pay.Archivo), "GET", cuenta+"/pagos/x/comprobante", rpv, nil, false); rec.Code != http.StatusOK || rec.Body.String() != "%PDF-1.4 spei" {
		t.Errorf("comprobante = %d", rec.Code)
	}
	if rec := postMultipart(t, a, beto, adminOnly(a, pay.Pagos), cuenta+"/pagos", ppv, map[string]string{"fecha": "2026-12-02", "monto": "1886.04", "forma_pago": "03"}, nil); rec.Code != http.StatusSeeOther {
		t.Fatalf("paying the rest = %d: %s", rec.Code, rec.Body.String())
	}
	// Paid in full, but its factura is PPD: it stays among the Pendientes until the
	// supplier's complemento is in (TestComplementosProveedor).
	if body := list(""); !strings.Contains(body, po.Number) || !strings.Contains(body, "Falta complemento") {
		t.Error("a paid PPD cuenta without its complemento left the Pendientes")
	}
	if body := list("?estado=Pagado"); strings.Contains(body, po.Number) {
		t.Error("the Pagado filter shows a cuenta that lacks its complemento")
	}

	// Deleting a payment and removing the factura need a reason.
	if rec := doForm(t, a, beto, adminOnly(a, pay.EliminarPago), "POST", cuenta+"/pagos/x/eliminar", rpv, url.Values{"motivo": {" "}}, false); rec.Code != http.StatusBadRequest {
		t.Errorf("delete without motivo = %d", rec.Code)
	}
	if rec := doForm(t, a, beto, adminOnly(a, pay.EliminarPago), "POST", cuenta+"/pagos/x/eliminar", rpv, url.Values{"motivo": {"duplicado"}}, false); rec.Code != http.StatusSeeOther {
		t.Errorf("EliminarPago = %d: %s", rec.Code, rec.Body.String())
	}
	if rec := doForm(t, a, beto, adminOnly(a, pay.Quitar), "POST", cuenta+"/factura/quitar", ppv, url.Values{"motivo": {"venía mal"}}, false); rec.Code != http.StatusSeeOther {
		t.Errorf("Quitar = %d: %s", rec.Code, rec.Body.String())
	}
	if body := poPage(beto, "?cuenta=quitada"); !strings.Contains(body, "Factura quitada. Ya puedes subir la correcta.") || !strings.Contains(body, "Pendiente de factura") {
		t.Error("the factura wasn't removed")
	}
	// Another supplier's XML is accepted, with a warning.
	other := string(supplierCFDI("DDDDDDDD-1111-2222-3333-444444444444", "XAXX010101000", "11883.04", "2026-12-03"))
	if rec := postMultipart(t, a, beto, adminOnly(a, pay.Factura), cuenta+"/factura", ppv, nil, map[string][2]string{"xml": {"x.xml", other}}); rec.Code != http.StatusSeeOther {
		t.Fatalf("other supplier's factura = %d: %s", rec.Code, rec.Body.String())
	}
	if body := poPage(beto, ""); !strings.Contains(body, "no el proveedor de la orden de compra") || strings.Contains(body, "diferencia de") {
		t.Error("another emisor isn't warned about, or a matching total is")
	}
	// Nothing for an O.C. without a cuenta.
	if rec := doForm(t, a, beto, adminOnly(a, pay.Condiciones), "POST", "/proyectos/"+folio+"/ordenes-de-compra/999/cuenta/condiciones",
		map[string]string{"folio": folio, "id": "999"}, url.Values{"dias": {"1"}}, false); rec.Code != http.StatusNotFound {
		t.Errorf("unknown O.C. = %d", rec.Code)
	}
}

func mustPayable(t *testing.T, a *Auth, poID int64) *store.Payable {
	t.Helper()
	p, err := a.store.PayableOfPO(context.Background(), poID)
	if err != nil || p == nil {
		t.Fatalf("PayableOfPO = %v, %v", p, err)
	}
	return p
}

// #94, phase B: on a PPD factura each payment shows that the supplier's complemento is
// missing until it is uploaded, and the complemento links itself to its payment.
func TestComplementosProveedor(t *testing.T) {
	a := newTestAuth(t)
	q := newTestQuotes(t, a)
	h := NewPurchaseOrders(a.store)
	pay := NewPayables(a.store, nil)
	ctx := context.Background()
	ana := createTestUser(t, a, "ana", "vendedor", "hunter2")
	beto := createTestUser(t, a, "beto", "admin", "hunter2")
	customerID, _, _ := seedQuoteBuilderFixtures(t, a)
	seedPricingSettings(t, a, ana)
	folio := qa0037(t, a, q, ana, customerID)
	receiveClientOC(t, a, folio, ana)
	rec := doForm(t, a, ana, h.Generar, "POST", "/proyectos/"+folio+"/ordenes-de-compra", map[string]string{"folio": folio}, url.Values{}, false)
	poPath := rec.Header().Get("Location")
	id, _ := strconv.ParseInt(poPath[strings.LastIndex(poPath, "/")+1:], 10, 64)
	ppv := map[string]string{"folio": folio, "id": strconv.FormatInt(id, 10)}
	po, _ := a.store.PurchaseOrderByID(ctx, id)
	doForm(t, a, beto, adminOnly(a, h.Confirmar), "POST", poPath+"/confirmar", ppv,
		poFormValues(strconv.FormatInt(*po.SupplierID, 10), allPartidas(6), map[string]string{"domicilio": "Bodega"}), false)
	cuenta := poPath + "/cuenta"
	inv := "CCCCCCCC-1111-2222-3333-444444444444"
	postMultipart(t, a, beto, adminOnly(a, pay.Factura), cuenta+"/factura", ppv, nil,
		map[string][2]string{"xml": {"B-77.xml", string(supplierCFDI(inv, "CAR191126QX6", "11883.04", "2026-11-01"))}})
	if rec := postMultipart(t, a, beto, adminOnly(a, pay.Pagos), cuenta+"/pagos", ppv,
		map[string]string{"fecha": "2026-11-10", "monto": "11883.04", "forma_pago": "03"}, nil); rec.Code != http.StatusSeeOther {
		t.Fatalf("Pagos = %d: %s", rec.Code, rec.Body.String())
	}
	poPage := func(query string) string {
		return doForm(t, a, beto, h.Page, "GET", poPath+query, ppv, nil, false).Body.String()
	}
	body := poPage("")
	for _, want := range []string{"Falta complemento", "Complemento del proveedor", "Falta complemento del proveedor",
		"llegar a más tardar el 05/12/2026", "Complementos de pago del proveedor", "Subir complemento de pago",
		"XML del complemento (obligatorio)", "Subir complemento"} {
		if !strings.Contains(body, want) {
			t.Errorf("before the complemento, the page lacks %q", want)
		}
	}
	list := func(query string) string {
		return doForm(t, a, beto, adminOnly(a, pay.List), "GET", "/cuentas-por-pagar"+query, nil, nil, false).Body.String()
	}
	if !strings.Contains(list("?estado=Falta+complemento"), po.Number) {
		t.Error("the Falta complemento filter misses the cuenta")
	}

	comp := `<?xml version="1.0" encoding="UTF-8"?>
<cfdi:Comprobante xmlns:cfdi="http://www.sat.gob.mx/cfd/4" xmlns:pago20="http://www.sat.gob.mx/Pagos20" xmlns:tfd="http://www.sat.gob.mx/TimbreFiscalDigital" Version="4.0" Fecha="2026-12-03T12:00:00" SubTotal="0" Moneda="XXX" Total="0" TipoDeComprobante="P" Exportacion="01" LugarExpedicion="64000" Sello="a" NoCertificado="1">
  <cfdi:Emisor Rfc="CAR191126QX6" Nombre="CABLE ANTI ROBO" RegimenFiscal="601"/>
  <cfdi:Receptor Rfc="CLA260326Q19" Nombre="CLADEX" DomicilioFiscalReceptor="64000" RegimenFiscalReceptor="601" UsoCFDI="CP01"/>
  <cfdi:Complemento>
    <pago20:Pagos Version="2.0">
      <pago20:Pago FechaPago="2026-11-10T12:00:00" FormaDePagoP="03" MonedaP="MXN" Monto="11883.04">
        <pago20:DoctoRelacionado IdDocumento="` + inv + `" MonedaDR="MXN" NumParcialidad="1" ImpSaldoAnt="11883.04" ImpPagado="11883.04" ImpSaldoInsoluto="0"/>
      </pago20:Pago>
    </pago20:Pagos>
    <tfd:TimbreFiscalDigital Version="1.1" UUID="EEEEEEEE-1111-2222-3333-444444444444" FechaTimbrado="2026-12-03T12:01:00" RfcProvCertif="SPR190613I52" SelloCFD="a" NoCertificadoSAT="1" SelloSAT="b"/>
  </cfdi:Complemento>
</cfdi:Comprobante>`
	rec = postMultipart(t, a, beto, adminOnly(a, pay.Complemento), cuenta+"/complementos", ppv, nil,
		map[string][2]string{"xml": {"P-9.xml", comp}, "pdf": {"P-9.pdf", "%PDF-1.4 p"}})
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("Complemento = %d: %s", rec.Code, rec.Body.String())
	}
	loc := rec.Header().Get("Location")
	body = poPage(loc[strings.Index(loc, "?"):strings.Index(loc, "#")])
	for _, want := range []string{"Complemento de pago registrado. Se ligó a 1 pago ya registrado.", "EEEEEEEE-1111-2222-3333-444444444444", "Pagado"} {
		if !strings.Contains(body, want) {
			t.Errorf("after the complemento, the page lacks %q", want)
		}
	}
	if strings.Contains(body, "Falta complemento del proveedor") {
		t.Error("the payment still lacks its complemento")
	}
	if rec := postMultipart(t, a, beto, adminOnly(a, pay.Complemento), cuenta+"/complementos", ppv, nil, map[string][2]string{"xml": {"P-9.xml", comp}}); rec.Code != http.StatusBadRequest ||
		!strings.Contains(rec.Body.String(), "ya está registrado") {
		t.Errorf("twice = %d: %s", rec.Code, rec.Body.String())
	}
	comps, _ := a.store.SupplierComplements(ctx, mustPayable(t, a, id).ID)
	cpv := map[string]string{"folio": folio, "id": ppv["id"], "comp": strconv.FormatInt(comps[0].ID, 10), "tipo": "pdf"}
	if rec := doForm(t, a, beto, adminOnly(a, pay.Archivo), "GET", cuenta+"/complementos/x/pdf", cpv, nil, false); rec.Code != http.StatusOK || rec.Body.String() != "%PDF-1.4 p" {
		t.Errorf("complemento PDF = %d", rec.Code)
	}
	if rec := doForm(t, a, beto, adminOnly(a, pay.QuitarComplemento), "POST", cuenta+"/complementos/x/quitar", cpv, url.Values{"motivo": {"era de otra"}}, false); rec.Code != http.StatusSeeOther {
		t.Fatalf("QuitarComplemento = %d: %s", rec.Code, rec.Body.String())
	}
	if body := poPage("?cuenta=complemento-quitado"); !strings.Contains(body, "Complemento quitado.") || !strings.Contains(body, "Falta complemento del proveedor") {
		t.Error("removing the complemento didn't take")
	}
}

// checkingFacturacion is facturación with Facturoporti's token but no CSD wired in: enough
// to ask the SAT, through the fake.
func checkingFacturacion(t *testing.T, a *Auth) (*facturacion.Service, *facturoporti.Fake) {
	t.Helper()
	fake := facturoporti.NewFake()
	srv := httptest.NewServer(fake)
	t.Cleanup(srv.Close)
	return &facturacion.Service{Store: a.store, Now: time.Now,
		Client: &facturoporti.Client{BaseURL: srv.URL, Token: "tok", HTTP: srv.Client()},
		Status: facturoporti.Status{Enabled: true}}, fake
}

// #94, phase C: the supplier's factura and complementos are checked with the SAT, and its
// RFC on the lista de EFOS; a cancelled one is refused. The proyecto squares its cost.
func TestRevisionesSATProveedores(t *testing.T) {
	a := newTestAuth(t)
	q := newTestQuotes(t, a)
	h := NewPurchaseOrders(a.store)
	pr := NewProjects(a.store)
	fact, fake := checkingFacturacion(t, a)
	pay := NewPayables(a.store, fact)
	sp := NewSuppliers(a.store)
	sp.fact = fact
	ctx := context.Background()
	ana := createTestUser(t, a, "ana", "vendedor", "hunter2")
	beto := createTestUser(t, a, "beto", "admin", "hunter2")
	customerID, _, _ := seedQuoteBuilderFixtures(t, a)
	seedPricingSettings(t, a, ana)
	folio := qa0037(t, a, q, ana, customerID)
	receiveClientOC(t, a, folio, ana)
	rec := doForm(t, a, ana, h.Generar, "POST", "/proyectos/"+folio+"/ordenes-de-compra", map[string]string{"folio": folio}, url.Values{}, false)
	poPath := rec.Header().Get("Location")
	id, _ := strconv.ParseInt(poPath[strings.LastIndex(poPath, "/")+1:], 10, 64)
	ppv := map[string]string{"folio": folio, "id": strconv.FormatInt(id, 10)}
	po, _ := a.store.PurchaseOrderByID(ctx, id)
	doForm(t, a, beto, adminOnly(a, h.Confirmar), "POST", poPath+"/confirmar", ppv,
		poFormValues(strconv.FormatInt(*po.SupplierID, 10), allPartidas(6), map[string]string{"domicilio": "Bodega"}), false)
	po, _ = a.store.PurchaseOrderByID(ctx, id)
	cuenta := poPath + "/cuenta"
	poPage := func(query string) string {
		return doForm(t, a, beto, h.Page, "GET", poPath+query, ppv, nil, false).Body.String()
	}
	projectPage := func() string {
		return doForm(t, a, beto, pr.Page, "GET", "/proyectos/"+folio, map[string]string{"folio": folio}, nil, false).Body.String()
	}
	// Before the factura: its cost box waits on it.
	if body := projectPage(); !strings.Contains(body, "Cuadre de costos (sin IVA)") || !strings.Contains(body, "Faltan facturas de proveedor: Cable Anti Robo, "+po.Number+".") {
		t.Error("the cost box doesn't say the factura is missing")
	}

	// A cancelled factura is refused.
	cancelled := "BBBBBBBB-1111-2222-3333-444444444444"
	fake.SetSAT(cancelled, "Cancelado")
	rec = postMultipart(t, a, beto, adminOnly(a, pay.Factura), cuenta+"/factura", ppv, nil,
		map[string][2]string{"xml": {"x.xml", string(supplierCFDI(cancelled, "CAR191126QX6", "11883.04", "2026-12-01"))}})
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "La factura está cancelada ante el SAT") {
		t.Fatalf("cancelled factura = %d: %s", rec.Code, rec.Body.String())
	}

	// A vigente one from a supplier on the lista de EFOS: recorded, with the warning.
	inv := "CCCCCCCC-1111-2222-3333-444444444444"
	fake.SetSAT(inv, "Vigente")
	fake.SetEFOS("CAR191126QX6", facturoporti.EFOSDefinitivo)
	rec = postMultipart(t, a, beto, adminOnly(a, pay.Factura), cuenta+"/factura", ppv, nil,
		map[string][2]string{"xml": {"x.xml", string(supplierCFDI(inv, "CAR191126QX6", "11886.04", "2026-12-01"))}})
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("Factura = %d: %s", rec.Code, rec.Body.String())
	}
	body := poPage("")
	for _, want := range []string{"Vigente ante el SAT · revisada el", "El emisor de la factura está en la lista negra del SAT (EFOS) como definitivo.",
		"Sus facturas podrían no ser deducibles"} {
		if !strings.Contains(body, want) {
			t.Errorf("after the factura, the page lacks %q", want)
		}
	}
	if strings.Contains(body, "Revisar de nuevo ante el SAT") {
		t.Error("a vigente factura offers to check it again")
	}
	// The catalog's supplier got it too.
	supPage := doForm(t, a, beto, sp.Page, "GET", "/proveedores/x", map[string]string{"id": strconv.FormatInt(*po.SupplierID, 10)}, nil, false).Body.String()
	if !strings.Contains(supPage, "Este proveedor está en la lista negra del SAT (EFOS) como definitivo.") || !strings.Contains(supPage, "Revisar en la lista negra del SAT") {
		t.Error("the supplier's page lacks its EFOS warning")
	}
	// It cleared itself: checking again says so.
	fake.SetEFOS("CAR191126QX6", facturoporti.EFOSDesvirtuado)
	spv := map[string]string{"id": strconv.FormatInt(*po.SupplierID, 10)}
	if rec := doForm(t, a, beto, adminOnly(a, sp.RevisarEFOS), "POST", "/proveedores/x/revisar-efos", spv, url.Values{}, false); rec.Code != http.StatusSeeOther {
		t.Fatalf("RevisarEFOS = %d", rec.Code)
	}
	supPage = doForm(t, a, beto, sp.Page, "GET", "/proveedores/x?guardado=efos", spv, nil, false).Body.String()
	if !strings.Contains(supPage, "Revisado en la lista negra del SAT.") || !strings.Contains(supPage, "pero desvirtuado: ya no está señalado") {
		t.Error("checking again didn't take")
	}

	// The cost box: the quote's cost is $10,244.01 (its margin rounds), the factura's
	// subtotal $10,244.00: flagged until the factura's difference is accepted.
	if body := projectPage(); !strings.Contains(body, "-$0.01 · descuadre") {
		t.Errorf("the cost box doesn't flag the difference:\n%s", body[strings.Index(body, "Cuadre de costos"):][:600])
	}
	doForm(t, a, beto, adminOnly(a, pay.Ignorar), "POST", cuenta+"/factura/ignorar", ppv, url.Values{}, false)
	if body := projectPage(); strings.Contains(body, "descuadre") || !strings.Contains(body, "las facturas coinciden con sus órdenes de compra") {
		t.Error("an accepted difference is still flagged")
	}

	// The SAT can't find it yet: recorded, with the button to check again.
	doForm(t, a, beto, adminOnly(a, pay.Quitar), "POST", cuenta+"/factura/quitar", ppv, url.Values{"motivo": {"prueba"}}, false)
	late := "DDDDDDDD-1111-2222-3333-444444444444"
	postMultipart(t, a, beto, adminOnly(a, pay.Factura), cuenta+"/factura", ppv, nil,
		map[string][2]string{"xml": {"x.xml", string(supplierCFDI(late, "CAR191126QX6", "11883.04", "2026-12-01"))}})
	if body := poPage(""); !strings.Contains(body, "El SAT todavía no la encuentra") || !strings.Contains(body, "Revisar de nuevo ante el SAT") {
		t.Error("a factura the SAT can't find isn't offered a new check")
	}
	fake.SetSAT(late, "Cancelado")
	if rec := doForm(t, a, beto, adminOnly(a, pay.RevisarFactura), "POST", cuenta+"/factura/revisar", ppv, url.Values{}, false); rec.Code != http.StatusSeeOther {
		t.Fatalf("RevisarFactura = %d: %s", rec.Code, rec.Body.String())
	}
	if body := poPage("?cuenta=revisada"); !strings.Contains(body, "Revisado ante el SAT.") || !strings.Contains(body, "Cancelada ante el SAT: pide al proveedor la vigente.") {
		t.Error("a factura cancelled later isn't shown as such")
	}
	if !strings.Contains(projectPage(), "está cancelada ante el SAT · Folio fiscal "+late) {
		t.Error("the history lacks the cancellation")
	}

	// Without facturación nothing is checked, and it says why.
	off := NewPayables(a.store, nil)
	doForm(t, a, beto, adminOnly(a, off.RevisarFactura), "POST", cuenta+"/factura/revisar", ppv, url.Values{}, false)
	if body := poPage(""); !strings.Contains(body, "No se revisó ante el SAT: la facturación está apagada en este servidor (no está configurada).") {
		t.Error("an unchecked factura doesn't say why")
	}
}
