package web

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gerrygoo/cladex-web/internal/store"
	"github.com/gerrygoo/cladex-web/internal/views"
)

// Dashboard serves the Dashboard tab (docs/planning/dashboard.md): Mis pendientes, the
// home page (issue #72). Everything on Mis pendientes is the signed-in user's own: each
// store call takes their id, and a pendiente id of someone else's is a 404, the same as
// one that doesn't exist.
type Dashboard struct {
	store *store.Store
	build Build
	now   func() time.Time
}

// NewDashboard returns the Dashboard handlers; build dates the home page's footer.
func NewDashboard(s *store.Store, build Build) *Dashboard {
	return &Dashboard{store: s, build: build, now: time.Now}
}

// announcements are what the screen reader hears after each action on Mis pendientes,
// keyed by the "hecho" param the action redirects with.
var announcements = map[string]string{
	"agregado":   "Pendiente agregado.",
	"prioridad":  "Prioridad guardada.",
	"completado": "Pendiente completado.",
	"reabierto":  "Pendiente reabierto.",
	"ocultos":    "Pendientes completados ocultos.",
	"visibles":   "Pendientes completados visibles.",
	"descartado": "Aviso de lista negra descartado.",
}

// orden is the list's priority order: "asc" or the default "desc".
func orden(v string) string {
	if v == "asc" {
		return "asc"
	}
	return "desc"
}

// MisPendientes handles GET /: the user's pendientes, sorted by priority (?dir=asc for
// lowest first), Completados, and the Vendedores table.
func (d *Dashboard) MisPendientes(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	m := views.MisPendientes{
		Dir:      orden(q.Get("dir")),
		Adding:   q.Get("agregar") == "1",
		Announce: announcements[q.Get("hecho")],
	}
	d.render(w, r, m, http.StatusOK)
}

func (d *Dashboard) render(w http.ResponseWriter, r *http.Request, m views.MisPendientes, status int) {
	ctx := r.Context()
	user, _ := UserFromContext(ctx)
	now := d.now()
	m.Today = store.InMexicoCity(now).Format("2006-01-02")

	// Completados holds everything the user has done (#90), in a box of its own.
	periods, err := d.store.SeguimientoPeriods(ctx, "", "", now)
	if err != nil {
		serverError(w, r, err)
		return
	}
	for i := range periods {
		p := &periods[i]
		switch {
		case p.LastUserID != user.ID: // whoever owns it now (or did when it closed)
		case p.Open():
			m.Items = append(m.Items, views.PendienteItem{Period: p})
		default:
			m.Done = append(m.Done, views.DoneItem{Period: p, At: p.ClosedAt})
		}
	}
	open, err := d.store.OpenPendientes(ctx, user.ID)
	if err != nil {
		serverError(w, r, err)
		return
	}
	for i := range open {
		m.Items = append(m.Items, views.PendienteItem{Pendiente: &open[i]})
	}
	// The cobros vencidos of the user's own proyectos (#100), counted in Mexico City days.
	overdue, err := d.store.ListReceivables(ctx, "", "", store.Filters{"estado": {store.ReceivableVencido}})
	if err != nil {
		serverError(w, r, err)
		return
	}
	todayMX, _ := time.Parse("2006-01-02", m.Today)
	isAdmin := user.Role == store.RoleAdmin
	for _, rc := range overdue {
		due, err := time.Parse("2006-01-02", rc.States.DueOn)
		late := int(todayMX.Sub(due).Hours() / 24)
		// An admin's operations row already has the cobro.
		if isAdmin || rc.UserID != user.ID || err != nil || late < 1 {
			continue
		}
		m.Items = append(m.Items, views.PendienteItem{Cobro: &views.CobroVencido{Receivable: rc, DaysLate: late}})
	}
	if isAdmin {
		rows, err := d.opsRows(ctx, todayMX)
		if err != nil {
			serverError(w, r, err)
			return
		}
		for i := range rows {
			m.Items = append(m.Items, views.PendienteItem{Ops: &rows[i]})
		}
	}
	done, err := d.store.CompletedPendientes(ctx, user.ID, time.Time{})
	if err != nil {
		serverError(w, r, err)
		return
	}
	for i := range done {
		at, _ := time.Parse(time.RFC3339Nano, done[i].CompletedAt)
		m.Done = append(m.Done, views.DoneItem{Pendiente: &done[i], At: at})
	}
	views.SortPendientes(m.Items, m.Dir)
	views.SortDone(m.Done)
	if m.HideDone, err = d.store.CompletadosHidden(ctx, user.ID); err != nil {
		serverError(w, r, err)
		return
	}

	if m.Sales, err = d.store.SalesDashboard(ctx, today(r)); err != nil {
		serverError(w, r, err)
		return
	}
	m.Built, m.Now, m.BuildSHA = d.build.Time, now, d.build.SHA
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	views.MisPendientesPage(m, navUserView(user)).Render(ctx, w)
}

