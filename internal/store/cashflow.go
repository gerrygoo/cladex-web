package store

import (
	"context"
	"fmt"
	"sort"
	"time"

	"github.com/gerrygoo/cladex-web/internal/money"
)

// The two sides of the flujo de efectivo (#95): what comes in and what goes out.
const (
	CashFlowCobrar = "cobrar"
	CashFlowPagar  = "pagar"
)

// CashFlowKinds are the words users see for each side.
var CashFlowKinds = map[string]string{
	CashFlowCobrar: "Por cobrar",
	CashFlowPagar:  "Por pagar",
}

// CashFlowLine is one cuenta in the flujo de efectivo (docs/planning/flujo-de-efectivo.md):
// a cuenta por cobrar or a cuenta por pagar with something left to settle, its amounts
// always the factura's (never the quote's or the O.C.'s), in its own moneda.
type CashFlowLine struct {
	Kind string // CashFlowCobrar or CashFlowPagar
	// Party is the cliente or the proveedor.
	Party        string
	ProjectFolio string
	ProjectLabel string
	// Document names the factura: ours ("F-12", "A-153") or the supplier's.
	Document string
	Currency string
	// Total is the factura's, already net of RetencionISR and RetencionIVA; Balance is
	// what is still to come in or go out.
	Total        money.Centavos
	RetencionISR money.Centavos
	RetencionIVA money.Centavos
	Balance      money.Centavos
	// DueOn is the vencimiento, "" for a Contado cuenta por cobrar (due on delivery,
	// counted this week).
	DueOn string
	// State is ReceivableVencido, ReceivablePorVencer or ReceivableAlCorriente, on both
	// sides.
	State string
	// NoFactura marks a cuenta por cobrar whose factura was typed in before facturación
	// was in the app: its total is the proyecto's.
	NoFactura bool

	// Exactly one of these is set: the cuenta the line comes from.
	Receivable *Receivable
	Payable    *Payable
}

// Overdue reports whether the line is Vencido.
func (l CashFlowLine) Overdue() bool { return l.State == ReceivableVencido }

// CashFlow is every line of the flujo de efectivo on a day, Vencido first, then by
// vencimiento, and the cuentas por pagar left out because their supplier's factura hasn't
// arrived: their amount would be the O.C.'s.
type CashFlow struct {
	Lines           []CashFlowLine
	PendingInvoices int
}

// CashFlow builds the flujo de efectivo on day today (YYYY-MM-DD, Mexico City) from
// ListReceivables and ListPayables, so it always matches those two screens.
func (s *Store) CashFlow(ctx context.Context, today string) (*CashFlow, error) {
	receivables, err := s.ListReceivables(ctx, "", "", nil)
	if err != nil {
		return nil, fmt.Errorf("store: cash flow: %w", err)
	}
	payables, err := s.ListPayables(ctx)
	if err != nil {
		return nil, fmt.Errorf("store: cash flow: %w", err)
	}
	var cf CashFlow
	for i := range receivables {
		r := &receivables[i]
		cf.Lines = append(cf.Lines, CashFlowLine{
			Kind: CashFlowCobrar, Party: r.CustomerName, ProjectFolio: r.Folio, ProjectLabel: r.Label(),
			Document: r.FacturaFolio, Currency: r.Currency,
			Total: r.Total, RetencionISR: r.RetencionISR, RetencionIVA: r.RetencionIVA, Balance: r.Balance(),
			DueOn: r.States.DueOn, State: r.State, NoFactura: r.FacturaID == 0, Receivable: r,
		})
	}
	for i := range payables {
		p := &payables[i]
		switch p.State(today) {
		case PayablePendingInvoice:
			if p.POStatus == "confirmada" {
				cf.PendingInvoices++
			}
			continue
		case PayablePaid, PayableMissingComplement:
			continue
		}
		label := p.ProjectFolio
		if p.ProjectName != "" {
			label += " · " + p.ProjectName
		}
		doc := p.Invoice.Folio
		if doc == "" {
			doc = "Sin folio"
		}
		cf.Lines = append(cf.Lines, CashFlowLine{
			Kind: CashFlowPagar, Party: p.SupplierName, ProjectFolio: p.ProjectFolio, ProjectLabel: label,
			Document: doc, Currency: p.Currency(),
			Total: p.Invoice.Total, RetencionISR: p.Invoice.RetencionISR, RetencionIVA: p.Invoice.RetencionIVA,
			Balance: p.Balance(), DueOn: p.DueOn(), State: payableFlowState(p.DueOn(), today), Payable: p,
		})
	}
	sortCashFlow(cf.Lines, today)
	return &cf, nil
}

// payableFlowState is a cuenta por pagar's state in the flujo, in the words of the cuentas
// por cobrar: Vencido from the day after its vencimiento, Por vencer from
// ReceivableWarnDays before it.
func payableFlowState(due, today string) string {
	switch {
	case due == "":
		return ReceivableAlCorriente
	case today > due:
		return ReceivableVencido
	}
	t, err := time.Parse("2006-01-02", today)
	if err == nil && due <= t.AddDate(0, 0, ReceivableWarnDays).Format("2006-01-02") {
		return ReceivablePorVencer
	}
	return ReceivableAlCorriente
}

// sortCashFlow puts the Vencido lines first, then the rest, each by vencimiento (a
// Contado one counts as due today), por cobrar before por pagar on the same day.
func sortCashFlow(lines []CashFlowLine, today string) {
	due := func(l CashFlowLine) string {
		if l.DueOn == "" {
			return today
		}
		return l.DueOn
	}
	sort.SliceStable(lines, func(i, j int) bool {
		a, b := lines[i], lines[j]
		if a.Overdue() != b.Overdue() {
			return a.Overdue()
		}
		if da, db := due(a), due(b); da != db {
			return da < db
		}
		if a.Kind != b.Kind {
			return a.Kind == CashFlowCobrar
		}
		return a.ProjectFolio < b.ProjectFolio
	})
}
