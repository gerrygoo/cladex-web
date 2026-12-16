package store

import (
	"context"
	"errors"
	"strings"
	"testing"
)

// #96 §4 and §8: approval, rejection, reembolso, corrections and deletion, each in the
// history.
func TestGastoReview(t *testing.T) {
	ctx := context.Background()
	s := newTestStore(t)
	_, user := projectFixture(t, s)
	boss := createApprover(t, s)
	today := MexicoCityToday()
	upload := func(uuid, pagadoCon string) int64 {
		t.Helper()
		id, err := s.RecordGasto(ctx, user, false, today, NewGasto{XML: facturaGasto{uuid: uuid, emisor: "E" + uuid + "0101AB1"}.xml(),
			Categoria: "gasolina", PagadoCon: pagadoCon})
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	get := func(id int64) *Gasto {
		t.Helper()
		g, err := s.GastoByID(ctx, id)
		if err != nil || g == nil {
			t.Fatal(g, err)
		}
		return g
	}

	own := upload("R1", PagoDebitoPersonal)
	if p, _ := s.GastosPorAprobar(ctx); len(p) != 1 || p[0].ID != own {
		t.Fatalf("por aprobar: %+v", p)
	}
	if r, _ := s.ReembolsosPendientes(ctx); len(r) != 0 {
		t.Errorf("owed before approval: %+v", r)
	}
	if err := s.MarkReembolsado(ctx, own, boss, today, nil); !errors.Is(err, ErrBadTransition) {
		t.Errorf("reembolso before approval: %v", err)
	}
	if err := s.ApproveGasto(ctx, own, boss); err != nil {
		t.Fatal(err)
	}
	if err := s.ApproveGasto(ctx, own, boss); !errors.Is(err, ErrBadTransition) {
		t.Errorf("approved twice: %v", err)
	}
	if g := get(own); g.Status != GastoAprobado || g.ReviewedByName == "" || !g.ReembolsoPendiente() {
		t.Errorf("approved: %+v", g)
	}
	if r, _ := s.ReembolsosPendientes(ctx); len(r) != 1 || r[0].Total != 58_000 || r[0].Gastos != 1 || r[0].UserID != user {
		t.Errorf("owed: %+v", r)
	}
	var me *ManualError
	if err := s.MarkReembolsado(ctx, own, boss, "2999-01-01", nil); !errors.As(err, &me) {
		t.Errorf("future reembolso: %v", err)
	}
	if err := s.MarkReembolsado(ctx, own, boss, today, &NewFile{Filename: "spei.pdf", Data: []byte("%PDF-1.4 x")}); err != nil {
		t.Fatal(err)
	}
	if r, _ := s.ReembolsosPendientes(ctx); len(r) != 0 {
		t.Errorf("owed after reembolso: %+v", r)
	}
	if name, _, data, _ := s.GastoFile(ctx, own, "reembolso"); name != "spei.pdf" || len(data) == 0 {
		t.Errorf("comprobante: %q", name)
	}
	for what, err := range map[string]error{
		"reject":  s.RejectGasto(ctx, own, boss, "no"),
		"correct": s.CorrectGasto(ctx, own, boss, "otros", PagoDebitoPersonal, ""),
		"delete":  s.DeleteGasto(ctx, own, boss, "no"),
		"again":   s.MarkReembolsado(ctx, own, boss, today, nil),
	} {
		if !errors.Is(err, ErrBadTransition) {
			t.Errorf("%s once reembolsado: %v", what, err)
		}
	}

	// Paid by Cladex: never owed back. Rejected with its reason, then approved after all.
	cladex := upload("R2", PagoDebitoCladex)
	if err := s.RejectGasto(ctx, cladex, boss, " "); !errors.As(err, &me) {
		t.Errorf("rejected without a reason: %v", err)
	}
	if err := s.RejectGasto(ctx, cladex, boss, "No es de la empresa."); err != nil {
		t.Fatal(err)
	}
	if g := get(cladex); g.Status != GastoRechazado || g.RechazoMotivo != "No es de la empresa." {
		t.Errorf("rejected: %+v", g)
	}
	if err := s.ApproveGasto(ctx, cladex, boss); err != nil {
		t.Fatal(err)
	}
	if g := get(cladex); g.RechazoMotivo != "" || g.ReembolsoPendiente() {
		t.Errorf("approved after rejection: %+v", g)
	}

	// Correcting how it was paid compares the factura again: crédito against forma 28
	// opens a refacturación; back to débito completes it.
	if err := s.CorrectGasto(ctx, cladex, boss, "casetas", PagoCreditoPersonal, "Corregido"); err != nil {
		t.Fatal(err)
	}
	if g := get(cladex); g.Categoria != "casetas" || g.Comentario != "Corregido" || !strings.Contains(g.Refacturacion, "tarjeta de crédito personal") {
		t.Errorf("corrected: %+v", g)
	}
	if open, _ := s.OpenPendientes(ctx, user); len(open) != 1 {
		t.Errorf("pendientes after the correction: %+v", open)
	}
	if err := s.CorrectGasto(ctx, cladex, boss, "casetas", PagoDebitoCladex, "Corregido"); err != nil {
		t.Fatal(err)
	}
	if g := get(cladex); g.Refacturacion != "" {
		t.Errorf("refacturación after correcting back: %q", g.Refacturacion)
	}
	if open, _ := s.OpenPendientes(ctx, user); len(open) != 0 {
		t.Errorf("pendientes after correcting back: %+v", open)
	}

	// Deleted: out of the list and of what's waiting, kept with its history.
	gone := upload("R3", PagoEfectivo)
	if err := s.DeleteGasto(ctx, gone, boss, "Duplicado en papel."); err != nil {
		t.Fatal(err)
	}
	if err := s.ApproveGasto(ctx, gone, boss); !errors.Is(err, ErrBadTransition) {
		t.Errorf("approved once deleted: %v", err)
	}
	list, _ := s.ListGastos(ctx, today[:7])
	for _, g := range list {
		if g.ID == gone {
			t.Error("deleted gasto listed")
		}
	}
	if p, _ := s.GastosPorAprobar(ctx); len(p) != 0 {
		t.Errorf("por aprobar: %+v", p)
	}
	if g := get(gone); !g.Gone() || g.DeleteMotivo != "Duplicado en papel." {
		t.Errorf("deleted: %+v", g)
	}

	// The history, in order.
	ev, err := s.GastoEventos(ctx, 0, today[:7])
	if err != nil {
		t.Fatal(err)
	}
	var kinds []string
	for _, e := range ev {
		kinds = append(kinds, e.Kind)
	}
	want := "subido aprobado reembolsado subido rechazado aprobado corregido forma_distinta corregido subido forma_distinta eliminado"
	if got := strings.Join(kinds, " "); got != want {
		t.Errorf("history:\n got %s\nwant %s", got, want)
	}
	if ev, _ := s.GastoEventos(ctx, gone, ""); len(ev) != 3 || !strings.Contains(ev[2].Detail, "Duplicado en papel.") {
		t.Errorf("gone's history: %+v", ev)
	}
}

// createApprover is a user with the gastos permission.
func createApprover(t *testing.T, s *Store) int64 {
	t.Helper()
	res, err := s.db.Exec(`INSERT INTO users (username, name, password_hash, role, approves_expenses) VALUES ('jefe', 'Rodolfo', 'x', 'admin', 1)`)
	if err != nil {
		t.Fatal(err)
	}
	id, _ := res.LastInsertId()
	return id
}