// opsRows are the operations pendientes (#100 A): one per proyecto en curso (Cerrado ·
// Ganado included) that still needs something, built from what each one has.
func (d *Dashboard) opsRows(ctx context.Context, today time.Time) ([]views.OpsRow, error) {
	projects, err := d.store.ListProjects(ctx, "", "", "", store.Filters{"etapa": {store.StageEnCurso, store.StageCerrado}})
	if err != nil {
		return nil, err
	}
	receivables, err := d.store.ListReceivables(ctx, "", "", nil)
	if err != nil {
		return nil, err
	}
	byProject := map[int64]*store.Receivable{}
	for i := range receivables {
		byProject[receivables[i].ID] = &receivables[i]
	}
	cal, err := d.store.LoadCalendar(ctx, today.Year()-2, today.Year()+1)
	if err != nil {
		return nil, err
	}
	efos := map[int64]store.EFOSCheck{}
	var out []views.OpsRow
	for _, p := range projects {
		in := views.OpsInput{Project: p, Receivable: byProject[p.ID], Cal: cal, Today: today,
			Deliveries: map[int64]*store.Delivery{}, SupplierPayments: map[int64][]store.SupplierPayment{},
			SupplierEFOS: map[int64]store.EFOSCheck{}, SupplierRFC: map[int64]string{}}
		if in.Orders, err = d.store.ListProjectPurchaseOrders(ctx, p.ID); err != nil {
			return nil, err
		}
		if in.Payables, err = d.store.ProjectPayables(ctx, p.ID); err != nil {
			return nil, err
		}
		for _, o := range in.Orders {
			if o.Status != store.POConfirmada {
				continue
			}
			if in.Deliveries[o.ID], err = d.store.DeliveryOf(ctx, o); err != nil {
				return nil, err
			}
			if pa, ok := in.Payables[o.ID]; ok {
				if in.SupplierPayments[pa.ID], err = d.store.SupplierPayments(ctx, pa.ID); err != nil {
					return nil, err
				}
				if o.SupplierID != nil {
					in.SupplierRFC[*o.SupplierID] = pa.SupplierRFC
				}
			}
			if o.SupplierID != nil {
				e, ok := efos[*o.SupplierID]
				if !ok {
					if e, err = d.store.SupplierEFOS(ctx, *o.SupplierID); err != nil {
						return nil, err
					}
					efos[*o.SupplierID] = e
				}
				in.SupplierEFOS[*o.SupplierID] = e
			}
		}
		if in.Payments, err = d.store.ListPayments(ctx, p.ID); err != nil {
			return nil, err
		}
		if in.Dismissed, err = d.store.EFOSDismissals(ctx, p.ID); err != nil {
			return nil, err
		}
		if row := views.BuildOpsRow(in); len(row.Lines) > 0 {
			out = append(out, row)
		}
	}
	return out, nil
}

// DescartarListaNegra handles POST /proyectos/{folio}/lista-negra/descartar (admin,
// #100 A.8): dismisses the proyecto's lista negra line of "rfc" at status "efos" with its
// "motivo", and goes back to Mis pendientes.
func (d *Dashboard) DescartarListaNegra(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	user, _ := UserFromContext(ctx)
	p, err := d.store.ProjectByFolio(ctx, r.PathValue("folio"))
	if err != nil {
		serverError(w, r, err)
		return
	}
	if p == nil {
		http.NotFound(w, r)
		return
	}
	err = d.store.DismissEFOS(ctx, p.ID, r.FormValue("rfc"), r.FormValue("efos"), r.FormValue("motivo"), user.ID)
	if errors.Is(err, store.ErrEFOSDismissal) {
		http.Error(w, "escribe el motivo para descartar el aviso", http.StatusBadRequest)
		return
	}
	if err != nil {
		serverError(w, r, err)
		return
	}
	back(w, r, "descartado")
}

