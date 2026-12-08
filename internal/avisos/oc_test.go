package avisos

import (
	"context"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gerrygoo/cladex-web/internal/store"
)

func TestSupplierSlots(t *testing.T) {
	loc := MexicoCity()
	for in, want := range map[string]string{
		"2026-11-12T10:00": "2026-11-12T11:00 2026-11-12T13:00 2026-11-12T18:00", // Thursday morning
		"2026-11-12T14:59": "2026-11-12T15:59 2026-11-12T17:59 2026-11-12T18:00",
		"2026-11-12T15:00": "2026-11-12T16:00 2026-11-12T17:00", // from 15:00: two
		"2026-11-12T17:00": "2026-11-12T18:00 2026-11-12T19:00", // Emilio's example
		"2026-11-12T18:30": "2026-11-13T09:00 2026-11-13T11:00 2026-11-13T18:00", // evening → next morning
		"2026-11-12T06:00": "2026-11-12T09:00 2026-11-12T11:00 2026-11-12T18:00", // before 8:00
		"2026-11-13T19:00": "2026-11-16T09:00 2026-11-16T11:00 2026-11-16T18:00", // Friday night → Monday
		"2026-11-14T11:00": "2026-11-16T09:00 2026-11-16T11:00 2026-11-16T18:00", // Saturday
	} {
		at, _ := time.ParseInLocation(slotLayout, in, loc)
		var got []string
		for _, s := range supplierSlots(at, loc) {
			got = append(got, s.Format(slotLayout))
		}
		if strings.Join(got, " ") != want {
			t.Errorf("supplierSlots(%s) = %v, want %s", in, got, want)
		}
	}
}

// ocFixture is the seguimiento fixture with QA0001's client O.C. received on Thursday
// 2026-11-12 at 10:00, Mexico City. Gerardo (admin) has C and F on; Ana (vendedor) asked
// for both, and only C took.
func ocFixture(t *testing.T) *fixture {
	t.Helper()
	f := newFixture(t)
	ctx := context.Background()
	if err := f.s.SetUserAvisos(ctx, f.gerry, store.RoleAdmin, []string{store.AvisoOCRecibida, store.AvisoOCProveedor}); err != nil {
		t.Fatal(err)
	}
	if err := f.s.SetUserAvisos(ctx, f.ana, store.RoleVendedor, []string{store.AvisoOCRecibida, store.AvisoOCProveedor}); err != nil {
		t.Fatal(err)
	}
	if err := f.s.ReceiveOC(ctx, f.project, f.ana, store.OC{Number: "77", Date: "2026-11-12"},
		&store.NewFile{Filename: "oc.pdf", ContentType: "application/pdf", Data: []byte("%PDF")}, ""); err != nil {
		t.Fatal(err)
	}
	f.received(t, "2026-11-12T16:00:00.000Z")
	return f
}

// received records, as the audit trail would, that the client O.C. was received at at.
func (f *fixture) received(t *testing.T, at string) {
	t.Helper()
	f.exec(t, `INSERT INTO audit_log (table_name, row_key, op, old_values, new_values, at)
		VALUES ('projects', ?, 'update', '{"status":"prospecto"}', '{"status":"en_curso"}', ?)`, f.project, at)
}

// handle runs one of the service's handlers as if at local (Mexico City) and returns its
// result and the notifications it queued, by user.
func (f *fixture) handle(t *testing.T, h func(context.Context, store.Job) (string, error), job store.Job, local string) (string, map[int64][]string) {
	t.Helper()
	at, err := time.ParseInLocation(slotLayout, local, f.svc.loc)
	if err != nil {
		t.Fatal(err)
	}
	f.svc.now = func() time.Time { return at }
	var before int
	f.raw.QueryRow(`SELECT COALESCE(MAX(id), 0) FROM notifications`).Scan(&before)
	result, err := h(context.Background(), job)
	if err != nil {
		t.Fatalf("%s at %s: %v", job.Payload, local, err)
	}
	rows, err := f.raw.Query(`SELECT user_id, subject FROM notifications WHERE id > ?`, before)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	got := map[int64][]string{}
	for rows.Next() {
		var id int64
		var subject string
		rows.Scan(&id, &subject)
		got[id] = append(got[id], subject)
	}
	return result, got
}

