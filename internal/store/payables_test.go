package store

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/gerrygoo/cladex-web/internal/money"
)

// supplierXML is a supplier's stamped factura to Cladex. ret is its
// TotalImpuestosRetenidos, retenciones its Retencion lines: impuesto and importe.
func supplierXML(uuid, emisorRFC, receptorRFC, moneda, metodo, fecha, subtotal, iva, ret, total string, retenciones ...[2]string) string {
	retAttr := ""
	if ret != "" {
		retAttr = ` TotalImpuestosRetenidos="` + ret + `"`
	}
	impuestos := "/>"
	if len(retenciones) > 0 {
		impuestos = "><cfdi:Retenciones>"
		for _, r := range retenciones {
			impuestos += `<cfdi:Retencion Impuesto="` + r[0] + `" Importe="` + r[1] + `"/>`
		}
		impuestos += "</cfdi:Retenciones></cfdi:Impuestos>"
	}
	return `<?xml version="1.0" encoding="UTF-8"?>
<cfdi:Comprobante xmlns:cfdi="http://www.sat.gob.mx/cfd/4" xmlns:tfd="http://www.sat.gob.mx/TimbreFiscalDigital" Version="4.0" Serie="B" Folio="77" Fecha="` + fecha + `T09:00:00" FormaPago="99" SubTotal="` + subtotal + `" Moneda="` + moneda + `" Total="` + total + `" TipoDeComprobante="I" Exportacion="01" MetodoPago="` + metodo + `" LugarExpedicion="64000" Sello="abc" NoCertificado="1">
  <cfdi:Emisor Rfc="` + emisorRFC + `" Nombre="CABLE ANTI ROBO" RegimenFiscal="601"/>
  <cfdi:Receptor Rfc="` + receptorRFC + `" Nombre="CLADEX" DomicilioFiscalReceptor="64000" RegimenFiscalReceptor="601" UsoCFDI="G01"/>
  <cfdi:Impuestos TotalImpuestosTrasladados="` + iva + `"` + retAttr + impuestos + `
  <cfdi:Complemento>
    <tfd:TimbreFiscalDigital Version="1.1" UUID="` + uuid + `" FechaTimbrado="` + fecha + `T09:01:00" RfcProvCertif="SPR190613I52" SelloCFD="a" NoCertificadoSAT="1" SelloSAT="b"/>
  </cfdi:Complemento>
</cfdi:Comprobante>`
}

// confirmPayablePO confirms a new O.C. of the proyecto with the seeded supplier and returns it.
func confirmPayablePO(t *testing.T, s *Store, projectID, quoteID, userID int64, d PODraft, number string) int64 {
	t.Helper()
	ctx := context.Background()
	id, err := s.CreatePurchaseOrder(ctx, projectID, quoteID, userID, false, d)
	if err != nil {
		t.Fatalf("CreatePurchaseOrder: %v", err)
	}
	conf := POConfirmation{Number: number, Seq: 1, ConfirmedAt: "2026-12-01T18:00:00Z", Document: "{}", PDFSHA256: "x", UserID: userID}
	if err := s.ConfirmPurchaseOrder(ctx, id, d, conf); err != nil {
		t.Fatalf("ConfirmPurchaseOrder: %v", err)
	}
	return id
}

