package store

import (
	"context"
	"testing"
)

// clientXML is a factura Cladex issued outside the app, with $100.00 of ISR and $106.67
// of IVA withheld: what the flujo de efectivo shows apart (#95).
const clientXML = `<?xml version="1.0" encoding="UTF-8"?>
<cfdi:Comprobante xmlns:cfdi="http://www.sat.gob.mx/cfd/4" xmlns:tfd="http://www.sat.gob.mx/TimbreFiscalDigital" Version="4.0" Serie="A" Folio="153" Fecha="2026-12-01T10:00:00" FormaPago="99" SubTotal="1000.00" Moneda="MXN" Total="953.33" TipoDeComprobante="I" Exportacion="01" MetodoPago="PPD" LugarExpedicion="64000" Sello="abc" NoCertificado="1">
  <cfdi:Emisor Rfc="CLA010101AB1" Nombre="CLADEX" RegimenFiscal="601"/>
  <cfdi:Receptor Rfc="PEM010101AB1" Nombre="GRUPO PEME" DomicilioFiscalReceptor="64000" RegimenFiscalReceptor="601" UsoCFDI="G03"/>
  <cfdi:Impuestos TotalImpuestosRetenidos="206.67" TotalImpuestosTrasladados="160.00">
    <cfdi:Retenciones><cfdi:Retencion Impuesto="001" Importe="100.00"/><cfdi:Retencion Impuesto="002" Importe="106.67"/></cfdi:Retenciones>
  </cfdi:Impuestos>
  <cfdi:Complemento>
    <tfd:TimbreFiscalDigital Version="1.1" UUID="bbbbbbbb-1111-2222-3333-444444444444" FechaTimbrado="2026-12-01T10:01:00" RfcProvCertif="SPR190613I52" SelloCFD="a" NoCertificadoSAT="1" SelloSAT="b"/>
  </cfdi:Complemento>
</cfdi:Comprobante>`

// A factura recorded by hand keeps its ISR and IVA withheld, and its cuenta por cobrar
// is for its total, net of them, not the quote's. One recorded before migration 0061
// gets them from its XML on start.
func TestManualFacturaRetenciones(t *testing.T) {
	ctx := context.Background()
	s := newTestStore(t)
	q, user := projectFixture(t, s)
	project := *q.ProjectID
	if err := s.ReceiveOC(ctx, project, user, testOC, nil, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := s.RecordManualFactura(ctx, project, user, ManualFactura{XML: []byte(clientXML)}); err != nil {
		t.Fatal(err)
	}
	check := func(what string) {
		t.Helper()
		rows, err := s.ListReceivables(ctx, "", "", nil)
		if err != nil || len(rows) != 1 {
			t.Fatalf("%s: %d cuentas, %v", what, len(rows), err)
		}
		if r := rows[0]; r.Total != 95_333 || r.Balance() != 95_333 || r.RetencionISR != 10_000 || r.RetencionIVA != 10_667 || r.FacturaFolio != "A-153" {
			t.Errorf("%s: total %v balance %v ISR %v IVA %v folio %s", what, r.Total, r.Balance(), r.RetencionISR, r.RetencionIVA, r.FacturaFolio)
		}
	}
	check("recorded")

	if _, err := s.db.ExecContext(ctx, `UPDATE comprobantes SET retencion_isr = 0, retencion_iva = 0`); err != nil {
		t.Fatal(err)
	}
	if err := backfillRetenciones(ctx, s.db); err != nil {
		t.Fatal(err)
	}
	check("backfilled")
}
