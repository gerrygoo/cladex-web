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
	Saved bool
	// Approver is whether the viewer has the gastos permission.
	Approver bool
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