func TestPayableLifecycle(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	q, userID := poFixture(t, s)
	projectID := *q.ProjectID
	sup := seededSupplier(t, s)
	line, _ := LineFromQuote(catalogLine(1, "CCA 14", 200_000, `{"cost":"5.54"}`), false)
	days := int64(30)
	draft := PODraft{SupplierID: &sup.ID, PaymentForm: POPayCredit, CreditDays: &days, Lines: []PurchaseOrderLine{line}}

	// A borrador has no cuenta por pagar; confirming opens one with the O.C.'s crédito.
	poID := confirmPayablePO(t, s, projectID, q.ID, userID, draft, "OC-QA0001-011226")
	p, err := s.PayableOfPO(ctx, poID)
	if err != nil || p == nil {
		t.Fatalf("PayableOfPO = %v, %v", p, err)
	}
	// $1,108.00 + IVA = $1,285.28.
	if p.CreditDays != 30 || p.Invoice != nil || p.Owed().String() != "$1,285.28" || p.Currency() != "MXN" ||
		p.State("2026-12-01") != PayablePendingInvoice || p.DueOn() != "" {
		t.Fatalf("new payable = %+v", p)
	}

	// A payment before the factura counts against the O.C.'s total.
	if err := s.RecordSupplierPayment(ctx, p.ID, userID, 100_000, "2026-12-01", "03", nil); err != nil {
		t.Fatalf("RecordSupplierPayment: %v", err)
	}
	if err := s.RecordSupplierPayment(ctx, p.ID, userID, 30_000, "2026-12-01", "03", nil); !errors.Is(err, ErrPaymentOverBalance) {
		t.Fatalf("payment over the saldo: %v", err)
	}

	// The factura: $3 over the O.C., with retenciones of $0.20 of ISR and $0.30 of IVA.
	doc := supplierXML("aaaaaaaa-1111-2222-3333-444444444444", "CAR191126QX6", "CLA010101AB1", "MXN", "PPD",
		"2026-12-05", "1108.00", "177.28", "0.50", "1288.28", [2]string{"001", "0.20"}, [2]string{"002", "0.30"})
	if err := s.RecordSupplierInvoice(ctx, p.ID, userID, []byte(doc), &NewFile{Filename: "b77.pdf", Data: []byte("%PDF")}); err != nil {
		t.Fatalf("RecordSupplierInvoice: %v", err)
	}
	p, _ = s.PayableOfPO(ctx, poID)
	inv := p.Invoice
	if inv == nil || inv.UUID != "AAAAAAAA-1111-2222-3333-444444444444" || inv.Folio != "B-77" || inv.IssuedOn != "2026-12-05" ||
		inv.MetodoPago != "PPD" || inv.Retenciones != 50 || inv.RetencionISR != 20 || inv.RetencionIVA != 30 || inv.Total != 128_828 || inv.PDFName != "b77.pdf" {
		t.Fatalf("invoice = %+v", inv)
	}
	// A factura recorded before migration 0065 gets its retenciones from its XML on start.
	if _, err := s.db.ExecContext(ctx, `UPDATE supplier_invoices SET retencion_isr = 0, retencion_iva = 0`); err != nil {
		t.Fatal(err)
	}
	if err := backfillRetenciones(ctx, s.db); err != nil {
		t.Fatal(err)
	}
	if p, _ := s.PayableOfPO(ctx, poID); p.Invoice.RetencionISR != 20 || p.Invoice.RetencionIVA != 30 {
		t.Errorf("backfilled: ISR %v IVA %v", p.Invoice.RetencionISR, p.Invoice.RetencionIVA)
	}
	if p.Owed() != 128_828 || p.Balance() != 28_828 || p.DueOn() != "2027-01-04" || p.Difference() != 300 || !p.DifferencePending() {
		t.Fatalf("with invoice: owed %v balance %v due %s diff %v", p.Owed(), p.Balance(), p.DueOn(), p.Difference())
	}
	if got := p.State("2027-01-04"); got != PayablePartial {
		t.Errorf("state on the due day = %s", got)
	}
	if got := p.State("2027-01-05"); got != PayableOverdue || p.DaysOverdue("2027-01-07") != 3 {
		t.Errorf("state after the due day = %s, %d days", got, p.DaysOverdue("2027-01-07"))
	}
	if w := p.Warnings("CLA010101AB1"); len(w) != 0 {
		t.Errorf("warnings = %v", w)
	}
	if w := p.Warnings("XYZ010101AB1"); len(w) != 1 || !strings.Contains(w[0], "no es para Cladex") {
		t.Errorf("warnings with another RFC = %v", w)
	}

	// Ignorar the difference; it can't be accepted twice.
	if err := s.AcceptInvoiceDifference(ctx, p.ID, userID); err != nil {
		t.Fatal(err)
	}
	if err := s.AcceptInvoiceDifference(ctx, p.ID, userID); !errors.Is(err, ErrBadTransition) {
		t.Fatalf("accepting twice: %v", err)
	}
	p, _ = s.PayableOfPO(ctx, poID)
	if p.DifferencePending() || p.Invoice.DifferenceAcceptedBy == "" {
		t.Fatalf("accepted = %+v", p.Invoice)
	}

	// The same XML can't be recorded twice, here or on another cuenta.
	if err := s.RecordSupplierInvoice(ctx, p.ID, userID, []byte(doc), nil); !errors.Is(err, ErrBadTransition) {
		t.Fatalf("second factura on the cuenta: %v", err)
	}

	// Terms by hand: contado and a vencimiento typed.
	if err := s.SetPayableTerms(ctx, p.ID, userID, 0, "2026-12-20"); err != nil {
		t.Fatal(err)
	}
	p, _ = s.PayableOfPO(ctx, poID)
	if p.CreditDays != 0 || p.DueOn() != "2026-12-20" {
		t.Fatalf("terms = %d, %s", p.CreditDays, p.DueOn())
	}
	if err := s.SetPayableTerms(ctx, p.ID, userID, 0, ""); err != nil {
		t.Fatal(err)
	}
	if p, _ = s.PayableOfPO(ctx, poID); p.DueOn() != "2026-12-05" {
		t.Fatalf("contado vence the factura's day, got %s", p.DueOn())
	}

	// Paying the rest: Pagado.
	if err := s.RecordSupplierPayment(ctx, p.ID, userID, 28_828, "2026-12-06", "03", &NewFile{Filename: "spei.pdf", ContentType: "application/pdf", Data: []byte("%PDF")}); err != nil {
		t.Fatal(err)
	}
	p, _ = s.PayableOfPO(ctx, poID)
	// Paid in full, but its factura is PPD and no complemento is in.
	if p.State("2027-02-01") != PayableMissingComplement || p.MissingComplements != 2 || p.Balance() != 0 || p.Payments != 2 {
		t.Fatalf("paid = %s, %v", p.State("2027-02-01"), p.Balance())
	}
	pays, err := s.SupplierPayments(ctx, p.ID)
	if err != nil || len(pays) != 2 || pays[1].FileName != "spei.pdf" {
		t.Fatalf("payments = %+v, %v", pays, err)
	}
	if name, _, data, err := s.SupplierPaymentFile(ctx, p.ID, pays[1].ID); err != nil || name != "spei.pdf" || string(data) != "%PDF" {
		t.Fatalf("payment file = %q %q %v", name, data, err)
	}
	if name, _, _, _ := s.SupplierPaymentFile(ctx, p.ID, pays[0].ID); name != "" {
		t.Fatalf("payment without a file = %q", name)
	}
	if name, _, data, _ := s.SupplierInvoiceFile(ctx, p.ID, "xml"); !strings.HasSuffix(name, ".xml") || string(data) != doc {
		t.Fatalf("xml file = %q", name)
	}

	// Deleting a payment needs a reason.
	if err := s.DeleteSupplierPayment(ctx, p.ID, pays[1].ID, userID, " "); !errors.Is(err, ErrBadTransition) {
		t.Fatalf("delete without a reason: %v", err)
	}
	if err := s.DeleteSupplierPayment(ctx, p.ID, pays[1].ID, userID, "duplicado"); err != nil {
		t.Fatal(err)
	}
	if p, _ = s.PayableOfPO(ctx, poID); p.Paid != 100_000 {
		t.Fatalf("paid after delete = %v", p.Paid)
	}

	// Removing the factura frees its folio fiscal; payments stay.
	if err := s.RemoveSupplierInvoice(ctx, p.ID, userID, "venía con otro monto"); err != nil {
		t.Fatal(err)
	}
	p, _ = s.PayableOfPO(ctx, poID)
	if p.Invoice != nil || p.Paid != 100_000 || p.State("2027-01-01") != PayablePendingInvoice {
		t.Fatalf("after removing = %+v", p)
	}
	if err := s.RecordSupplierInvoice(ctx, p.ID, userID, []byte(doc), nil); err != nil {
		t.Fatalf("recording it again: %v", err)
	}

	// The history has it all.
	var history string
	if err := s.db.QueryRow(`SELECT group_concat(body, '|') FROM quote_comments WHERE quote_id = ?`, q.ID).Scan(&history); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Factura del proveedor B-77 registrada en OC-QA0001-011226 (PPD, emitida el 05/12/2026): $1,288.28 MXN",
		"Diferencia de +$3.00 MXN", "Cuenta por pagar de OC-QA0001-011226: contado, vence el 20/12/2026.",
		"Pago al proveedor de OC-QA0001-011226: $1,000.00 MXN el 01/12/2026.", "con comprobante",
		"Pago al proveedor eliminado", "Factura del proveedor quitada"} {
		if !strings.Contains(history, want) {
			t.Errorf("history lacks %q", want)
		}
	}

	list, err := s.ListPayables(ctx)
	if err != nil || len(list) != 1 || list[0].ProjectFolio != "QA0001" || list[0].SupplierName != "Cable Anti Robo" {
		t.Fatalf("ListPayables = %+v, %v", list, err)
	}
}

