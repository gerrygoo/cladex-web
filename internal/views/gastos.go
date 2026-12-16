package views

import (
	"strconv"
	"time"

	"github.com/gerrygoo/cladex-web/internal/store"
)

// GastosForm is the upload form as sent, kept when it comes back with a problem. The
// files have to be chosen again.
type GastosForm struct {
	Categoria, PagadoCon, Comentario string
}

// GastosPage is Gastos (#96): the upload form and one month's gastos.
type GastosPage struct {
	Rows  []store.Gasto
	Month string // YYYY-MM
	Today string // Mexico City
	Form  GastosForm
	Error string
	// Saved is the gasto just saved, with what to warn about it; nil otherwise.
	Saved *store.Gasto
	// Confirm is an upload waiting for "No me permitieron refacturar" (uso de CFDI not
	// G03); Refacturacion says one was just cancelled into a pendiente.
	Confirm       *GastoConfirm
	Refacturacion bool
	// Approver is whether the viewer has the gastos permission.
	Approver bool
}

// GastoConfirm is the question asked of an upload whose uso de CFDI isn't G03.
type GastoConfirm struct {
	IntentoID int64
	Motivo    string
}

// GastoWarnings are what to tell about a saved gasto, loud: a refacturación due, a cash
// payment possibly not deductible, an emisor on the SAT's lista negra, a factura the SAT
// couldn't confirm.
func GastoWarnings(g store.Gasto) []string {
	var out []string
	if g.Refacturacion != "" {
		out = append(out, g.Refacturacion+" El gasto se guardó, y se te creó el pendiente urgente «Pedir refacturación» en Mis pendientes.")
	}
	if g.PossiblyNotDeductible() {
		out = append(out, "Posiblemente no deducible: los pagos de más de $2,000 deben hacerse con transferencia, cheque o tarjeta, no en efectivo.")
	}
	if g.EFOS.Risky() {
		out = append(out, "El emisor ("+g.EmisorRFC+") está en la lista negra del SAT (EFOS): sus facturas pueden no ser deducibles.")
	}
	switch {
	case g.SAT.Estado == store.SATNoEncontrado:
		out = append(out, "El SAT no encuentra esta factura todavía. Si sigue así en unos días, pide al emisor que la revise.")
	case g.SAT.Nota != "":
		out = append(out, g.SAT.Nota)
	}
	return out
}

// Closed reports whether the month shown is closed.
func (p GastosPage) Closed() bool { return store.MonthClosed(p.Month, p.Today) }

// MonthText names the month shown: "Diciembre 2026".
func (p GastosPage) MonthText() string { return gastoMonthText(p.Month) }

// PrevMonth and NextMonth are the neighbouring months, YYYY-MM; NextMonth is "" past
// this month.
func (p GastosPage) PrevMonth() string { return shiftMonth(p.Month, -1) }

func (p GastosPage) NextMonth() string {
	if next := shiftMonth(p.Month, 1); next <= p.Today[:7] {
		return next
	}
	return ""
}

func shiftMonth(month string, n int) string {
	t, err := time.Parse("2006-01", month)
	if err != nil {
		return ""
	}
	return t.AddDate(0, n, 0).Format("2006-01")
}

func gastoMonthText(month string) string {
	t, err := time.Parse("2006-01", month)
	if err != nil {
		return month
	}
	return monthNames[t.Month()-1] + " " + strconv.Itoa(t.Year())
}

// gastoPath is an action on a gasto.
func gastoPath(id int64, action string) string {
	return "/gastos/" + strconv.FormatInt(id, 10) + "/" + action
}