func TestOCRecibida(t *testing.T) {
	f := ocFixture(t)
	var payload string
	if err := f.raw.QueryRow(`SELECT payload FROM jobs WHERE kind = ?`, OCJobKind).Scan(&payload); err != nil {
		t.Fatalf("receiving the O.C. queued no aviso job: %v", err)
	}
	job := store.Job{Kind: OCJobKind, Payload: payload}

	_, got := f.handle(t, f.svc.HandleOC, job, "2026-11-12T10:00")
	if len(got) != 2 || got[f.gerry][0] != "Orden colocada 100%: QA0001 · EMSA" || len(got[f.ana]) != 1 {
		t.Errorf("C queued %v, want one each for Gerardo and Ana", got)
	}
	var body string
	f.raw.QueryRow(`SELECT body_text FROM notifications WHERE user_id = ?`, f.gerry).Scan(&body)
	for _, want := range []string{"Hola, Gerardo.", "orden colocada al 100%", "O.C. del cliente 77 del 12/11/2026",
		"Siguiente paso: generar y mandar la orden de compra al proveedor.", "https://cotizador.example/proyectos/QA0001"} {
		if !strings.Contains(body, want) {
			t.Errorf("C lacks %q:\n%s", want, body)
		}
	}
	if len(f.jobs.keys) != 3 {
		t.Errorf("F reminders queued: %v, want 3", f.jobs.keys)
	}
	// A retried job doesn't send twice.
	if result, got := f.handle(t, f.svc.HandleOC, job, "2026-11-12T10:01"); len(got) != 0 || !strings.Contains(result, "ya se había enviado") {
		t.Errorf("retry: %q %v", result, got)
	}
}

func TestOCProveedor(t *testing.T) {
	f := ocFixture(t)
	step := func(n int, runAt string) store.Job {
		return store.Job{Kind: SupplierJobKind, RunAt: runAt,
			Payload: `{"project_id":` + itoa(f.project) + `,"received_at":"2026-11-12T16:00:00Z","step":` + itoa(int64(n)) + `}`}
	}

	// Without a supplier O.C. at all, the 11:00 reminder goes, only to the admin.
	_, got := f.handle(t, f.svc.HandleSupplier, step(1, "2026-11-12T17:00:00.000Z"), "2026-11-12T11:00")
	if len(got) != 1 || got[f.gerry][0] != "O.C. al proveedor sin enviar: QA0001 · EMSA" {
		t.Errorf("step 1 queued %v, want one for Gerardo", got)
	}
	if result, got := f.handle(t, f.svc.HandleSupplier, step(1, "2026-11-12T17:00:00.000Z"), "2026-11-12T11:05"); len(got) != 0 || !strings.Contains(result, "ya se había") {
		t.Errorf("step 1 again: %q %v", result, got)
	}
	// A draft isn't sent yet.
	f.exec(t, `INSERT INTO purchase_orders (project_id, quote_id, created_by) SELECT id, (SELECT MAX(id) FROM quotes), ? FROM projects`, f.ana)
	if _, got := f.handle(t, f.svc.HandleSupplier, step(2, "2026-11-12T19:00:00.000Z"), "2026-11-12T13:00"); len(got) != 1 {
		t.Errorf("with a draft, step 2 queued %v", got)
	}
	// Confirmed: the rest stop.
	f.exec(t, `UPDATE purchase_orders SET status = 'confirmada', number = 'OC-1', seq = 1, document = '{}'`)
	if result, got := f.handle(t, f.svc.HandleSupplier, step(3, "2026-11-13T00:00:00.000Z"), "2026-11-12T18:00"); len(got) != 0 || !strings.Contains(result, "ya está confirmada") {
		t.Errorf("once confirmed: %q %v", result, got)
	}
	// Nor for an O.C. received again after being undone: that one has its own.
	f.exec(t, `DELETE FROM purchase_orders`)
	f.received(t, "2026-11-12T20:00:00.000Z")
	if result, got := f.handle(t, f.svc.HandleSupplier, step(3, "2026-11-13T00:00:00.000Z"), "2026-11-12T18:00"); len(got) != 0 || !strings.Contains(result, "con esa orden") {
		t.Errorf("after a new receipt: %q %v", result, got)
	}
}