func TestPayableFollowsRevisionAndCancel(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	q, userID := poFixture(t, s)
	projectID := *q.ProjectID
	sup := seededSupplier(t, s)
	line, _ := LineFromQuote(catalogLine(1, "CCA 14", 200_000, `{"cost":"5.54"}`), false)
	draft := PODraft{SupplierID: &sup.ID, Lines: []PurchaseOrderLine{line}}
	poID := confirmPayablePO(t, s, projectID, q.ID, userID, draft, "OC-QA0001-011226")
	p, _ := s.PayableOfPO(ctx, poID)
	if p.CreditDays != 0 {
		t.Fatalf("transferencia is contado, got %d días", p.CreditDays)
	}
	if err := s.RecordSupplierPayment(ctx, p.ID, userID, 5_000, "2026-12-01", "03", nil); err != nil {
		t.Fatal(err)
	}

	// The revision takes over the cuenta, with its payment.
	revID, err := s.CreatePurchaseOrderRevision(ctx, poID, userID, "cambio de dirección")
	if err != nil {
		t.Fatal(err)
	}
	conf := POConfirmation{Number: "OC-QA0001-011226-R1", Seq: 1, ConfirmedAt: "2026-12-02T18:00:00Z", Document: "{}", PDFSHA256: "y", UserID: userID}
	if err := s.ConfirmPurchaseOrder(ctx, revID, draft, conf); err != nil {
		t.Fatal(err)
	}
	if old, _ := s.PayableOfPO(ctx, poID); old != nil {
		t.Fatalf("the replaced O.C. still has the cuenta")
	}
	p, _ = s.PayableOfPO(ctx, revID)
	if p == nil || p.Paid != 5_000 || p.PONumber != "OC-QA0001-011226-R1" {
		t.Fatalf("revision's payable = %+v", p)
	}

	// Cancelled: closed for new records, still listed while it has a payment.
	if err := s.CancelPurchaseOrder(ctx, revID, userID, "otro proveedor"); err != nil {
		t.Fatal(err)
	}
	if err := s.RecordSupplierPayment(ctx, p.ID, userID, 1_000, "2026-12-03", "03", nil); !errors.Is(err, ErrPayableClosed) {
		t.Fatalf("payment on a cancelled O.C.: %v", err)
	}
	if list, _ := s.ListPayables(ctx); len(list) != 1 {
		t.Fatalf("a cancelled O.C. with a payment should stay listed: %d", len(list))
	}
	pays, _ := s.SupplierPayments(ctx, p.ID)
	if err := s.DeleteSupplierPayment(ctx, p.ID, pays[0].ID, userID, "se devolvió"); err != nil {
		t.Fatal(err)
	}
	if list, _ := s.ListPayables(ctx); len(list) != 0 {
		t.Fatalf("a cancelled O.C. with nothing to settle should leave the list: %d", len(list))
	}
}

