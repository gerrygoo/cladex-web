package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
	"unicode/utf8"
)

// Calendario de días inhábiles (#100 C; migrations/0062_dias_inhabiles.sql). A día hábil
// is Monday to Friday unless it is non-working: an official día de descanso obligatorio
// (OfficialHolidays) that no admin took off, or a day an admin added.

// Holiday is an official día de descanso obligatorio: its day (YYYY-MM-DD) and name.
type Holiday struct {
	Day  string
	Name string
}

// OfficialHolidays are Mexico's días de descanso obligatorio in year (Ley Federal del
// Trabajo, art. 74), in date order: 1 de enero; the first Monday of February; the third
// Monday of March; 1 de mayo; 16 de septiembre; 1 de octubre every six years, when the
// Poder Ejecutivo Federal changes hands (2024, 2030…); the third Monday of November; and
// 25 de diciembre. Election days aren't here: an admin adds them.
func OfficialHolidays(year int) []Holiday {
	day := func(m time.Month, d int) string { return civil(year, m, d).Format(dayLayout) }
	h := []Holiday{
		{day(time.January, 1), "Año Nuevo"},
		{nthMonday(year, time.February, 1), "Día de la Constitución"},
		{nthMonday(year, time.March, 3), "Natalicio de Benito Juárez"},
		{day(time.May, 1), "Día del Trabajo"},
		{day(time.September, 16), "Día de la Independencia"},
	}
	if year >= 2024 && (year-2024)%6 == 0 {
		h = append(h, Holiday{day(time.October, 1), "Transmisión del Poder Ejecutivo Federal"})
	}
	return append(h,
		Holiday{nthMonday(year, time.November, 3), "Día de la Revolución"},
		Holiday{day(time.December, 25), "Navidad"},
	)
}

const dayLayout = "2006-01-02"

// civil is a calendar day, at midnight UTC so that adding days never meets a DST change.
func civil(year int, m time.Month, d int) time.Time {
	return time.Date(year, m, d, 0, 0, 0, 0, time.UTC)
}

// nthMonday is the nth Monday of month in year, as YYYY-MM-DD.
func nthMonday(year int, month time.Month, n int) string {
	first := civil(year, month, 1)
	offset := (int(time.Monday) - int(first.Weekday()) + 7) % 7
	return first.AddDate(0, 0, offset+7*(n-1)).Format(dayLayout)
}

// CalendarChange is a change an admin made to the calendar: a day added as non-working,
// or an official one taken off (NonWorking false), with its motivo.
type CalendarChange struct {
	ID         int64
	Day        string
	NonWorking bool
	Reason     string
	UserName   string
	CreatedAt  string
}

// CalendarDay is a non-working weekday of a year as the calendar page lists it: an
// official holiday (Official, with its Name), one an admin added (Change set,
// NonWorking), or an official one an admin took off (Change set, !NonWorking: it is
// a día hábil after all).
type CalendarDay struct {
	Day      string
	Name     string
	Official bool
	Change   *CalendarChange
}

// NonWorking says whether the day is inhábil as listed.
func (d CalendarDay) NonWorking() bool { return d.Change == nil || d.Change.NonWorking }

// MaxCalendarReason is how long a motivo may be, in characters.
const MaxCalendarReason = 200

var (
	// ErrCalendarDay: not a day (YYYY-MM-DD).
	ErrCalendarDay = errors.New("store: calendar: bad day")
	// ErrCalendarReason: the motivo is empty or longer than MaxCalendarReason.
	ErrCalendarReason = errors.New("store: calendar: motivo required")
	// ErrCalendarWeekend: Saturday and Sunday are never días hábiles already.
	ErrCalendarWeekend = errors.New("store: calendar: a weekend day")
	// ErrCalendarAlready: the day is already non-working (adding), or already a día hábil
	// (taking it off).
	ErrCalendarAlready = errors.New("store: calendar: nothing to change")
)

// ListCalendar returns year's non-working weekdays and the official ones taken off, in
// date order.
func (s *Store) ListCalendar(ctx context.Context, year int) ([]CalendarDay, error) {
	changes, err := s.calendarChanges(ctx, fmt.Sprintf("%04d-01-01", year), fmt.Sprintf("%04d-12-31", year))
	if err != nil {
		return nil, err
	}
	byDay := map[string]*CalendarDay{}
	var out []*CalendarDay
	for _, h := range OfficialHolidays(year) {
		if t, _ := time.Parse(dayLayout, h.Day); !IsWeekday(t) {
			continue // 1 de enero on a Sunday changes nothing
		}
		d := &CalendarDay{Day: h.Day, Name: h.Name, Official: true}
		byDay[h.Day] = d
		out = append(out, d)
	}
	for i := range changes {
		c := &changes[i]
		if d := byDay[c.Day]; d != nil {
			d.Change = c
			continue
		}
		d := &CalendarDay{Day: c.Day, Change: c}
		byDay[c.Day] = d
		out = append(out, d)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Day < out[j].Day })
	list := make([]CalendarDay, len(out))
	for i, d := range out {
		list[i] = *d
	}
	return list, nil
}