func TestResumenPerdidos(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	f.s.SetUserAvisos(ctx, f.ana, store.RoleVendedor, []string{store.AvisoResumenPerdidos})
	if err := f.s.LoseProject(ctx, f.project, f.ana, store.StageProspecto, "Compró con otro proveedor."); err != nil {
		t.Fatal(err)
	}
	f.exec(t, `UPDATE projects SET lost_at = '2026-10-20T18:00:00.000Z', name = 'Capuchinas'`)
	job := store.Job{Kind: PerdidosJobKind, Payload: `{"month":"2026-11"}`}

	// November 1st 2026 is a Sunday: the summary is on Monday the 2nd at 9:00.
	if got := perdidosSlot(time.Date(2026, 11, 1, 0, 0, 0, 0, f.svc.loc), f.svc.loc).Format(slotLayout); got != "2026-11-02T09:00" {
		t.Errorf("perdidosSlot = %s", got)
	}
	_, got := f.handle(t, f.svc.HandlePerdidos, job, "2026-11-02T09:00")
	if len(got) != 1 || got[f.ana][0] != "Proyectos perdidos en octubre de 2026" {
		t.Fatalf("queued %v", got)
	}
	var body string
	f.raw.QueryRow(`SELECT body_text FROM notifications WHERE user_id = ?`, f.ana).Scan(&body)
	for _, want := range []string{"En octubre de 2026 se perdieron 1 proyecto", "QA0001 · Capuchinas · EMSA · vendedor Ana",
		"Motivo: Compró con otro proveedor.", "https://cotizador.example/proyectos/QA0001"} {
		if !strings.Contains(body, want) {
			t.Errorf("summary lacks %q:\n%s", want, body)
		}
	}
	if f.jobs.keys[len(f.jobs.keys)-1] != "2026-12" {
		t.Errorf("next summary queued: %v", f.jobs.keys)
	}
	if result, got := f.handle(t, f.svc.HandlePerdidos, job, "2026-11-02T09:05"); len(got) != 0 || !strings.Contains(result, "ya se había") {
		t.Errorf("again: %q %v", result, got)
	}

	// A month with none says so; one that runs too late sends nothing.
	_, got = f.handle(t, f.svc.HandlePerdidos, store.Job{Payload: `{"month":"2026-12"}`}, "2026-12-01T09:00")
	var none string
	f.raw.QueryRow(`SELECT body_text FROM notifications ORDER BY id DESC LIMIT 1`).Scan(&none)
	if len(got) != 1 || !strings.Contains(none, "En noviembre de 2026 no se perdió ningún proyecto.") {
		t.Errorf("empty month: %v\n%s", got, none)
	}
	if result, got := f.handle(t, f.svc.HandlePerdidos, store.Job{Payload: `{"month":"2027-01"}`}, "2027-01-08T09:00"); len(got) != 0 || !strings.Contains(result, "tarde") {
		t.Errorf("late: %q %v", result, got)
	}
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }

func TestComplementosProveedor(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	// Only admins get it: Ana asked and didn't.
	f.s.SetUserAvisos(ctx, f.gerry, store.RoleAdmin, []string{store.AvisoComplementoProveedor})
	f.s.SetUserAvisos(ctx, f.ana, store.RoleVendedor, []string{store.AvisoComplementoProveedor})
	job := store.Job{Kind: ComplementosJobKind, Payload: `{"month":"2026-12"}`}
	if result, got := f.handle(t, f.svc.HandleComplementos, job, "2026-12-05T09:00"); len(got) != 0 || !strings.Contains(result, "Sin complementos") {
		t.Fatalf("with none: %q %v", result, got)
	}

	// A PPD factura with a payment in November and one in December, neither with its
	// complemento: on December 5 only November's is due.
	f.exec(t, `INSERT INTO purchase_orders (id, project_id, quote_id, status, number, seq, document, created_by, total)
		SELECT 50, project_id, id, 'confirmada', 'OC-QA0001-011126', 1, '{}', ?, 100000 FROM quotes WHERE project_id = ?`, f.gerry, f.project)
	f.exec(t, `INSERT INTO supplier_payables (id, purchase_order_id) VALUES (7, 50)`)
	f.exec(t, `INSERT INTO supplier_invoices (payable_id, uuid, folio, issued_on, emisor_rfc, emisor_nombre, receptor_rfc,
		metodo_pago, moneda, subtotal, iva, retenciones, total, xml, created_by)
		VALUES (7, 'U1', 'B-77', '2026-11-01', 'CAR191126QX6', 'CABLE ANTI ROBO', 'CLA', 'PPD', 'MXN', 0, 0, 0, 100000, '<x/>', ?)`, f.gerry)
	f.exec(t, `INSERT INTO supplier_payments (payable_id, amount, paid_on, forma_pago, created_by) VALUES
		(7, 40000, '2026-11-20', '03', ?), (7, 10000, '2026-12-02', '03', ?)`, f.gerry, f.gerry)

	if got := complementosSlot(time.Date(2026, 12, 1, 0, 0, 0, 0, f.svc.loc), f.svc.loc).Format(slotLayout); got != "2026-12-05T09:00" {
		t.Errorf("complementosSlot = %s", got)
	}
	_, got := f.handle(t, f.svc.HandleComplementos, store.Job{Payload: `{"month":"2026-12"}`}, "2026-12-05T09:00")
	if len(got) != 1 || got[f.gerry][0] != "Complementos de pago de proveedores pendientes" {
		t.Fatalf("queued %v", got)
	}
	var body string
	f.raw.QueryRow(`SELECT body_text FROM notifications WHERE user_id = ?`, f.gerry).Scan(&body)
	for _, want := range []string{"1 pago a proveedores no tiene su complemento de pago", "OC-QA0001-011126 · proyecto QA0001 · factura B-77 · pago de $400.00 MXN del 20/11/2026",
		"https://cotizador.example/proyectos/QA0001/ordenes-de-compra/50#cuenta-por-pagar"} {
		if !strings.Contains(body, want) {
			t.Errorf("aviso lacks %q:\n%s", want, body)
		}
	}
	if strings.Contains(body, "$100.00") {
		t.Error("December's payment isn't due yet")
	}
	if f.jobs.keys[len(f.jobs.keys)-1] != "2027-01" {
		t.Errorf("next aviso queued: %v", f.jobs.keys)
	}
	if result, got := f.handle(t, f.svc.HandleComplementos, store.Job{Payload: `{"month":"2027-01"}`}, "2027-01-09T09:00"); len(got) != 0 || !strings.Contains(result, "tarde") {
		t.Errorf("late: %q %v", result, got)
	}
}