func TestRecordSupplierInvoiceRefuses(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	q, userID := poFixture(t, s)
	sup := seededSupplier(t, s)
	line, _ := LineFromQuote(catalogLine(1, "CCA 14", 200_000, `{"cost":"5.54"}`), false)
	poID := confirmPayablePO(t, s, *q.ProjectID, q.ID, userID, PODraft{SupplierID: &sup.ID, Lines: []PurchaseOrderLine{line}}, "OC-QA0001-011226")
	p, _ := s.PayableOfPO(ctx, poID)
	ok := supplierXML("bbbbbbbb-1111-2222-3333-444444444444", "CAR191126QX6", "CLA010101AB1", "MXN", "PUE", "2026-12-05", "1108.00", "177.28", "", "1285.28")
	for name, c := range map[string]struct{ doc, want string }{
		"not xml":       {"hola", "no es un CFDI timbrado"},
		"not a factura": {strings.Replace(ok, `TipoDeComprobante="I"`, `TipoDeComprobante="E"`, 1), "no es una factura"},
		"no método":     {strings.Replace(ok, `MetodoPago="PUE"`, ``, 1), "PUE o PPD"},
		"euros":         {strings.Replace(ok, `Moneda="MXN"`, `Moneda="EUR"`, 1), "solo se registran"},
		"bad total":     {strings.Replace(ok, `Total="1285.28"`, `Total="mucho"`, 1), "total"},
	} {
		var me *ManualError
		if err := s.RecordSupplierInvoice(ctx, p.ID, userID, []byte(c.doc), nil); !errors.As(err, &me) || !strings.Contains(me.Msg, c.want) {
			t.Errorf("%s: %v", name, err)
		}
	}
	// Cladex's own factura to a client is not the supplier's.
	if _, err := s.db.Exec(`INSERT INTO comprobantes (tipo, project_id, status, uuid, created_by) VALUES ('factura', ?, 'timbrada', 'BBBBBBBB-1111-2222-3333-444444444444', ?)`,
		*q.ProjectID, userID); err != nil {
		t.Fatal(err)
	}
	var me *ManualError
	if err := s.RecordSupplierInvoice(ctx, p.ID, userID, []byte(ok), nil); !errors.As(err, &me) || !strings.Contains(me.Msg, "a un cliente") {
		t.Errorf("own factura: %v", err)
	}
	if err := s.SetPayableTerms(ctx, p.ID, userID, MaxCreditDays+1, ""); !errors.Is(err, ErrBadTransition) {
		t.Errorf("too many días: %v", err)
	}
	if err := s.SetPayableTerms(ctx, p.ID, userID, 0, "mañana"); !errors.Is(err, ErrBadTransition) {
		t.Errorf("bad date: %v", err)
	}
}