func (s *Store) calendarChanges(ctx context.Context, from, to string) ([]CalendarChange, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT n.id, n.day, n.non_working, n.reason, u.name, n.created_at
		FROM non_working_days n JOIN users u ON u.id = n.created_by
		WHERE n.day BETWEEN ? AND ? ORDER BY n.day`, from, to)
	if err != nil {
		return nil, fmt.Errorf("store: calendar changes: %w", err)
	}
	defer rows.Close()
	var out []CalendarChange
	for rows.Next() {
		var c CalendarChange
		if err := rows.Scan(&c.ID, &c.Day, &c.NonWorking, &c.Reason, &c.UserName, &c.CreatedAt); err != nil {
			return nil, fmt.Errorf("store: calendar changes: %w", err)
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// SetDayNonWorking makes day inhábil (nonWorking) or hábil, with motivo reason, by
// userID. Adding a day that the rule already makes inhábil, or taking off one that is
// already hábil, is ErrCalendarAlready; a weekend is ErrCalendarWeekend. Undoing an
// admin's change (adding back an official day taken off, taking off a day added) puts
// the day back on the rule: its row goes, and the audit log keeps who and when.
func (s *Store) SetDayNonWorking(ctx context.Context, day string, nonWorking bool, reason string, userID int64) error {
	t, err := time.Parse(dayLayout, day)
	if err != nil {
		return ErrCalendarDay
	}
	reason = strings.Join(strings.Fields(reason), " ")
	if reason == "" || utf8.RuneCountInString(reason) > MaxCalendarReason {
		return ErrCalendarReason
	}
	if !IsWeekday(t) {
		return ErrCalendarWeekend
	}
	official := false
	for _, h := range OfficialHolidays(t.Year()) {
		official = official || h.Day == day
	}
	return s.inTx(ctx, "set non-working day", func(tx *sql.Tx) error {
		var current *bool
		var nw bool
		switch err := tx.QueryRowContext(ctx, `SELECT non_working FROM non_working_days WHERE day = ?`, day).Scan(&nw); {
		case err == nil:
			current = &nw
		case !errors.Is(err, sql.ErrNoRows):
			return err
		}
		inhabil := official
		if current != nil {
			inhabil = *current
		}
		if inhabil == nonWorking {
			return ErrCalendarAlready
		}
		if current != nil { // back to the rule
			_, err := tx.ExecContext(ctx, `DELETE FROM non_working_days WHERE day = ?`, day)
			return err
		}
		_, err := tx.ExecContext(ctx, `INSERT INTO non_working_days (day, non_working, reason, created_by) VALUES (?, ?, ?, ?)`,
			day, nonWorking, reason, userID)
		return err
	})
}

// Calendar answers which days are hábiles over a span of years: weekends and the
// non-working days of the calendar are not.
type Calendar struct {
	nonWorking map[string]bool
}

// OfficialCalendar is the calendar of the years from..to with only the official
// holidays, as if no admin had changed anything.
func OfficialCalendar(from, to int) Calendar {
	cal := Calendar{nonWorking: map[string]bool{}}
	for y := from; y <= to; y++ {
		for _, h := range OfficialHolidays(y) {
			cal.nonWorking[h.Day] = true
		}
	}
	return cal
}

// LoadCalendar reads the calendar for the years from..to (inclusive).
func (s *Store) LoadCalendar(ctx context.Context, from, to int) (Calendar, error) {
	cal := OfficialCalendar(from, to)
	changes, err := s.calendarChanges(ctx, fmt.Sprintf("%04d-01-01", from), fmt.Sprintf("%04d-12-31", to))
	if err != nil {
		return Calendar{}, err
	}
	for _, c := range changes {
		cal.nonWorking[c.Day] = c.NonWorking
	}
	return cal, nil
}

// IsWorkday says whether t's calendar day is a día hábil.
func (c Calendar) IsWorkday(t time.Time) bool {
	return IsWeekday(t) && !c.nonWorking[t.Format(dayLayout)]
}

// AddWorkdays is the día hábil n días hábiles after t's day (n ≥ 1), as a calendar day
// at midnight UTC: the 5th día hábil after Monday 4 Jan 2027 is Monday 11 Jan.
func (c Calendar) AddWorkdays(t time.Time, n int) time.Time {
	d := civil(t.Year(), t.Month(), t.Day())
	for n > 0 {
		d = d.AddDate(0, 0, 1)
		if c.IsWorkday(d) {
			n--
		}
	}
	return d
}

// WorkdaysBetween counts the días hábiles after from's day up to and including to's: 1
// from a Monday to the Tuesday, 0 when to isn't after from.
func (c Calendar) WorkdaysBetween(from, to time.Time) int {
	d := civil(from.Year(), from.Month(), from.Day())
	end := civil(to.Year(), to.Month(), to.Day())
	n := 0
	for d.Before(end) {
		d = d.AddDate(0, 0, 1)
		if c.IsWorkday(d) {
			n++
		}
	}
	return n
}

// LastWorkdays are the last n días hábiles of year's month, earliest first: in December
// 2026 (25 a holiday, 31 a Thursday) the last 3 are 29, 30 and 31.
func (c Calendar) LastWorkdays(year int, month time.Month, n int) []time.Time {
	var out []time.Time
	for d := civil(year, month+1, 0); d.Month() == month && len(out) < n; d = d.AddDate(0, 0, -1) {
		if c.IsWorkday(d) {
			out = append([]time.Time{d}, out...)
		}
	}
	return out
}
