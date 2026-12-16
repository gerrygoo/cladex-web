package avisos

import (
	"context"
	"strings"
	"testing"

	"github.com/gerrygoo/cladex-web/internal/store"
)

// TestCierreComplementos covers #100 A.9: on the last 3 días hábiles of the month at 9:00,
// admins with the aviso on get the month's supplier payments without complemento — in
// December 2026 (25 Navidad) the 29, 30 and 31; in January 2027 with Friday 29 marked
// inhábil, the 26, 27 and 28.
func TestCierreComplementos(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	f.s.SetUserAvisos(ctx, f.gerry, store.RoleAdmin, []string{store.AvisoComplementoCierre})
	f.s.SetUserAvisos(ctx, f.ana, store.RoleVendedor, []string{store.AvisoComplementoCierre}) // not offered to her
	f.exec(t, `INSERT INTO purchase_orders (id, project_id, quote_id, status, number, seq, document, created_by, total)
		SELECT 50, project_id, id, 'confirmada', 'OC-QA0001-011126', 1, '{}', ?, 100000 FROM quotes WHERE project_id = ?`, f.gerry, f.project)
	f.exec(t, `INSERT INTO supplier_payables (id, purchase_order_id) VALUES (7, 50)`)
	f.exec(t, `INSERT INTO supplier_invoices (payable_id, uuid, folio, issued_on, emisor_rfc, emisor_nombre, receptor_rfc,
		metodo_pago, moneda, subtotal, iva, retenciones, total, xml, created_by)
		VALUES (7, 'U1', 'B-77', '2026-11-01', 'CAR191126QX6', 'CABLE ANTI ROBO', 'CLA', 'PPD', 'MXN', 0, 0, 0, 100000, '<x/>', ?)`, f.gerry)
	// One payment in November (already past its day 5: not this aviso's), one in December
	// and one in January.
	f.exec(t, `INSERT INTO supplier_payments (payable_id, amount, paid_on, forma_pago, created_by) VALUES
		(7, 40000, '2026-11-20', '03', ?), (7, 10000, '2026-12-02', '03', ?), (7, 5000, '2027-01-11', '03', ?)`, f.gerry, f.gerry, f.gerry)

	sent := func(dayText string) bool {
		t.Helper()
		_, got := f.handle(t, f.svc.HandleCierre, store.Job{Payload: `{"day":"` + dayText + `"}`}, dayText+"T09:00")
		if len(got[f.ana]) != 0 {
			t.Errorf("%s: a vendedor got it", dayText)
		}
		return len(got[f.gerry]) == 1
	}
	type run struct {
		day  string
		want bool
	}
	for _, r := range []run{{"2026-12-24", false}, {"2026-12-28", false}, {"2026-12-29", true}, {"2026-12-30", true}, {"2026-12-31", true}} {
		if d, want := r.day, r.want; sent(d) != want {
			t.Errorf("December %s sent = %v", d, !want)
		}
	}
	var body string
	f.raw.QueryRow(`SELECT body_text FROM notifications WHERE user_id = ? ORDER BY id DESC LIMIT 1`, f.gerry).Scan(&body)
	for _, want := range []string{"1 pago a proveedores de este mes no tiene su complemento de pago", "a más tardar el 05/01/2027",
		"CABLE ANTI ROBO · OC-QA0001-011126 · proyecto QA0001 · factura B-77 · pago de $100.00 MXN del 02/12/2026 · límite 05/01/2027",
		"https://cotizador.example/proyectos/QA0001/ordenes-de-compra/50#cuenta-por-pagar"} {
		if !strings.Contains(body, want) {
			t.Errorf("aviso lacks %q:\n%s", want, body)
		}
	}
	if strings.Contains(body, "$400.00") || strings.Contains(body, "$50.00") {
		t.Error("only December's payment belongs in December's aviso")
	}

	// January 2027 with Friday 29 marked inhábil.
	if err := f.s.SetDayNonWorking(ctx, "2027-01-29", true, "Puente", f.gerry); err != nil {
		t.Fatal(err)
	}
	for _, r := range []run{{"2027-01-25", false}, {"2027-01-26", true}, {"2027-01-27", true}, {"2027-01-28", true}} {
		if d, want := r.day, r.want; sent(d) != want {
			t.Errorf("January %s sent = %v", d, !want)
		}
	}
	// Each run queues the next weekday; one that runs late sends nothing.
	if k := f.jobs.keys[len(f.jobs.keys)-1]; k != "2027-01-29" {
		t.Errorf("next run queued for %s", k)
	}
	if result, got := f.handle(t, f.svc.HandleCierre, store.Job{Payload: `{"day":"2026-12-31"}`}, "2026-12-31T15:00"); len(got) != 0 || !strings.Contains(result, "tarde") {
		t.Errorf("late: %q %v", result, got)
	}
}

func TestNextWeekday(t *testing.T) {
	for in, want := range map[string]string{"2026-12-19": "2026-12-21", "2026-12-21": "2026-12-21", "2026-12-20": "2026-12-21"} {
		d := mustDay(in)
		if got := nextWeekday(d).Format(dayLayout); got != want {
			t.Errorf("nextWeekday(%s) = %s, want %s", in, got, want)
		}
	}
}
