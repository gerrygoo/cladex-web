package views

import (
	"strings"
	"testing"
	"time"

	"github.com/gerrygoo/cladex-web/internal/money"
	"github.com/gerrygoo/cladex-web/internal/store"
)

func day(s string) time.Time {
	t, err := time.Parse("2006-01-02", s)
	if err != nil {
		panic(err)
	}
	return t
}

// opsFixture is the issue's QCCA0061: one O.C. to PROVEEDOR DE PRUEBA 2, confirmed
// Monday 4/01/2027 with 5 to 10 días hábiles, its factura P.P.D. due on dueOn with a
// payment made on paidOn and no complemento, and the client invoiced on credit.
func opsFixture(dueOn, paidOn string) OpsInput {
	sup := int64(7)
	po := store.PurchaseOrder{ID: 21, Number: "OC-QCCA0061-021226", Status: store.POConfirmada, SupplierID: &sup,
		SupplierName: "PROVEEDOR DE PRUEBA 2", Currency: "MXN", Subtotal: 100_000_00,
		LeadMinDays: 5, LeadMaxDays: 10, FirstConfirmedAt: "2027-01-04T18:00:00.000Z"}
	pa := store.Payable{ID: 3, PurchaseOrderID: 21, PONumber: po.Number, POStatus: store.POConfirmada, POCurrency: "MXN",
		POTotal: 116_000_00, SupplierName: po.SupplierName, SupplierRFC: "PPR010101AB1", DueOnSet: dueOn,
		Paid: 104_116_96, Invoice: &store.SupplierInvoice{Moneda: "MXN", MetodoPago: "PPD", Subtotal: 100_000_00, Total: 116_000_00,
			EmisorRFC: "PPR010101AB1", EmisorNombre: "PROVEEDOR DE PRUEBA 2"}}
	p := store.Project{Folio: "QCCA0061", Name: "Ampliación bodega", CustomerName: "PRUEBA Xenon Industrial", Status: store.StageEnCurso,
		Subtotal: 150_000_00, Profit: 50_000_00}
	p.States.Facturacion = store.FacturacionPendienteComplemento
	p.States.DueOn = "2027-02-13"
	rc := &store.Receivable{Project: p, Currency: "MXN"}
	rc.Total, rc.States.Paid = 221_445_18, 0
	return OpsInput{
		Project: p, Orders: []store.PurchaseOrder{po}, Payables: map[int64]store.Payable{21: pa},
		Deliveries:       map[int64]*store.Delivery{},
		SupplierPayments: map[int64][]store.SupplierPayment{3: {{Amount: money.Centavos(104_116_96), PaidOn: paidOn}}},
		SupplierEFOS:     map[int64]store.EFOSCheck{}, SupplierRFC: map[int64]string{7: "PPR010101AB1"},
		Dismissed: map[string]bool{}, Receivable: rc, Cal: store.OfficialCalendar(2026, 2028),
	}
}

func kinds(r OpsRow) string {
	var out []string
	for _, l := range r.Lines {
		out = append(out, l.Kind+":"+l.Priority)
	}
	return strings.Join(out, " ")
}

