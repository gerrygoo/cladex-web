package store

import (
	"context"
	"fmt"

	"github.com/gerrygoo/cladex-web/internal/money"
)

// The states of a cuenta por cobrar (#93), as the list shows and filters them.
const (
	ReceivableAlCorriente = "al_corriente"
	ReceivablePorVencer   = "por_vencer"
	ReceivableVencido     = "vencido"
)

// ReceivableLabels are the words users see for each state.
var ReceivableLabels = map[string]string{
	ReceivableAlCorriente: "Al corriente",
	ReceivablePorVencer:   "Por vencer",
	ReceivableVencido:     "Vencido",
}

// ReceivableWarnDays is how close to its vencimiento a cuenta is Por vencer.
const ReceivableWarnDays = 7

// Receivable is one cuenta por cobrar (#93): an en curso proyecto, invoiced, with
// something left to pay. Its total (Project.Total), what was paid (States.Paid), its
// vencimiento (States.DueOn) and Vencido (States.Overdue) are the proyecto's own; the
// amounts are in Currency, the factura's moneda, never converted.
type Receivable struct {
	Project
	// FacturaID is its factura in the app, 0 for one typed in before facturación was in
	// the app; FacturaFolio names it ("F-12", "A-153", or that typed-in folio) and
	// InvoicedOn is its day, the one its vencimiento counts from.
	FacturaID    int64
	FacturaFolio string
	InvoicedOn   string
	Currency     string
	// State is one of ReceivableAlCorriente, ReceivablePorVencer or ReceivableVencido.
	// Contado has no vencimiento and is never Vencido (#91), so it is Al corriente.
	State string
}

// Balance is what the client still owes.
func (r Receivable) Balance() money.Centavos { return r.Total - r.States.Paid }

// todaySQL is today in Mexico City, as overdueSQL counts it.
const todaySQL = `date('now', '-6 hours')`

// receivableStateSQL is the cuenta's state: Vencido from the day after its vencimiento,
// Por vencer from ReceivableWarnDays before it, else Al corriente.
var receivableStateSQL = `(CASE WHEN ` + overdueSQL + ` THEN 'vencido'
	WHEN ` + dueOnSQL + ` <= date(` + todaySQL + `, '+` + fmt.Sprint(ReceivableWarnDays) + ` days') THEN 'por_vencer'
	ELSE 'al_corriente' END)`

// receivableCurrencySQL is the moneda of its factura, else of its quote.
var receivableCurrencySQL = `COALESCE((` + billingFactura("bf.moneda") + `), q.currency, 'MXN')`

// receivableStateOrder puts Vencido first, then Por vencer, then Al corriente.
var receivableStateOrder = `CASE ` + receivableStateSQL + ` WHEN 'vencido' THEN 0 WHEN 'por_vencer' THEN 1 ELSE 2 END`

// receivableDueOrder sorts by vencimiento, Contado (none) last.
var receivableDueOrder = `COALESCE(` + dueOnSQL + `, '9999-12-31')`

// receivableSortColumns is the sortable-column whitelist for ListReceivables.
var receivableSortColumns = []sortColumn{
	{"folio", "p.folio"},
	{"cliente", "c.name COLLATE NOCASE"},
	{"vendedor", "u.name COLLATE NOCASE"},
	{"fecha_factura", "COALESCE(" + invoicedOnSQL + ", '')"},
	{"moneda", receivableCurrencySQL},
	{"total", "q.total"},
	{"pagado", "ps.paid"},
	{"saldo", "(q.total - ps.paid)"},
	{"vencimiento", receivableDueOrder},
	{"estado", receivableStateOrder + ", " + receivableDueOrder},
}

// receivableDefaultOrder is the list's order when no column is chosen: Vencido first,
// then by vencimiento.
var receivableDefaultOrder = `ORDER BY ` + receivableStateOrder + `, ` + receivableDueOrder + `, p.folio`

// receivableFilterColumns are the filters of the list.
var receivableFilterColumns = []filterColumn{
	{name: "estado", expr: receivableStateSQL, kind: FilterEnum},
	{name: "cliente", expr: "c.name", kind: FilterText},
	{name: "vendedor", expr: "u.name", kind: FilterText},
	{name: "moneda", expr: receivableCurrencySQL, kind: FilterEnum},
}

// ListReceivables returns the cuentas por cobrar: every en curso proyecto with a factura
// (Pendiente complemento de pago or Facturada) and something left to pay, sorted per
// sort/dir (see receivableSortColumns) or by receivableDefaultOrder, and filtered per
// receivableFilterColumns.
func (s *Store) ListReceivables(ctx context.Context, sort, dir string, filters Filters) ([]Receivable, error) {
	order := receivableDefaultOrder
	for _, c := range receivableSortColumns {
		if c.name == sort {
			order = orderByClause(receivableSortColumns, sort, dir) + ", p.folio"
			break
		}
	}
	extra, extraArgs := filterWhere(ctx, receivableFilterColumns, filters)
	rows, err := s.db.QueryContext(ctx, `
		SELECT `+projectSelectCols+`,
			COALESCE((`+billingFactura("bf.id")+`), 0),
			COALESCE((`+billingFactura(`CASE WHEN bf.origen = 'manual' THEN COALESCE(bf.ext_folio, '')
				WHEN bf.folio IS NULL THEN '' ELSE COALESCE(bf.serie, '') || '-' || bf.folio END`)+`), p.invoice_ref, ''),
			COALESCE(`+invoicedOnSQL+`, ''),
			`+receivableCurrencySQL+`,
			`+receivableStateSQL+projectFrom+`
		WHERE p.status = 'en_curso' AND ps.facturacion != 'pendiente' AND ps.cobro != 'pagado'`+extra+`
		`+order, extraArgs...)
	if err != nil {
		return nil, fmt.Errorf("store: list receivables: %w", err)
	}
	defer rows.Close()
	var out []Receivable
	for rows.Next() {
		var r Receivable
		p, err := scanProject(scanTail{rows, []any{&r.FacturaID, &r.FacturaFolio, &r.InvoicedOn, &r.Currency, &r.State}})
		if err != nil {
			return nil, fmt.Errorf("store: list receivables: %w", err)
		}
		r.Project = *p
		out = append(out, r)
	}
	return out, rows.Err()
}