func TestVencimientosProveedor(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	f.s.SetUserAvisos(ctx, f.gerry, store.RoleAdmin, []string{store.AvisoVencimientoProveedor})
	// A factura of 1 December with 9 días de crédito: due on the 10th, $1,000 owed of
	// $1,500.
	f.exec(t, `INSERT INTO purchase_orders (id, project_id, quote_id, status, number, seq, document, created_by, total)
		SELECT 50, project_id, id, 'confirmada', 'OC-QA0001-011226', 1, '{}', ?, 150000 FROM quotes WHERE project_id = ?`, f.gerry, f.project)
	f.exec(t, `INSERT INTO supplier_payables (id, purchase_order_id, credit_days) VALUES (7, 50, 9)`)
	f.exec(t, `INSERT INTO supplier_invoices (payable_id, uuid, issued_on, emisor_rfc, emisor_nombre, receptor_rfc,
		metodo_pago, moneda, subtotal, iva, retenciones, total, xml, created_by)
		VALUES (7, 'U1', '2026-12-01', 'CAR191126QX6', 'CABLE ANTI ROBO', 'CLA', 'PUE', 'MXN', 0, 0, 0, 150000, '<x/>', ?)`, f.gerry)
	f.exec(t, `INSERT INTO supplier_payments (payable_id, amount, paid_on, forma_pago, created_by) VALUES (7, 50000, '2026-12-02', '03', ?)`, f.gerry)

	job := func(day string) store.Job { return store.Job{Payload: `{"day":"` + day + `"}`} }
	for day, want := range map[string]string{
		"2026-12-05": "vence en 5 días (10/12/2026)",
		"2026-12-07": "vence en 3 días",
		"2026-12-09": "vence mañana",
		"2026-12-10": "vence hoy",
		"2026-12-11": "venció ayer",
		"2026-12-14": "venció hace 4 días",
	} {
		_, got := f.handle(t, f.svc.HandleVencimientos, job(day), day+"T09:00")
		if len(got[f.gerry]) != 1 {
			t.Fatalf("%s: queued %v", day, got)
		}
		var body string
		f.raw.QueryRow(`SELECT body_text FROM notifications WHERE user_id = ? ORDER BY id DESC LIMIT 1`, f.gerry).Scan(&body)
		if !strings.Contains(body, want) || !strings.Contains(body, "OC-QA0001-011226 · proyecto QA0001 · saldo $1,000.00 MXN") {
			t.Errorf("%s: aviso lacks %q:\n%s", day, want, body)
		}
	}
	for _, day := range []string{"2026-12-04", "2026-12-06", "2026-12-08"} {
		if result, got := f.handle(t, f.svc.HandleVencimientos, job(day), day+"T09:00"); len(got) != 0 || !strings.Contains(result, "Sin cuentas") {
			t.Errorf("%s: %q %v", day, result, got)
		}
	}
	// Paid: nothing more.
	f.exec(t, `INSERT INTO supplier_payments (payable_id, amount, paid_on, forma_pago, created_by) VALUES (7, 100000, '2026-12-15', '03', ?)`, f.gerry)
	if result, got := f.handle(t, f.svc.HandleVencimientos, job("2026-12-16"), "2026-12-16T09:00"); len(got) != 0 || !strings.Contains(result, "Sin cuentas") {
		t.Errorf("paid: %q %v", result, got)
	}
	if f.jobs.keys[len(f.jobs.keys)-1] != "2026-12-17" {
		t.Errorf("next aviso queued: %v", f.jobs.keys)
	}
	if result, got := f.handle(t, f.svc.HandleVencimientos, job("2026-12-17"), "2026-12-17T13:00"); len(got) != 0 || !strings.Contains(result, "tarde") {
		t.Errorf("late: %q %v", result, got)
	}
}
