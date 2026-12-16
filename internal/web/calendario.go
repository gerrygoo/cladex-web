package web

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/gerrygoo/cladex-web/internal/store"
	"github.com/gerrygoo/cladex-web/internal/views"
)

// Calendario holds the admin-only /dias-inhabiles handlers (#100 C): a year's días
// inhábiles, the official ones and those an admin added or took off, with a motivo.
type Calendario struct {
	store *store.Store
	now   func() time.Time
}

func NewCalendario(s *store.Store) *Calendario {
	return &Calendario{store: s, now: time.Now}
}

// calendarioPath is the page for year, saying what was done.
func calendarioPath(year int, hecho string) string {
	v := url.Values{"anio": {strconv.Itoa(year)}}
	if hecho != "" {
		v.Set("hecho", hecho)
	}
	return "/dias-inhabiles?" + v.Encode()
}

// yearParam is ?anio= when it is a sensible year, else this year in Mexico City.
func (c *Calendario) yearParam(r *http.Request) int {
	if y, err := strconv.Atoi(r.FormValue("anio")); err == nil && y >= 2000 && y <= 2100 {
		return y
	}
	return store.InMexicoCity(c.now()).Year()
}

// Page handles GET /dias-inhabiles?anio=2027.
func (c *Calendario) Page(w http.ResponseWriter, r *http.Request) {
	msg := map[string]string{"agregado": "Día inhábil agregado.", "quitado": "Ahora es día hábil."}[r.URL.Query().Get("hecho")]
	c.render(w, r, c.yearParam(r), views.CalendarioForm{}, msg, http.StatusOK)
}

func (c *Calendario) render(w http.ResponseWriter, r *http.Request, year int, form views.CalendarioForm, msg string, status int) {
	ctx := r.Context()
	days, err := c.store.ListCalendar(ctx, year)
	if err != nil {
		serverError(w, r, err)
		return
	}
	user, _ := UserFromContext(ctx)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	views.CalendarioPage(views.Calendario{Year: year, Days: days, Form: form, Success: msg}, navUserView(user)).Render(ctx, w)
}

// Cambiar handles POST /dias-inhabiles: "fecha" becomes inhábil ("inhabil"=1) or hábil
// ("inhabil"=0), with its "motivo". A refusal shows the page again with the reason, on
// the add form or on that day's row.
func (c *Calendario) Cambiar(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	user, _ := UserFromContext(ctx)
	day := strings.TrimSpace(r.FormValue("fecha"))
	nonWorking := r.FormValue("inhabil") == "1"
	form := views.CalendarioForm{Day: day, Reason: r.FormValue("motivo"), NonWorking: nonWorking}
	err := c.store.SetDayNonWorking(ctx, day, nonWorking, form.Reason, user.ID)
	year := c.yearParam(r)
	if t, perr := time.Parse("2006-01-02", day); perr == nil {
		year = t.Year()
	}
	switch {
	case err == nil:
		hecho := "quitado"
		if nonWorking {
			hecho = "agregado"
		}
		http.Redirect(w, r, calendarioPath(year, hecho), http.StatusSeeOther)
		return
	case errors.Is(err, store.ErrCalendarDay):
		form.Error = "Elige la fecha."
	case errors.Is(err, store.ErrCalendarReason):
		form.Error = fmt.Sprintf("Escribe el motivo (hasta %d caracteres).", store.MaxCalendarReason)
	case errors.Is(err, store.ErrCalendarWeekend):
		form.Error = "Ese día es sábado o domingo: nunca es día hábil."
	case errors.Is(err, store.ErrCalendarAlready) && nonWorking:
		form.Error = "Ese día ya es inhábil."
	case errors.Is(err, store.ErrCalendarAlready):
		form.Error = "Ese día ya es hábil."
	default:
		serverError(w, r, err)
		return
	}
	c.render(w, r, year, form, "", http.StatusUnprocessableEntity)
}