// back redirects to Mis pendientes in the order the form was in, saying what was done.
func back(w http.ResponseWriter, r *http.Request, hecho string) {
	v := url.Values{"hecho": {hecho}}
	if orden(r.FormValue("orden")) == "asc" {
		v.Set("sort", "prioridad")
		v.Set("dir", "asc")
	}
	http.Redirect(w, r, "/?"+v.Encode(), http.StatusSeeOther)
}

// AgregarPendiente handles POST /pendientes: a new pendiente libre with its
// "descripcion" and "prioridad" (media when missing), dated today.
func (d *Dashboard) AgregarPendiente(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	user, _ := UserFromContext(ctx)
	body := strings.TrimSpace(r.FormValue("descripcion"))
	priority := r.FormValue("prioridad")
	if priority == "" {
		priority = store.PriorityMedia
	}
	if store.PriorityRank(priority) == 0 {
		http.Error(w, "prioridad desconocida", http.StatusBadRequest)
		return
	}
	var msg string
	switch {
	case body == "":
		msg = "Escribe qué tienes pendiente."
	case utf8.RuneCountInString(body) > store.MaxPendienteLen:
		msg = "La descripción no puede pasar de " + strconv.Itoa(store.MaxPendienteLen) + " caracteres."
	}
	if msg != "" {
		status := http.StatusUnprocessableEntity
		if r.Header.Get("HX-Request") == "true" {
			status = http.StatusOK // htmx only swaps a 2xx
		}
		d.render(w, r, views.MisPendientes{
			Dir: orden(r.FormValue("orden")), Adding: true, Body: body, Priority: priority,
			Errors: map[string]string{"descripcion": msg}, Announce: msg,
		}, status)
		return
	}
	if _, err := d.store.AddPendiente(ctx, user.ID, body, priority); err != nil {
		serverError(w, r, err)
		return
	}
	back(w, r, "agregado")
}

// pendienteID reads the {id} of a pendiente route, answering 404 for one that isn't a number.
func pendienteID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.NotFound(w, r)
		return 0, false
	}
	return id, true
}

// pendienteDone finishes a write on one pendiente: 404 when it isn't the user's (or
// isn't in a state for it), back to the list otherwise.
func pendienteDone(w http.ResponseWriter, r *http.Request, err error, hecho string) {
	switch {
	case errors.Is(err, store.ErrPendienteNotFound):
		http.Error(w, "pendiente no encontrado", http.StatusNotFound)
	case err != nil:
		serverError(w, r, err)
	default:
		back(w, r, hecho)
	}
}

// Prioridad handles POST /pendientes/{id}/prioridad: changes an open pendiente libre's
// "prioridad".
func (d *Dashboard) Prioridad(w http.ResponseWriter, r *http.Request) {
	id, ok := pendienteID(w, r)
	if !ok {
		return
	}
	priority := r.FormValue("prioridad")
	if store.PriorityRank(priority) == 0 {
		http.Error(w, "prioridad desconocida", http.StatusBadRequest)
		return
	}
	user, _ := UserFromContext(r.Context())
	pendienteDone(w, r, d.store.SetPendientePriority(r.Context(), user.ID, id, priority), "prioridad")
}

// Completar handles POST /pendientes/{id}/completar: checks off an open pendiente libre.
func (d *Dashboard) Completar(w http.ResponseWriter, r *http.Request) {
	id, ok := pendienteID(w, r)
	if !ok {
		return
	}
	user, _ := UserFromContext(r.Context())
	pendienteDone(w, r, d.store.CompletePendiente(r.Context(), user.ID, id, d.now()), "completado")
}

// Reabrir handles POST /pendientes/{id}/reabrir: puts a completed pendiente libre back.
func (d *Dashboard) Reabrir(w http.ResponseWriter, r *http.Request) {
	id, ok := pendienteID(w, r)
	if !ok {
		return
	}
	user, _ := UserFromContext(r.Context())
	pendienteDone(w, r, d.store.ReopenPendiente(r.Context(), user.ID, id), "reabierto")
}

