package store

import (
	"time"

	"github.com/gerrygoo/cladex-web/internal/money"
)

// CashFlowBucket is one row of the flujo de efectivo's summary: the Vencido row, a week
// (Monday to Sunday) or a calendar month, with what comes in and goes out in it and, with
// a saldo en bancos, the balance it would close with.
type CashFlowBucket struct {
	// Vencido marks the row of the overdue lines, before the first week or month; Start
	// and End (YYYY-MM-DD) bound the others.
	Vencido    bool
	Start, End string
	Cobrar     money.Centavos
	Pagar      money.Centavos
	// Closing is the saldo en bancos plus every neto up to this row; meaningful only when
	// the summary has a Balance.
	Closing money.Centavos
}

// Neto is what comes in minus what goes out.
func (b CashFlowBucket) Neto() money.Centavos { return b.Cobrar - b.Pagar }

// CashFlowSummary is one moneda's summary, never converted: by week and by month, each
// starting with the Vencido row when there is something overdue.
type CashFlowSummary struct {
	Moneda string
	// Balance is the moneda's current saldo en bancos, nil if none was typed: then there
	// is no projection.
	Balance *BankBalance
	Weeks   []CashFlowBucket
	Months  []CashFlowBucket
}

// SummarizeCashFlow sums lines by week and by month for each moneda that has lines or a
// saldo en bancos, pesos first, from today's week and month to the last vencimiento's,
// with no gaps, so the projection runs week after week. A line's week is its
// vencimiento's (a Contado one's is today's); the Vencido row takes the overdue ones and
// counts in the projection first.
func SummarizeCashFlow(lines []CashFlowLine, today string, balances map[string]BankBalance) []CashFlowSummary {
	t, err := time.Parse("2006-01-02", today)
	if err != nil {
		return nil
	}
	var out []CashFlowSummary
	for _, m := range []string{"MXN", "USD"} {
		var mine []CashFlowLine
		for _, l := range lines {
			if l.Currency == m {
				mine = append(mine, l)
			}
		}
		b, hasBalance := balances[m]
		if len(mine) == 0 && !hasBalance {
			continue
		}
		sum := CashFlowSummary{Moneda: m}
		if hasBalance {
			sum.Balance = &b
		}
		sum.Weeks = cashFlowBuckets(mine, t, weekOf, sum.Balance)
		sum.Months = cashFlowBuckets(mine, t, monthOf, sum.Balance)
		out = append(out, sum)
	}
	return out
}

// weekOf is the Monday-to-Sunday week of t.
func weekOf(t time.Time) (time.Time, time.Time) {
	start := t.AddDate(0, 0, -((int(t.Weekday()) + 6) % 7))
	return start, start.AddDate(0, 0, 6)
}

// monthOf is the calendar month of t.
func monthOf(t time.Time) (time.Time, time.Time) {
	start := time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, time.UTC)
	return start, start.AddDate(0, 1, -1)
}

// cashFlowBuckets sums lines into the periods period cuts, from today's on.
func cashFlowBuckets(lines []CashFlowLine, today time.Time, period func(time.Time) (time.Time, time.Time), balance *BankBalance) []CashFlowBucket {
	var vencido CashFlowBucket
	vencido.Vencido = true
	hasVencido := false
	start, end := period(today)
	buckets := []CashFlowBucket{{Start: start.Format("2006-01-02"), End: end.Format("2006-01-02")}}
	add := func(b *CashFlowBucket, l CashFlowLine) {
		if l.Kind == CashFlowCobrar {
			b.Cobrar += l.Balance
		} else {
			b.Pagar += l.Balance
		}
	}
	for _, l := range lines {
		if l.Overdue() {
			hasVencido = true
			add(&vencido, l)
			continue
		}
		due := today
		if d, err := time.Parse("2006-01-02", l.DueOn); err == nil && d.After(today) {
			due = d
		}
		for due.Format("2006-01-02") > buckets[len(buckets)-1].End {
			last, _ := time.Parse("2006-01-02", buckets[len(buckets)-1].End)
			s, e := period(last.AddDate(0, 0, 1))
			buckets = append(buckets, CashFlowBucket{Start: s.Format("2006-01-02"), End: e.Format("2006-01-02")})
		}
		d := due.Format("2006-01-02")
		for i := range buckets {
			if d >= buckets[i].Start && d <= buckets[i].End {
				add(&buckets[i], l)
				break
			}
		}
	}
	if hasVencido {
		buckets = append([]CashFlowBucket{vencido}, buckets...)
	}
	if balance != nil {
		running := balance.Amount
		for i := range buckets {
			running += buckets[i].Neto()
			buckets[i].Closing = running
		}
	}
	return buckets
}
