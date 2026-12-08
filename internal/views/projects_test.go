package views

import (
	"context"
	"strings"
	"testing"

	"github.com/gerrygoo/cladex-web/internal/store"
)

// #92: once an O.C. to the supplier is confirmed, the client's O.C. folds under "Ver la
// orden de compra", its number and date still in view. A borrador or a cancelled one
// doesn't fold it.
func TestOCReceivedFoldsOncePlaced(t *testing.T) {
	p := store.Project{Folio: "Q-1", Status: store.StageEnCurso, OC: store.OC{Number: "4411", Date: "2026-10-07"}}
	render := func(status string) string {
		var out strings.Builder
		pos := ProjectPOs{Show: true, Orders: []store.PurchaseOrder{{ID: 1, Status: status}}}
		if err := ProjectPage(p, "2026-11-14", nil, nil, store.OCReceipt{}, nil, ListView{}, nil, false, nil,
			SupplierQuoteView{}, nil, pos, ProjectEntrega{}, ProjectCobro{}, nil).Render(context.Background(), &out); err != nil {
			t.Fatal(err)
		}
		return out.String()
	}
	folded := `<h2>Orden de compra del cliente recibida</h2><p>O.C. 4411 del 07/10/2026</p><details class="disclosure"><summary>Ver la orden de compra</summary><dl class="quote-info"><dt>No. de O.C.</dt>`
	if body := render(store.POConfirmada); !strings.Contains(body, folded) {
		t.Errorf("confirmada: client's O.C. not folded")
	}
	for _, status := range []string{store.POBorrador, store.POCancelada} {
		body := render(status)
		if strings.Contains(body, "Ver la orden de compra") || !strings.Contains(body, `<h2>Orden de compra del cliente recibida</h2><dl class="quote-info">`) {
			t.Errorf("%s: client's O.C. folded", status)
		}
	}
}