func TestPayableStates(t *testing.T) {
	inv := &SupplierInvoice{IssuedOn: "2026-12-01", Moneda: "USD", Total: 10_000}
	for _, c := range []struct {
		name  string
		p     Payable
		today string
		want  string
	}{
		{"no factura", Payable{POTotal: 10_000}, "2030-01-01", PayablePendingInvoice},
		{"contado, same day", Payable{Invoice: inv}, "2026-12-01", PayableOwed},
		{"contado, next day", Payable{Invoice: inv}, "2026-12-02", PayableOverdue},
		{"credit, within", Payable{Invoice: inv, CreditDays: 30}, "2026-12-31", PayableOwed},
		{"credit, partial", Payable{Invoice: inv, CreditDays: 30, Paid: 1}, "2026-12-31", PayablePartial},
		{"paid", Payable{Invoice: inv, Paid: 10_000}, "2030-01-01", PayablePaid},
		{"overpaid", Payable{Invoice: inv, Paid: 10_001}, "2030-01-01", PayablePaid},
	} {
		if got := c.p.State(c.today); got != c.want {
			t.Errorf("%s: %s, want %s", c.name, got, c.want)
		}
	}
	p := Payable{POCurrency: "MXN", POTotal: 10_000, Invoice: inv}
	if p.Difference() != 0 || p.DifferencePending() || len(p.Warnings("")) != 1 {
		t.Errorf("a factura in another moneda warns about the moneda, not a difference: %v", p.Warnings(""))
	}
	if signed(money.Centavos(-300)) != "-$3.00" {
		t.Error(signed(-300))
	}
}

