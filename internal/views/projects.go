package views

import (
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/gerrygoo/cladex-web/internal/money"
	"github.com/gerrygoo/cladex-web/internal/store"
)

func projectFilePath(folio string, fileID int64) string {
	return projectPath(folio) + "/archivos/" + strconv.FormatInt(fileID, 10)
}

// paymentMethodText is a forma de pago with what its initials stand for.
func paymentMethodText(method string) string {
	switch method {
	case "PUE":
		return "P.U.E. · pago en una sola exhibición"
	case "PPD":
		return "P.P.D. · pago en parcialidades o diferido"
	}
	return method
}

// cobroText is a proyecto's Estado de cobro as its summary shows it (#67): Pago parcial
// with how much of the total is paid and what is left, Pagado with the day of the last
// payment. One that is overdue says Vencido first (CobroState) and, if part of it is
// paid, the same amounts (#91).
func cobroText(p store.Project) string {
	text := cobroLabel(p)
	switch p.States.Cobro {
	case store.CobroParcial:
		text += " · Pagado " + p.States.Paid.String() + " de " + p.Total.String() + " · Saldo " + p.Balance().String()
	case store.CobroPagado:
		text += " · " + dateText(p.States.LastPaidOn)
	}
	return text
}

// cobroLabel is the Estado de cobro in a word: Vencido when it is overdue (#91).
func cobroLabel(p store.Project) string {
	if p.States.Overdue {
		return store.CobroLabels[store.CobroVencido]
	}
	return store.CobroLabels[p.States.Cobro]
}

// paymentTerms is a proyecto's condiciones de pago (#91): "Contado", "Crédito 30 días ·
// Vence 05/01/2027" or, while it isn't invoiced, "Crédito 30 días · Vence 30 días después
// de facturar".
func paymentTerms(p store.Project) string {
	if p.CreditDays == 0 {
		return "Contado"
	}
	days := store.DaysText(p.CreditDays)
	if p.States.DueOn == "" {
		return "Crédito " + days + " · Vence " + days + " después de facturar"
	}
	return "Crédito " + days + " · Vence " + dateText(p.States.DueOn)
}

// creditDaysValue is the Días de crédito field's value, "" for Contado.
func creditDaysValue(p store.Project) string { return daysValue(p.CreditDays) }

// daysValue is días de crédito for a number field: "" for contado.
func daysValue(days int) string {
	if days == 0 {
		return ""
	}
	return strconv.Itoa(days)
}

// creditPUEWarning is shown where a proyecto with credit meets a P.U.E. factura (#91). It
// only warns: nothing is blocked.
const creditPUEWarning = "Este proyecto tiene crédito y la factura es PUE, que es para lo que el cliente ya pagó. Con crédito normalmente se usa PPD; confírmalo con el contador."

// HasPUEFactura reports whether one of the proyecto's facturas, not cancelled, is P.U.E.
func HasPUEFactura(facturas []store.Comprobante) bool {
	for _, f := range facturas {
		if f.Tipo == store.TipoFactura && f.MetodoPago == "PUE" && f.Status != store.CompCancelada {
			return true
		}
	}
	return false
}

// centavosValue is an amount as a number field takes it: "7467.98", no sign or commas.
func centavosValue(c money.Centavos) string {
	return strconv.FormatInt(int64(c)/100, 10) + "." + fmt.Sprintf("%02d", int64(c)%100)
}

// ocDateValue is the purchase order form's date: the one on record, or today for a
// proyecto that has none yet.
func ocDateValue(p store.Project, today string) string {
	if p.OC.Date != "" {
		return p.OC.Date
	}
	return today
}

// fileSizeText is a file size as people read it: "84 KB", "2.3 MB".
func fileSizeText(size int64) string {
	if size < 1<<20 {
		return strconv.FormatInt(max(1, (size+512)>>10), 10) + " KB"
	}
	return strconv.FormatFloat(float64(size)/(1<<20), 'f', 1, 64) + " MB"
}

// Forecast is the Pronóstico page's data: the prospectos relevante para pronóstico and
// the viewer's today.
type Forecast struct {
	Projects []store.Project
	Today    string
}

// SellerInitials is a vendedor's initials, the first letter of each word of the name in
// capitals ("Gerardo Galván Rosillo" → "GGR"), so the column stays narrow (issue #77).
func SellerInitials(name string) string {
	var b strings.Builder
	for _, w := range strings.Fields(name) {
		r, _ := utf8.DecodeRuneInString(w)
		b.WriteRune(unicode.ToUpper(r))
	}
	return b.String()
}

// ForecastTotals is what the listed proyectos add up to before IVA: cost, price and
// profit, and the margin that profit is of the price.
type ForecastTotals struct {
	Cost, Price, Profit money.Centavos
	Margin              string
}

