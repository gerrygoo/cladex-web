package store

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestOfficialHolidays(t *testing.T) {
	days := func(year int) string {
		var out []string
		for _, h := range OfficialHolidays(year) {
			out = append(out, h.Day)
		}
		return strings.Join(out, ",")
	}
	// The Mondays move: first of February, third of March and of November.
	if got, want := days(2026), "2026-01-01,2026-02-02,2026-03-16,2026-05-01,2026-09-16,2026-11-16,2026-12-25"; got != want {
		t.Errorf("2026 = %s, want %s", got, want)
	}
	if got, want := days(2027), "2027-01-01,2027-02-01,2027-03-15,2027-05-01,2027-09-16,2027-11-15,2027-12-25"; got != want {
		t.Errorf("2027 = %s, want %s", got, want)
	}
	// 1 de octubre only when the presidency changes hands.
	if !strings.Contains(days(2030), "2030-10-01") || strings.Contains(days(2029), "-10-01") {
		t.Errorf("1 de octubre: 2030 = %s, 2029 = %s", days(2030), days(2029))
	}
}

// TestCalendar covers #100 C: an admin adds and takes off days with a motivo, and días
// hábiles count with them (the issue's examples).
func TestCalendar(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	user, err := s.CreateUser(ctx, "efs", "Emilio", "hash", "admin")
	if err != nil {
		t.Fatal(err)
	}
	day := func(s string) time.Time {
		d, err := time.Parse("2006-01-02", s)
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	text := func(ds []time.Time) string {
		var out []string
		for _, d := range ds {
			out = append(out, d.Format("02"))
		}
		return strings.Join(out, ",")
	}
	load := func() Calendar {
		t.Helper()
		c, err := s.LoadCalendar(ctx, 2026, 2027)
		if err != nil {
			t.Fatal(err)
		}
		return c
	}

	cal := load()
	// December 2026: 25 is Navidad, 31 a Thursday.
	if got := text(cal.LastWorkdays(2026, time.December, 3)); got != "29,30,31" {
		t.Errorf("last 3 of Dec 2026 = %s", got)
	}
	if got := text(cal.LastWorkdays(2027, time.January, 3)); got != "27,28,29" {
		t.Errorf("last 3 of Jan 2027 = %s", got)
	}
	// An O.C. confirmed Monday 4/01/2027: 5 días hábiles → 11/01, 10 → 18/01.
	if got := cal.AddWorkdays(day("2027-01-04"), 5).Format("2006-01-02"); got != "2027-01-11" {
		t.Errorf("4/01 + 5 = %s", got)
	}
	if got := cal.AddWorkdays(day("2027-01-04"), 10).Format("2006-01-02"); got != "2027-01-18" {
		t.Errorf("4/01 + 10 = %s", got)
	}
	if n := cal.WorkdaysBetween(day("2027-01-18"), day("2027-01-19")); n != 1 {
		t.Errorf("18 → 19/01 = %d días hábiles", n)
	}
	if n := cal.WorkdaysBetween(day("2026-12-24"), day("2026-12-28")); n != 1 { // 25 Navidad, then a weekend
		t.Errorf("24 → 28/12 = %d", n)
	}

	// What is refused.
	for name, err := range map[string]error{
		"no motivo":     s.SetDayNonWorking(ctx, "2027-01-29", true, "  ", user),
		"long motivo":   s.SetDayNonWorking(ctx, "2027-01-29", true, strings.Repeat("a", MaxCalendarReason+1), user),
		"bad day":       s.SetDayNonWorking(ctx, "29/01/2027", true, "Puente", user),
		"weekend":       s.SetDayNonWorking(ctx, "2027-01-30", true, "Puente", user),
		"already":       s.SetDayNonWorking(ctx, "2026-12-25", true, "Navidad", user),
		"already hábil": s.SetDayNonWorking(ctx, "2027-01-29", false, "Nada", user),
	} {
		want := map[string]error{"no motivo": ErrCalendarReason, "long motivo": ErrCalendarReason, "bad day": ErrCalendarDay,
			"weekend": ErrCalendarWeekend, "already": ErrCalendarAlready, "already hábil": ErrCalendarAlready}[name]
		if !errors.Is(err, want) {
			t.Errorf("%s = %v, want %v", name, err, want)
		}
	}

	// Friday 29/01/2027 marked inhábil: January's avisos go 26, 27 and 28.
	if err := s.SetDayNonWorking(ctx, "2027-01-29", true, "Puente  de fin de mes", user); err != nil {
		t.Fatal(err)
	}
	if got := text(load().LastWorkdays(2027, time.January, 3)); got != "26,27,28" {
		t.Errorf("with 29/01 inhábil = %s", got)
	}
	// Navidad taken off: a día hábil.
	if err := s.SetDayNonWorking(ctx, "2026-12-25", false, "Se trabaja", user); err != nil {
		t.Fatal(err)
	}
	if !load().IsWorkday(day("2026-12-25")) {
		t.Error("25/12 taken off is still inhábil")
	}
	list, err := s.ListCalendar(ctx, 2027)
	if err != nil {
		t.Fatal(err)
	}
	var added *CalendarDay
	for i := range list {
		if list[i].Day == "2027-01-29" {
			added = &list[i]
		}
	}
	if added == nil || added.Official || !added.NonWorking() || added.Change.Reason != "Puente de fin de mes" || added.Change.UserName != "Emilio" {
		t.Errorf("29/01 listed as %+v", added)
	}
	if list[0].Day != "2027-01-01" || list[0].Name != "Año Nuevo" || !list[0].Official {
		t.Errorf("first of 2027 = %+v", list[0])
	}
	list, _ = s.ListCalendar(ctx, 2026)
	for _, d := range list {
		if d.Day == "2026-12-25" && (d.NonWorking() || d.Change == nil || d.Change.Reason != "Se trabaja") {
			t.Errorf("25/12/2026 listed as %+v", d)
		}
	}
	// Undoing goes back to the rule, and leaves it in the audit log.
	if err := s.SetDayNonWorking(ctx, "2026-12-25", true, "Siempre no", user); err != nil {
		t.Fatal(err)
	}
	if err := s.SetDayNonWorking(ctx, "2027-01-29", false, "Siempre no", user); err != nil {
		t.Fatal(err)
	}
	cal = load()
	if cal.IsWorkday(day("2026-12-25")) || !cal.IsWorkday(day("2027-01-29")) {
		t.Error("undone changes should leave the rule")
	}
	var n int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM audit_log WHERE table_name = 'non_working_days'`).Scan(&n); err != nil || n != 4 {
		t.Errorf("audit rows = %d, %v; want 4", n, err)
	}
}

// TestDismissEFOS: a lista negra line dismissed with a motivo, once, noted in the
// proyecto's history, keyed by RFC and status.
func TestDismissEFOS(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	q, user := projectFixture(t, s)
	project := *q.ProjectID
	if err := s.DismissEFOS(ctx, project, "ppr010101ab1", EFOSPresunto, " ", user); !errors.Is(err, ErrEFOSDismissal) {
		t.Errorf("no motivo = %v", err)
	}
	if err := s.DismissEFOS(ctx, project, "PPR010101AB1", EFOSDesvirtuado, "x", user); !errors.Is(err, ErrEFOSDismissal) {
		t.Errorf("a cleared status = %v", err)
	}
	for i := 0; i < 2; i++ {
		if err := s.DismissEFOS(ctx, project, "ppr010101ab1", EFOSPresunto, "Revisado con el contador: desvirtuado", user); err != nil {
			t.Fatal(err)
		}
	}
	got, err := s.EFOSDismissals(ctx, project)
	if err != nil || !got[EFOSDismissalKey("PPR010101AB1", EFOSPresunto)] || got[EFOSDismissalKey("PPR010101AB1", EFOSDefinitivo)] {
		t.Errorf("dismissals = %v, %v", got, err)
	}
	p, _ := s.ProjectByFolio(ctx, "QA0001")
	if !strings.HasPrefix(p.LastBody, "Se descartó el aviso de lista negra del SAT de PPR010101AB1 (presunto), por Rodolfo.\nMotivo: Revisado con el contador") {
		t.Errorf("history = %q", p.LastBody)
	}
	var n int
	s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM quote_comments WHERE body LIKE 'Se descartó%'`).Scan(&n)
	if n != 1 {
		t.Errorf("history notes = %d, want 1", n)
	}
}
