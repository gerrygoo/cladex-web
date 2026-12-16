package store

import (
	"context"
	"errors"
	"strings"
	"testing"
)

// facturaGasto builds a gasto's CFDI for the validation tests; its zero value is a valid
// $580.00 gasolina factura to Cladex, PUE, G03, paid by tarjeta de débito.
type facturaGasto struct {
	uuid, cp, metodo, forma, uso, total, emisor, relacionado string
}

func (f facturaGasto) xml() []byte {
	def := func(v, d string) string {
		if v == "" {
			return d
		}
		return v
	}
	rel := ""
	if f.relacionado != "" {
		rel = `<cfdi:CfdiRelacionados TipoRelacion="04"><cfdi:CfdiRelacionado UUID="` + f.relacionado + `"/></cfdi:CfdiRelacionados>`
	}
	total := def(f.total, "580.00")
	return []byte(`<?xml version="1.0" encoding="UTF-8"?>
<cfdi:Comprobante xmlns:cfdi="http://www.sat.gob.mx/cfd/4" xmlns:tfd="http://www.sat.gob.mx/TimbreFiscalDigital" Version="4.0" Fecha="` + MexicoCityToday() + `T08:00:00" FormaPago="` + def(f.forma, "28") + `" SubTotal="` + total + `" Moneda="MXN" Total="` + total + `" TipoDeComprobante="I" Exportacion="01" MetodoPago="` + def(f.metodo, "PUE") + `" LugarExpedicion="76000" Sello="a" NoCertificado="1">
  ` + rel + `
  <cfdi:Emisor Rfc="` + def(f.emisor, "GAS010101AB1") + `" Nombre="GASOLINERA QRO" RegimenFiscal="601"/>
  <cfdi:Receptor Rfc="CLA260326Q19" Nombre="CLADEX" DomicilioFiscalReceptor="` + def(f.cp, "52930") + `" RegimenFiscalReceptor="601" UsoCFDI="` + def(f.uso, "G03") + `"/>
  <cfdi:Conceptos><cfdi:Concepto Descripcion="Gasolina" Importe="` + total + `"/></cfdi:Conceptos>
  <cfdi:Complemento><tfd:TimbreFiscalDigital Version="1.1" UUID="` + f.uuid + `" FechaTimbrado="2026-12-01T08:01:00"/></cfdi:Complemento>
</cfdi:Comprobante>`)
}