// Totals adds up the listed proyectos. The margin is the sum of profits over the sum of
// prices, not an average of their margins.
func (f Forecast) Totals() ForecastTotals {
	var price, profit int64
	for _, p := range f.Projects {
		price += int64(p.Subtotal)
		profit += int64(p.Profit)
	}
	return totalsOf(price, profit)
}

// totalsOf is the ForecastTotals of a price and the profit on it.
func totalsOf(price, profit int64) ForecastTotals {
	return ForecastTotals{
		Cost: money.Centavos(price - profit), Price: money.Centavos(price), Profit: money.Centavos(profit),
		Margin: marginPercentText(profit, price),
	}
}

// marginPercentText is profit as a percentage of price with one decimal ("25.0%"), or "—"
// when there is no price to be a margin of.
func marginPercentText(profit, price int64) string {
	if price == 0 {
		return "—"
	}
	return strconv.FormatFloat(float64(profit)*100/float64(price), 'f', 1, 64) + "%"
}

// ProjectMargin is a proyecto's margin on its current quote, see marginPercentText.
func ProjectMargin(p store.Project) string {
	return marginPercentText(int64(p.Profit), int64(p.Subtotal))
}

// daysBetween is the whole days from day a to day b (both YYYY-MM-DD; an ISO timestamp's
// date part works too), negative when b is before a. ok is false when either isn't a day.
func daysBetween(a, b string) (days int, ok bool) {
	if len(a) > 10 {
		a = a[:10]
	}
	if len(b) > 10 {
		b = b[:10]
	}
	ta, errA := time.Parse("2006-01-02", a)
	tb, errB := time.Parse("2006-01-02", b)
	if errA != nil || errB != nil {
		return 0, false
	}
	return int(tb.Sub(ta).Hours() / 24), true
}

// DaysWithoutUpdate is how many days ago the proyecto last had news.
func DaysWithoutUpdate(p store.Project, today string) string {
	if d, ok := daysBetween(p.LastMovementAt, today); ok {
		return strconv.Itoa(max(d, 0))
	}
	return ""
}

// vigenciaWarnDays is how close to its end a quote's vigencia is flagged.
const vigenciaWarnDays = 5

// FollowUpWarning says what is wrong with a prospecto's next follow-up: "" when it is set
// and still to come, "Sin fecha" when there is none, "Vencido" when it is today or past.
// The table marks the cell with the words, not only the colour.
func FollowUpWarning(p store.Project, today string) string {
	switch {
	case p.NextFollowUpDate == "":
		return "Sin fecha"
	case p.FollowUpDue(today):
		return "Vencido"
	}
	return ""
}

// FollowUpOverdue is "Vencido" when a prospecto's next follow-up day is already past
// (before today, the rule the seguimiento avisos use), for the Proyectos list.
func FollowUpOverdue(p store.Project, today string) string {
	if p.Status == "prospecto" && p.NextFollowUpDate != "" && p.NextFollowUpDate < today {
		return "Vencido"
	}
	return ""
}

// OCWarning is "Vencida" when the expected purchase order day has passed.
func OCWarning(p store.Project, today string) string {
	if p.ExpectedOCDate != "" && p.ExpectedOCDate < today {
		return "Vencida"
	}
	return ""
}

// VigenciaWarning says that the quote's vigencia ran out ("Vencida") or runs out within
// vigenciaWarnDays ("Vence hoy", "Vence en 3 días"). A draft has no vigencia.
func VigenciaWarning(p store.Project, today string) string {
	d, ok := daysBetween(today, p.QuoteValidUntil)
	switch {
	case !ok || d > vigenciaWarnDays:
		return ""
	case d < 0:
		return "Vencida"
	case d == 0:
		return "Vence hoy"
	case d == 1:
		return "Vence mañana"
	}
	return "Vence en " + strconv.Itoa(d) + " días"
}

// nextDay is the day after day (YYYY-MM-DD), the earliest a next follow-up can be set.
// It returns "" for something that isn't a day.
func nextDay(day string) string {
	t, err := time.Parse("2006-01-02", day)
	if err != nil {
		return ""
	}
	return t.AddDate(0, 0, 1).Format("2006-01-02")
}

// SellerMargin is the pipeline margin and the profit behind it ("18.0% · $799,000.00"):
// the sum of profits over the sum of subtotals (before IVA) of the active proyectos, not an average of
// their margins. "—" when there are no proyectos.
func SellerMargin(v store.SellerRow) string {
	if v.Pipeline == 0 {
		return "—"
	}
	return marginPercentText(int64(v.Profit), int64(v.Pipeline)) + " · " + v.Profit.String()
}