func TestBuildOpsRow(t *testing.T) {
	// 21/01/2027: the payment fell due 18/01 (3 days ago), the delivery is 3 días hábiles
	// past 18/01, the complemento of the 14/12 payment was due 5/01, the cobro is due
	// 13/02 (more than a week away).
	in := opsFixture("2027-01-18", "2026-12-14")
	in.Today = day("2027-01-21")
	r := BuildOpsRow(in)
	want := "pago_proveedor:muy_alta complemento_proveedor:muy_alta entrega_atrasada:alta cobro:media"
	if got := kinds(r); got != want {
		t.Errorf("lines = %s\nwant    %s", got, want)
	}
	if r.Priority() != store.PriorityMuyAlta {
		t.Errorf("row = %s", r.Priority())
	}
	texts := []string{
		"Pagar a PROVEEDOR DE PRUEBA 2 $11,883.04 MXN · OC-QCCA0061-021226 · vencido hace 3 días",
		"Complemento de PROVEEDOR DE PRUEBA 2 · pago de $104,116.96 del 14/12/2026 · límite 05/01/2027",
		"Entrega atrasada · OC-QCCA0061-021226 · tiempo de entrega 5 a 10 días hábiles · máximo 18/01/2027 · 3 días hábiles de atraso",
		"Cobrar $221,445.18 MXN · vence el 13/02/2027",
	}
	for i, l := range r.Lines {
		if l.Text != texts[i] {
			t.Errorf("line %d = %q\nwant      %q", i+1, l.Text, texts[i])
		}
	}
	if r.Lines[0].Link != "/proyectos/QCCA0061/ordenes-de-compra/21#cuenta-por-pagar" {
		t.Errorf("link = %q", r.Lines[0].Link)
	}

	// A supplier payment due in 5 days goes first even over a Muy alta line; due later, it
	// is Baja and goes by priority.
	in = opsFixture("2027-01-26", "2027-01-11")
	in.Today = day("2027-01-21")
	in.Cal = store.OfficialCalendar(2026, 2028)
	if got := kinds(BuildOpsRow(in)); !strings.HasPrefix(got, "pago_proveedor:alta ") {
		t.Errorf("due in 5 days: %s", got)
	}
	in = opsFixture("2027-02-26", "2027-01-11")
	in.Today = day("2027-01-12") // within the delivery window: no delivery line… but marcar entrega
	got := kinds(BuildOpsRow(in))
	if !strings.Contains(got, "pago_proveedor:baja") || strings.HasPrefix(got, "pago_proveedor") || strings.Contains(got, "entrega_atrasada") {
		t.Errorf("due later: %s", got)
	}

	// The supplier complemento: Baja during the month, Alta in its last 3 días hábiles
	// (December 2026: 29, 30, 31) and after, Muy alta from the 5th.
	for today, want := range map[string]string{"2026-12-28": "baja", "2026-12-29": "alta", "2027-01-04": "alta", "2027-01-05": "muy_alta"} {
		in = opsFixture("2027-03-01", "2026-12-14")
		in.Today = day(today)
		var pr string
		for _, l := range BuildOpsRow(in).Lines {
			if l.Kind == OpsComplementoPrv {
				pr = l.Priority
			}
		}
		if pr != want {
			t.Errorf("complemento on %s = %s, want %s", today, pr, want)
		}
	}

	// Delivery: Alta 1 to 4 días hábiles late, Muy alta from 5; a single number counts
	// from its minimum; delivered or without a tiempo de entrega, only Marcar la entrega.
	for today, want := range map[string]string{"2027-01-18": "marcar_entrega:media", "2027-01-19": "entrega_atrasada:alta",
		"2027-01-22": "entrega_atrasada:alta", "2027-01-25": "entrega_atrasada:muy_alta"} {
		in = opsFixture("2027-03-01", "2027-01-11")
		in.Today = day(today)
		if got := kinds(BuildOpsRow(in)); !strings.Contains(got, want) {
			t.Errorf("delivery on %s: %s, want %s", today, got, want)
		}
	}
	in = opsFixture("2027-03-01", "2027-01-11")
	in.Orders[0].LeadMaxDays, in.Today = 0, day("2027-01-12")
	if got := kinds(BuildOpsRow(in)); !strings.Contains(got, "entrega_atrasada:alta") {
		t.Errorf("5 días hábiles, on 12/01: %s", got)
	}
	in.Deliveries[21] = &store.Delivery{DeliveredOn: "2027-01-12"}
	if got := kinds(BuildOpsRow(in)); strings.Contains(got, "entrega") {
		t.Errorf("delivered: %s", got)
	}

	// Lista negra: Muy alta, gone once dismissed at that status, back at another.
	in = opsFixture("2027-03-01", "2027-01-11")
	in.Today = day("2027-01-12")
	in.SupplierEFOS[7] = store.EFOSCheck{Checked: true, Status: store.EFOSPresunto}
	r = BuildOpsRow(in)
	if r.Lines[0].Kind != OpsListaNegra || r.Lines[0].Priority != store.PriorityMuyAlta || r.Lines[0].RFC != "PPR010101AB1" {
		t.Errorf("lista negra = %+v", r.Lines[0])
	}
	in.Dismissed[store.EFOSDismissalKey("PPR010101AB1", store.EFOSPresunto)] = true
	if got := kinds(BuildOpsRow(in)); strings.Contains(got, OpsListaNegra) {
		t.Errorf("dismissed: %s", got)
	}
	in.SupplierEFOS[7] = store.EFOSCheck{Checked: true, Status: store.EFOSDefinitivo}
	if got := kinds(BuildOpsRow(in)); !strings.Contains(got, OpsListaNegra) {
		t.Errorf("now definitivo: %s", got)
	}

	// Cobro: Alta within 7 days, Muy alta overdue, Media for contado; none once paid.
	for today, want := range map[string]string{"2027-02-06": "cobro:alta", "2027-02-14": "cobro:muy_alta"} {
		in = opsFixture("2027-03-01", "2027-01-11")
		in.Today = day(today)
		if got := kinds(BuildOpsRow(in)); !strings.Contains(got, want) {
			t.Errorf("cobro on %s: %s", today, got)
		}
	}
	in.Receivable.States.DueOn = ""
	if got := kinds(BuildOpsRow(in)); !strings.Contains(got, "cobro:media") {
		t.Errorf("contado: %s", got)
	}
	in.Receivable = nil
	if got := kinds(BuildOpsRow(in)); strings.Contains(got, "cobro") {
		t.Errorf("paid: %s", got)
	}

	// No O.C. yet, not invoiced: generate the O.C. and timbrar.
	in = opsFixture("2027-03-01", "2027-01-11")
	in.Orders, in.Payables, in.Receivable, in.Today = nil, nil, nil, day("2027-01-12")
	in.Project.States.Facturacion = store.FacturacionPendiente
	if got := kinds(BuildOpsRow(in)); got != "generar_oc:media timbrar:media" {
		t.Errorf("nothing yet: %s", got)
	}
	// Supplier factura missing; a client payment of a P.P.D. factura without complemento.
	in = opsFixture("2027-03-01", "2027-01-11")
	in.Today = day("2027-01-12")
	pa := in.Payables[21]
	pa.Invoice = nil
	in.Payables[21] = pa
	in.Payments = []store.Payment{{Amount: 50_000_00, PaidOn: "2027-01-10"}}
	got = kinds(BuildOpsRow(in))
	if !strings.Contains(got, "factura_proveedor:media") || !strings.Contains(got, "complemento_cliente:media") || strings.Contains(got, "pago_proveedor") {
		t.Errorf("missing factura: %s", got)
	}
}