// complementXML is the supplier's complemento de pago: each pago is a day, an amount and
// the factura it pays.
func complementXML(uuid string, pagos ...[3]string) string {
	var body string
	for _, p := range pagos {
		body += `<pago20:Pago FechaPago="` + p[0] + `T12:00:00" FormaDePagoP="03" MonedaP="MXN" Monto="` + p[1] + `">
        <pago20:DoctoRelacionado IdDocumento="` + p[2] + `" MonedaDR="MXN" NumParcialidad="1" ImpSaldoAnt="1" ImpPagado="` + p[1] + `" ImpSaldoInsoluto="0"/>
      </pago20:Pago>`
	}
	return `<?xml version="1.0" encoding="UTF-8"?>
<cfdi:Comprobante xmlns:cfdi="http://www.sat.gob.mx/cfd/4" xmlns:pago20="http://www.sat.gob.mx/Pagos20" xmlns:tfd="http://www.sat.gob.mx/TimbreFiscalDigital" Version="4.0" Serie="P" Folio="9" Fecha="2026-12-03T12:00:00" SubTotal="0" Moneda="XXX" Total="0" TipoDeComprobante="P" Exportacion="01" LugarExpedicion="64000" Sello="a" NoCertificado="1">
  <cfdi:Emisor Rfc="CAR191126QX6" Nombre="CABLE ANTI ROBO" RegimenFiscal="601"/>
  <cfdi:Receptor Rfc="CLA010101AB1" Nombre="CLADEX" DomicilioFiscalReceptor="64000" RegimenFiscalReceptor="601" UsoCFDI="CP01"/>
  <cfdi:Complemento>
    <pago20:Pagos Version="2.0">
      ` + body + `
    </pago20:Pagos>
    <tfd:TimbreFiscalDigital Version="1.1" UUID="` + uuid + `" FechaTimbrado="2026-12-03T12:01:00" RfcProvCertif="SPR190613I52" SelloCFD="a" NoCertificadoSAT="1" SelloSAT="b"/>
  </cfdi:Complemento>
</cfdi:Comprobante>`
}