// Equipo handles GET /dashboard/equipo (admin, issue #70): each person's seguimiento in a
// period ("periodo" semana, mes, the default, or rango with "desde" and "hasta"), for some
// people (the Persona column filter) and from a probabilidad mínima ("prob").
func (d *Dashboard) Equipo(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	q := r.URL.Query()
	now := d.now()
	e := views.Equipo{Periodo: q.Get("periodo")}
	if e.Periodo != "semana" && e.Periodo != "rango" {
		e.Periodo = "mes"
	}
	e.Desde, e.Hasta, e.Error = equipoRange(e.Periodo, q.Get("desde"), q.Get("hasta"), now)
	if e.Error != "" {
		e.Periodo = "mes"
		e.Desde, e.Hasta, _ = equipoRange("mes", "", "", now)
	}
	if p, err := strconv.Atoi(q.Get("prob")); err == nil && store.ProbabilityLabel(p) != "" {
		e.MinProb = p
	}
	e.LV = views.ListView{Base: "/dashboard/equipo", Filters: store.Filters{}, Keep: url.Values{"periodo": {e.Periodo}}}
	if e.Periodo == "rango" {
		e.LV.Keep.Set("desde", e.Desde)
		e.LV.Keep.Set("hasta", e.Hasta)
	}
	if e.MinProb > 0 {
		e.LV.Keep.Set("prob", strconv.Itoa(e.MinProb))
	}
	f := store.TeamFilter{From: e.Desde, To: e.Hasta, MinProbability: e.MinProb}
	if names := filterParams(r)["persona.is"]; len(names) > 0 {
		e.LV.Filters["persona.is"] = names
		users, err := d.store.ActiveUsers(ctx)
		if err != nil {
			serverError(w, r, err)
			return
		}
		for _, u := range users {
			for _, n := range names {
				if strings.EqualFold(u.Username, n) {
					f.Users = append(f.Users, u.ID)
				}
			}
		}
		if len(f.Users) == 0 {
			f.Users = []int64{-1} // nobody chosen exists any more: show nobody
		}
	}
	team, err := d.store.TeamDashboard(ctx, f, now)
	if err != nil {
		serverError(w, r, err)
		return
	}
	e.Team = team
	user, _ := UserFromContext(ctx)
	views.EquipoPage(e, navUserView(user)).Render(ctx, w)
}

// equipoRange is the days (YYYY-MM-DD, Mexico City) a periodo covers: this week, Monday
// to Sunday; this month; or desde to hasta. A rango without both days, or backwards, is
// an error message.
func equipoRange(periodo, desde, hasta string, now time.Time) (from, to, errMsg string) {
	today := store.InMexicoCity(now)
	day := time.Date(today.Year(), today.Month(), today.Day(), 0, 0, 0, 0, today.Location())
	switch periodo {
	case "semana":
		monday := day.AddDate(0, 0, -((int(day.Weekday()) + 6) % 7))
		return monday.Format("2006-01-02"), monday.AddDate(0, 0, 6).Format("2006-01-02"), ""
	case "rango":
		a, errA := time.Parse("2006-01-02", desde)
		b, errB := time.Parse("2006-01-02", hasta)
		if errA != nil || errB != nil || b.Before(a) {
			return "", "", "Para un rango, elige el día Desde y el día Hasta, el primero antes del segundo."
		}
		return desde, hasta, ""
	}
	first := time.Date(day.Year(), day.Month(), 1, 0, 0, 0, 0, day.Location())
	return first.Format("2006-01-02"), first.AddDate(0, 1, -1).Format("2006-01-02"), ""
}

// Completados handles POST /pendientes/completados (#90): "ocultar" 1 hides the user's
// Completados, 0 shows it again; the choice is remembered for the next visit.
func (d *Dashboard) Completados(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	user, _ := UserFromContext(ctx)
	hide := r.FormValue("ocultar") == "1"
	if err := d.store.SetCompletadosHidden(ctx, user.ID, hide); err != nil {
		serverError(w, r, err)
		return
	}
	if hide {
		back(w, r, "ocultos")
	} else {
		back(w, r, "visibles")
	}
}
