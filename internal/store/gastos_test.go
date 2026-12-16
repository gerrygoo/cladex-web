package store

import (
	"context"
	"errors"
	"testing"
)

// gastoXML is a gasolinera's factura to Cladex: $500.00 + IVA, paid by forma, P.U.E.
func gastoXML(uuid, fecha, metodo, forma, uso string) string {
	return `<?xml version="1.0" encoding="UTF-8"?>
<cfdi:Comprobante xmlns:cfdi="http://www.sat.gob.mx/cfd/4" xmlns:tfd="http://www.sat.gob.mx/TimbreFiscalDigital" Version="4.0" Serie="G" Folio="901" Fecha="` + fecha + `T08:00:00" FormaPago="` + forma + `" SubTotal="500.00" Moneda="MXN" Total="580.00" TipoDeComprobante="I" Exportacion="01" MetodoPago="` + metodo + `" LugarExpedicion="76000" Sello="a" NoCertificado="1">
  <cfdi:Emisor Rfc="gas010101ab1" Nombre="GASOLINERA QRO" RegimenFiscal="601"/>
  <cfdi:Receptor Rfc="CLA260326Q19" Nombre="CLADEX" DomicilioFiscalReceptor="52930" RegimenFiscalReceptor="601" UsoCFDI="` + uso + `"/>
  <cfdi:Conceptos>
    <cfdi:Concepto ClaveProdServ="15101514" Cantidad="20" ClaveUnidad="LTR" Descripcion="Gasolina Magna" ValorUnitario="25.00" Importe="500.00"/>
  </cfdi:Conceptos>
  <cfdi:Impuestos TotalImpuestosTrasladados="80.00"/>
  <cfdi:Complemento>
    <tfd:TimbreFiscalDigital Version="1.1" UUID="` + uuid + `" FechaTimbrado="` + fecha + `T08:01:00" RfcProvCertif="SPR190613I52" SelloCFD="a" NoCertificadoSAT="1" SelloSAT="b"/>
  </cfdi:Complemento>
</cfdi:Comprobante>`
}

// A gasto takes everything from its XML; only the categoría, how it was paid and a
// comment are typed. Someone with the gastos permission has theirs approved at once and
// may upload to a closed month; nobody uploads the same folio fiscal twice.
func TestRecordGasto(t *testing.T) {
	ctx := context.Background()
	s := newTestStore(t)
	_, vendedor := projectFixture(t, s)
	approver, err := s.CreateUser(ctx, "gerardo", "Gerardo", "x", RoleAdmin)
	if err != nil {
		t.Fatal(err)
	}
	g := NewGasto{XML: []byte(gastoXML("dddddddd-1111-2222-3333-444444444444", "2026-12-10", "PUE", "28", "G03")),
		PDF: &NewFile{Filename: "magna.pdf", Data: []byte("%PDF")}, Categoria: "gasolina", PagadoCon: PagoDebitoPersonal,
		Comentario: "  Visita a Copperclad  "}
	id, err := s.RecordGasto(ctx, vendedor, false, "2026-12-15", g)
	if err != nil {
		t.Fatal(err)
	}
	got, err := s.GastoByID(ctx, id)
	if err != nil || got == nil {
		t.Fatalf("GastoByID = %v, %v", got, err)
	}
	if got.UUID != "DDDDDDDD-1111-2222-3333-444444444444" || got.Folio != "G-901" || got.IssuedOn != "2026-12-10" ||
		got.EmisorRFC != "GAS010101AB1" || got.EmisorNombre != "GASOLINERA QRO" || got.Concepto != "Gasolina Magna" ||
		got.Subtotal != 50_000 || got.IVA != 8_000 || got.Total != 58_000 || got.FormaPago != "28" || got.MetodoPago != "PUE" ||
		got.UsoCFDI != "G03" || got.Categoria != "gasolina" || got.PagadoCon != PagoDebitoPersonal ||
		got.Comentario != "Visita a Copperclad" || got.Status != GastoPendiente || got.PDFName != "magna.pdf" ||
		got.CreatedBy != vendedor || got.Month() != "2026-12" || !got.OwnMoney() {
		t.Errorf("gasto = %+v", got)
	}
	if name, ctype, data, err := s.GastoFile(ctx, id, "pdf"); err != nil || name != "magna.pdf" || ctype != "application/pdf" || string(data) != "%PDF" {
		t.Errorf("pdf = %q %q %q %v", name, ctype, data, err)
	}
	if name, _, data, _ := s.GastoFile(ctx, id, "xml"); name != got.UUID+".xml" || len(data) == 0 {
		t.Errorf("xml = %q", name)
	}

	var me *ManualError
	if _, err := s.RecordGasto(ctx, approver, true, "2026-12-15", g); !errors.As(err, &me) {
		t.Errorf("the same folio fiscal twice: %v", err)
	}
	for name, bad := range map[string]NewGasto{
		"no categoría": {XML: g.XML, PagadoCon: PagoEfectivo},
		"no pago":      {XML: g.XML, Categoria: "otros"},
		"no XML":       {Categoria: "otros", PagadoCon: PagoEfectivo},
		"not a CFDI":   {XML: []byte("<x/>"), Categoria: "otros", PagadoCon: PagoEfectivo},
	} {
		if _, err := s.RecordGasto(ctx, vendedor, false, "2026-12-15", bad); !errors.As(err, &me) {
			t.Errorf("%s: %v", name, err)
		}
	}

	// November is closed on 15 December: only an approver uploads to it, approved at once.
	nov := NewGasto{XML: []byte(gastoXML("eeeeeeee-1111-2222-3333-444444444444", "2026-11-28", "PUE", "01", "G03")),
		Categoria: "casetas", PagadoCon: PagoEfectivo}
	if _, err := s.RecordGasto(ctx, vendedor, false, "2026-12-15", nov); !errors.Is(err, ErrMonthClosed) {
		t.Errorf("closed month, vendedor: %v", err)
	}
	if _, err := s.RecordGasto(ctx, vendedor, false, "2026-11-30", nov); err != nil {
		t.Errorf("open on its last day: %v", err)
	}
	if _, err := s.db.ExecContext(ctx, `DELETE FROM gasto_eventos WHERE gasto_id = (SELECT id FROM gastos WHERE uuid = 'EEEEEEEE-1111-2222-3333-444444444444');
		DELETE FROM gastos WHERE uuid = 'EEEEEEEE-1111-2222-3333-444444444444'`); err != nil {
		t.Fatal(err)
	}
	nid, err := s.RecordGasto(ctx, approver, true, "2026-12-15", nov)
	if err != nil {
		t.Fatalf("closed month, approver: %v", err)
	}
	if n, _ := s.GastoByID(ctx, nid); n.Status != GastoAprobado || n.PDFName != "" {
		t.Errorf("approver's gasto: %+v", n)
	}
	if list, err := s.ListGastos(ctx, "2026-12"); err != nil || len(list) != 1 || list[0].ID != id || list[0].CreatedByName == "" {
		t.Errorf("December: %+v, %v", list, err)
	}
	if !MonthClosed("2026-11", "2026-12-01") || MonthClosed("2026-11", "2026-11-30") || MonthClosed("2026-12", "2026-12-31") {
		t.Error("MonthClosed")
	}
}