func TestSupplierComplements(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	q, userID := poFixture(t, s)
	sup := seededSupplier(t, s)
	line, _ := LineFromQuote(catalogLine(1, "CCA 14", 200_000, `{"cost":"5.54"}`), false)
	poID := confirmPayablePO(t, s, *q.ProjectID, q.ID, userID, PODraft{SupplierID: &sup.ID, Lines: []PurchaseOrderLine{line}}, "OC-QA0001-011226")
	p, _ := s.PayableOfPO(ctx, poID)
	var me *ManualError
	comp := complementXML("EEEEEEEE-1111-2222-3333-444444444444",
		[3]string{"2026-11-20", "1000.00", "AAAAAAAA-1111-2222-3333-444444444444"},
		[3]string{"2026-11-28", "285.28", "aaaaaaaa-1111-2222-3333-444444444444"},
		[3]string{"2026-11-28", "50.00", "FFFFFFFF-0000-0000-0000-000000000000"})
	if _, err := s.RecordSupplierComplement(ctx, p.ID, userID, []byte(comp), nil); !errors.As(err, &me) || !strings.Contains(me.Msg, "Primero sube la factura") {
		t.Fatalf("without a factura: %v", err)
	}
	pue := supplierXML("AAAAAAAA-1111-2222-3333-444444444444", "CAR191126QX6", "CLA010101AB1", "MXN", "PUE", "2026-11-15", "1108.00", "177.28", "", "1285.28")
	if err := s.RecordSupplierInvoice(ctx, p.ID, userID, []byte(pue), nil); err != nil {
		t.Fatal(err)
	}
	if _, err := s.RecordSupplierComplement(ctx, p.ID, userID, []byte(comp), nil); !errors.As(err, &me) || !strings.Contains(me.Msg, "es PUE") {
		t.Fatalf("PUE factura: %v", err)
	}
	if err := s.RemoveSupplierInvoice(ctx, p.ID, userID, "era PPD"); err != nil {
		t.Fatal(err)
	}
	ppd := strings.Replace(pue, `MetodoPago="PUE"`, `MetodoPago="PPD"`, 1)
	if err := s.RecordSupplierInvoice(ctx, p.ID, userID, []byte(ppd), nil); err != nil {
		t.Fatal(err)
	}
	// Two payments recorded; the second one's complemento isn't in yet.
	for _, day := range []string{"2026-11-20", "2026-11-21"} {
		if err := s.RecordSupplierPayment(ctx, p.ID, userID, 100_000, day, "03", nil); err == nil && day == "2026-11-21" {
			t.Fatal("over the saldo")
		}
	}
	if p, _ = s.PayableOfPO(ctx, poID); p.MissingComplements != 1 || p.State("2026-11-15") != PayablePartial {
		t.Fatalf("before = %d, %s", p.MissingComplements, p.State("2026-11-15"))
	}
	if m, err := s.MissingSupplierComplements(ctx, "2026-12-01"); err != nil || len(m) != 1 || m[0].Amount != 100_000 || m[0].InvoiceFolio != "B-77" {
		t.Fatalf("MissingSupplierComplements = %+v, %v", m, err)
	}
	if ComplementDueOn("2026-11-20") != "2026-12-05" || ComplementDueOn("2026-12-31") != "2027-01-05" || ComplementDueOn("x") != "" {
		t.Error("ComplementDueOn")
	}

	// It pays $1,000 (linked to the payment of the 20th) and $285.28 (recorded from it);
	// the part for another factura is ignored.
	res, err := s.RecordSupplierComplement(ctx, p.ID, userID, []byte(comp), &NewFile{Filename: "p9.pdf", Data: []byte("%PDF")})
	if err != nil || res.Linked != 1 || res.Created != 1 {
		t.Fatalf("RecordSupplierComplement = %+v, %v", res, err)
	}
	p, _ = s.PayableOfPO(ctx, poID)
	if p.MissingComplements != 0 || p.Balance() != 0 || p.State("2027-01-01") != PayablePaid {
		t.Fatalf("after = %d, %v, %s", p.MissingComplements, p.Balance(), p.State("2027-01-01"))
	}
	pays, _ := s.SupplierPayments(ctx, p.ID)
	if len(pays) != 2 || pays[0].ComplementUUID != "EEEEEEEE-1111-2222-3333-444444444444" || pays[1].Amount != 28_528 || pays[1].PaidOn != "2026-11-28" {
		t.Fatalf("payments = %+v", pays)
	}
	comps, err := s.SupplierComplements(ctx, p.ID)
	if err != nil || len(comps) != 1 || comps[0].Amount != 128_528 || comps[0].Payments != 2 || comps[0].PDFName != "p9.pdf" {
		t.Fatalf("complements = %+v, %v", comps, err)
	}
	if name, _, _, _ := s.SupplierComplementFile(ctx, p.ID, comps[0].ID, "xml"); name != "EEEEEEEE-1111-2222-3333-444444444444.xml" {
		t.Errorf("xml = %q", name)
	}
	if _, err := s.RecordSupplierComplement(ctx, p.ID, userID, []byte(comp), nil); !errors.As(err, &me) || !strings.Contains(me.Msg, "ya está registrado") {
		t.Errorf("twice: %v", err)
	}
	other := complementXML("99999999-1111-2222-3333-444444444444", [3]string{"2026-11-28", "50.00", "FFFFFFFF-0000-0000-0000-000000000000"})
	if _, err := s.RecordSupplierComplement(ctx, p.ID, userID, []byte(other), nil); !errors.As(err, &me) || !strings.Contains(me.Msg, "no paga la factura") {
		t.Errorf("another factura's: %v", err)
	}

	// Removed: both payments lack it again; the one it recorded stays.
	if err := s.RemoveSupplierComplement(ctx, p.ID, comps[0].ID, userID, "era de otra"); err != nil {
		t.Fatal(err)
	}
	if p, _ = s.PayableOfPO(ctx, poID); p.MissingComplements != 2 || p.State("2027-01-01") != PayableMissingComplement || p.Payments != 2 {
		t.Fatalf("after removing = %d, %s", p.MissingComplements, p.State("2027-01-01"))
	}
	// Recorded again, nothing over the saldo is recorded: both link.
	if res, err := s.RecordSupplierComplement(ctx, p.ID, userID, []byte(comp), nil); err != nil || res.Linked != 2 || res.Created != 0 {
		t.Fatalf("again = %+v, %v", res, err)
	}
	// One whose payment isn't recorded and passes the saldo is refused.
	extra := complementXML("88888888-1111-2222-3333-444444444444", [3]string{"2026-11-29", "10.00", "AAAAAAAA-1111-2222-3333-444444444444"})
	if _, err := s.RecordSupplierComplement(ctx, p.ID, userID, []byte(extra), nil); !errors.As(err, &me) || !strings.Contains(me.Msg, "no hay un pago registrado") {
		t.Errorf("over the saldo: %v", err)
	}
	var history string
	s.db.QueryRow(`SELECT group_concat(body, '|') FROM quote_comments WHERE quote_id = ?`, q.ID).Scan(&history)
	for _, want := range []string{"Complemento de pago de la factura del proveedor B-77 registrado en OC-QA0001-011226: $1,285.28 MXN",
		"Complemento de pago del proveedor quitado"} {
		if !strings.Contains(history, want) {
			t.Errorf("history lacks %q", want)
		}
	}
}
