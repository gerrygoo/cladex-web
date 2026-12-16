package cfdi

import (
	"os"
	"strings"
	"testing"
)

// testdata/sandbox-factura.xml is a factura stamped by Facturoporti's sandbox on
// 2026-10-20 (test RFCs, no fiscal value).
func TestParseSandboxFactura(t *testing.T) {
	b, err := os.ReadFile("testdata/sandbox-factura.xml")
	if err != nil {
		t.Fatal(err)
	}
	c, err := Parse(string(b))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if c.UUID() != "679E4179-5AF4-4D67-994D-569A29497250" || c.Total != "116.00" || c.Emisor.Rfc != "EKU9003173C9" ||
		c.Receptor.UsoCFDI != "G03" || len(c.Conceptos) != 2 || c.Conceptos[0].Traslados[0].TasaOCuota != "0.160000" ||
		c.Impuestos.TotalImpuestosTrasladados != "16.00" || c.Timbre.NoCertificadoSAT != "30001000000500003456" {
		t.Errorf("Parse = %+v", c)
	}
	if co := c.CadenaOriginalTimbre(); !strings.HasPrefix(co, "||1.1|679e4179-5af4-4d67-994d-569a29497250|2026-10-20T16:37:15|SPR190613I52|") || !strings.HasSuffix(co, "|30001000000500003456||") {
		t.Errorf("CadenaOriginalTimbre = %s", co)
	}
	u := c.VerificationURL()
	if !strings.HasPrefix(u, "https://verificacfdi.facturaelectronica.sat.gob.mx/default.aspx?id=679E4179-5AF4-4D67-994D-569A29497250&re=EKU9003173C9&rr=SSF1103037F1&tt=116.00&fe=") {
		t.Errorf("VerificationURL = %s", u)
	}
	if _, err := Parse(`<cfdi:Comprobante xmlns:cfdi="http://www.sat.gob.mx/cfd/4"/>`); err == nil {
		t.Error("a CFDI without timbre parsed")
	}
}

// A comprobante's retenciones come one per impuesto under Impuestos/Retenciones; a
// concepto's own retenciones (under the concepto) are not read as the comprobante's.
func TestParseRetenciones(t *testing.T) {
	c, err := Parse(`<cfdi:Comprobante xmlns:cfdi="http://www.sat.gob.mx/cfd/4" xmlns:tfd="http://www.sat.gob.mx/TimbreFiscalDigital" Total="1066.67">
  <cfdi:Conceptos><cfdi:Concepto Importe="1000.00"><cfdi:Impuestos><cfdi:Retenciones>
    <cfdi:Retencion Base="1000.00" Impuesto="001" TipoFactor="Tasa" TasaOCuota="0.100000" Importe="100.00"/>
  </cfdi:Retenciones></cfdi:Impuestos></cfdi:Concepto></cfdi:Conceptos>
  <cfdi:Impuestos TotalImpuestosRetenidos="206.67" TotalImpuestosTrasladados="160.00">
    <cfdi:Retenciones>
      <cfdi:Retencion Impuesto="001" Importe="100.00"/>
      <cfdi:Retencion Impuesto="002" Importe="106.67"/>
    </cfdi:Retenciones>
    <cfdi:Traslados><cfdi:Traslado Base="1000.00" Impuesto="002" TipoFactor="Tasa" TasaOCuota="0.160000" Importe="160.00"/></cfdi:Traslados>
  </cfdi:Impuestos>
  <cfdi:Complemento><tfd:TimbreFiscalDigital UUID="x"/></cfdi:Complemento>
</cfdi:Comprobante>`)
	if err != nil {
		t.Fatal(err)
	}
	r := c.Impuestos.Retenciones
	if len(r) != 2 || r[0] != (Retencion{ImpuestoISR, "100.00"}) || r[1] != (Retencion{ImpuestoIVA, "106.67"}) ||
		len(c.Impuestos.Traslados) != 1 || c.Impuestos.TotalImpuestosRetenidos != "206.67" {
		t.Errorf("Impuestos = %+v", c.Impuestos)
	}
}
