package views

import (
	"strconv"
	"time"
	"unicode"

	"github.com/gerrygoo/cladex-web/internal/money"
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
	// Approver is whether the viewer has the gastos permission; PorAprobar and Reembolsos
	// are only read for them.
	Approver   bool
	PorAprobar []store.Gasto
	Reembolsos []store.ReembolsoPendiente
}

// GastoPage is one gasto (#96 §4, §5, §8): its data, its history and the approver's
// actions.
type GastoPage struct {
	Gasto    store.Gasto
	History  []store.GastoEvento
	Approver bool
	Today    string
	Error    string
	Done     string
}

// StatusText is a gasto's state as the tables say it: its approval, then whether its
// uploader is owed the money back, then whether it is gone.
func StatusText(g store.Gasto) string {
	switch {
	case g.DeletedAt != "":
		return "Eliminado"
	case g.ReplacedBy != 0:
		return "Reemplazado por su refacturación"
	case g.ReembolsoPendiente():
		return "Aprobado · Reembolso pendiente"
	case g.ReembolsadoOn != "":
		return "Aprobado · Reembolsado el " + dateText(g.ReembolsadoOn)
	}
	return store.GastoStatusLabels[g.Status]
}

// CanAct reports whether an approver can still change the gasto: not gone, not paid back.
func (p GastoPage) CanAct() bool { return p.Approver && !p.Gasto.Gone() && p.Gasto.ReembolsadoOn == "" }

// EventText is a history line's kind as the history shows it.
var EventText = map[string]string{
	store.EventoSubido: "Subido", store.EventoBloqueado: "Intento bloqueado", store.EventoPorConfirmar: "Confirmación pedida",
	store.EventoSinRefacturar: "No me permitieron refacturar", store.EventoRefacturacion: "Refacturación pedida",
	store.EventoFormaDistinta: "Forma de pago distinta", store.EventoReemplazado: "Reemplazado",
	store.EventoAprobado: "Aprobado", store.EventoRechazado: "Rechazado", store.EventoCorregido: "Corregido",
	store.EventoEliminado: "Eliminado", store.EventoReembolsado: "Reembolsado",
}

// ReembolsosTotal is the total owed back per moneda, pesos first, as text.
func (p GastosPage) ReembolsosTotal() string {
	var mxn, usd money.Centavos
	for _, r := range p.Reembolsos {
		if r.Moneda == "USD" {
			usd += r.Total
		} else {
			mxn += r.Total
		}
	}
	out := payableAmount(mxn, "MXN")
	if usd != 0 {
		out += " y " + payableAmount(usd, "USD")
	}
	return out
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

// lowerFirst is s with its first letter in lower case: "Tarjeta de débito personal" in
// the middle of a sentence.
func lowerFirst(s string) string {
	r := []rune(s)
	if len(r) > 0 {
		r[0] = unicode.ToLower(r[0])
	}
	return string(r)
}

// stateDetail is a gasto's state with its reasons, for its own page.
func stateDetail(g store.Gasto) string {
	out := StatusText(g)
	switch {
	case g.DeleteMotivo != "":
		out += ": " + g.DeleteMotivo
	case g.Status == store.GastoRechazado && g.RechazoMotivo != "":
		out += ": " + g.RechazoMotivo
	}
	if g.SinRefacturar {
		out += " · No me permitieron refacturar"
	}
	return out
}