// #96 §3, its criterios de aceptación one by one.
func TestGastoValidation(t *testing.T) {
	ctx := context.Background()
	s := newTestStore(t)
	_, user := projectFixture(t, s)
	if _, err := s.db.ExecContext(ctx, `INSERT OR REPLACE INTO settings (key, value) VALUES ('emisor_nombre', 'CLADEX'), ('emisor_cp', '52930')`); err != nil {
		t.Fatal(err)
	}
	today := MexicoCityToday()
	upload := func(f facturaGasto, pagadoCon string) (int64, error) {
		t.Helper()
		return s.RecordGasto(ctx, user, false, today, NewGasto{XML: f.xml(), Categoria: "gasolina", PagadoCon: pagadoCon})
	}
	pendientes := func() (open, done []Pendiente) {
		t.Helper()
		open, err := s.OpenPendientes(ctx, user)
		if err != nil {
			t.Fatal(err)
		}
		var all []Pendiente
		rows, _ := s.db.QueryContext(ctx, `SELECT body FROM pendientes WHERE user_id = ? AND completed_at IS NOT NULL`, user)
		for rows.Next() {
			var p Pendiente
			rows.Scan(&p.Body)
			all = append(all, p)
		}
		rows.Close()
		return open, all
	}
	count := func(q string, args ...any) int {
		t.Helper()
		var n int
		if err := s.db.QueryRowContext(ctx, q, args...).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}

	// a) Cladex's código postal wrong: not saved, and an urgent pendiente with the reason.
	_, err := upload(facturaGasto{uuid: "a1", cp: "64000"}, PagoDebitoPersonal)
	var refused *GastoRefused
	if !errors.As(err, &refused) || len(refused.Motivos) != 1 ||
		refused.Motivos[0] != `El código postal de CLADEX viene mal: dice "64000"; debe ser "52930".` {
		t.Fatalf("wrong CP: %v", err)
	}
	if n := count(`SELECT COUNT(*) FROM gastos`); n != 0 {
		t.Fatalf("%d gastos saved", n)
	}
	open, _ := pendientes()
	if len(open) != 1 || open[0].Priority != PriorityMuyAlta ||
		!strings.HasPrefix(open[0].Body, "Pedir refacturación: El código postal de CLADEX viene mal") ||
		!strings.Contains(open[0].Body, "Factura de GASOLINERA QRO") || !strings.Contains(open[0].Body, "$580.00 MXN") {
		t.Fatalf("pendientes: %+v", open)
	}

	// b) P.P.D.: not saved either.
	if _, err := upload(facturaGasto{uuid: "b1", metodo: "PPD", emisor: "OTR010101AB1", total: "99.00"}, PagoDebitoPersonal); !errors.As(err, &refused) ||
		refused.Motivos[0] != "Viene en PPD; debe ser PUE." {
		t.Fatalf("PPD: %v", err)
	}

	// The corrected factura of a) (same emisor, same total) completes its pendiente.
	if _, err := upload(facturaGasto{uuid: "a2"}, PagoDebitoPersonal); err != nil {
		t.Fatalf("corrected: %v", err)
	}
	open, done := pendientes()
	if len(open) != 1 || !strings.Contains(open[0].Body, "PPD") || len(done) != 1 || !strings.Contains(done[0].Body, "código postal") {
		t.Errorf("after the corrected factura: open %+v, done %+v", open, done)
	}

	// c) G01: it waits for a confirmation; uploaded anyway it is marked and saved.
	_, err = upload(facturaGasto{uuid: "c1", uso: "G01", emisor: "RES010101AB1", total: "350.00"}, PagoDebitoCladex)
	var confirm *GastoNeedsConfirm
	if !errors.As(err, &confirm) || confirm.Motivo != "El uso de CFDI es G01; debe ser G03." {
		t.Fatalf("G01: %v", err)
	}
	if ng, err := s.IntentoPorConfirmarOf(ctx, user+1, confirm.IntentoID); err != nil || ng != nil {
		t.Errorf("someone else's intento: %v, %v", ng, err)
	}
	ng, err := s.IntentoPorConfirmarOf(ctx, user, confirm.IntentoID)
	if err != nil || ng == nil || !ng.UsoConfirmed || ng.Categoria != "gasolina" || ng.PagadoCon != PagoDebitoCladex {
		t.Fatalf("intento: %+v, %v", ng, err)
	}
	cid, err := s.RecordGasto(ctx, user, false, today, *ng)
	if err != nil {
		t.Fatalf("uploaded anyway: %v", err)
	}
	if g, _ := s.GastoByID(ctx, cid); !g.SinRefacturar || g.Refacturacion != "" {
		t.Errorf("uploaded anyway: %+v", g)
	}
	if _, err := s.RecordGasto(ctx, user, false, today, *ng); err == nil {
		t.Error("the same intento uploaded twice")
	}
	// … or cancelled, it becomes a refacturación.
	_, err = upload(facturaGasto{uuid: "c2", uso: "G01", emisor: "HOT010101AB1", total: "1200.00"}, PagoDebitoCladex)
	if !errors.As(err, &confirm) {
		t.Fatalf("G01 again: %v", err)
	}
	if err := s.CancelIntento(ctx, user, confirm.IntentoID); err != nil {
		t.Fatal(err)
	}
	if err := s.CancelIntento(ctx, user, confirm.IntentoID); !errors.Is(err, ErrBadTransition) {
		t.Errorf("cancelled twice: %v", err)
	}
	if open, _ := pendientes(); len(open) != 2 || !strings.Contains(open[0].Body+open[1].Body, "El uso de CFDI es G01; debe ser G03.") {
		t.Errorf("after cancelling: %+v", open)
	}

	// d) Paid with débito, the factura says crédito: saved, with its refacturación.
	did, err := upload(facturaGasto{uuid: "d1", forma: "04", emisor: "CAS010101AB1", total: "9000.00"}, PagoDebitoPersonal)
	if err != nil {
		t.Fatalf("forma mismatch: %v", err)
	}
	g, _ := s.GastoByID(ctx, did)
	if g.Refacturacion != "La factura dice tarjeta de crédito; pagaste con tarjeta de débito personal." {
		t.Errorf("refacturación = %q", g.Refacturacion)
	}
	// The refacturación replaces it, through CfdiRelacionados, though the total changed.
	nid, err := upload(facturaGasto{uuid: "d2", forma: "28", emisor: "CAS010101AB1", total: "8999.00", relacionado: "D1"}, PagoDebitoPersonal)
	if err != nil {
		t.Fatal(err)
	}
	if n := count(`SELECT COUNT(*) FROM gastos WHERE id = ? AND replaced_by = ?`, did, nid); n != 1 {
		t.Error("the old gasto isn't replaced")
	}
	list, _ := s.ListGastos(ctx, today[:7])
	for _, l := range list {
		if l.ID == did {
			t.Error("a replaced gasto is listed")
		}
	}
	if n := count(`SELECT COUNT(*) FROM pendientes WHERE user_id = ? AND completed_at IS NULL AND body LIKE '%tarjeta de crédito%'`, user); n != 0 {
		t.Error("the forma pendiente is still open")
	}

	// Efectivo: $9,000 possibly not deductible, a $150 caseta not.
	if (Gasto{PagadoCon: PagoEfectivo, Total: 900_000}).PossiblyNotDeductible() != true ||
		(Gasto{PagadoCon: PagoEfectivo, Total: 15_000}).PossiblyNotDeductible() ||
		(Gasto{PagadoCon: PagoTransferencia, FormaPago: "03", Total: 900_000}).PossiblyNotDeductible() {
		t.Error("PossiblyNotDeductible")
	}

	// f) Cancelled before the SAT: refused, nothing kept.
	var me *ManualError
	if _, err := s.RecordGasto(ctx, user, false, today, NewGasto{XML: facturaGasto{uuid: "f1"}.xml(), Categoria: "otros",
		PagadoCon: PagoDebitoCladex, SAT: SATCheck{Estado: SATCancelado}}); !errors.As(err, &me) || !strings.Contains(me.Msg, "cancelada ante el SAT") {
		t.Errorf("cancelled: %v", err)
	}
	if n := count(`SELECT COUNT(*) FROM gasto_intentos WHERE uuid = 'F1'`); n != 0 {
		t.Error("a cancelled factura kept as intento")
	}
}
