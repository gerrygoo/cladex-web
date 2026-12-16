package web

import (
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/gerrygoo/cladex-web/internal/store"
	"github.com/gerrygoo/cladex-web/internal/views"
)

// Tipos holds the admin-only /tipos-de-cotizacion handlers: the new-type form and
// creating and editing the quote types (docs/planning/tipos-de-cotizacion.md). They are
// listed under their familias on the familias page (issue #56), where a save lands. A
// type's prefix can change at any time; folios already handed out keep the prefix they
// were printed with. Types are never deleted: quotes reference them.
type Tipos struct {
	store *store.Store
}

func NewTipos(s *store.Store) *Tipos {
	return &Tipos{store: s}
}

// List sends the old quote types list (bookmarks, links) to the familias page, which
// lists every type under its familia since issue #56.
func (t *Tipos) List(w http.ResponseWriter, r *http.Request) {
	http.Redirect(w, r, familiasPath, http.StatusMovedPermanently)
}

// NewPage shows the new-type form. ?familia=<id>, from a familia's "Nuevo tipo de
// cotización para esta familia" link, chooses that familia; an unknown one chooses none.
func (t *Tipos) NewPage(w http.ResponseWriter, r *http.Request) {
	var values store.QuoteType
	if id, err := strconv.ParseInt(r.URL.Query().Get("familia"), 10, 64); err == nil && id > 0 {
		values.FamilyID = &id
	}
	t.renderNew(w, r, values, nil, http.StatusOK)
}

func (t *Tipos) renderNew(w http.ResponseWriter, r *http.Request, values store.QuoteType, errs map[string]string, status int) {
	ctx := r.Context()
	families, err := t.store.ListAllFamilies(ctx)
	if err != nil {
		serverError(w, r, err)
		return
	}
	user, _ := UserFromContext(ctx)
	w.WriteHeader(status)
	views.TipoNew(values, families, errs, navUserView(user)).Render(ctx, w)
}

// parseTipoForm reads the type form onto a QuoteType. The prefix is upper-cased and the
// terms tidied one per line; anything else is checked by the store.
func parseTipoForm(r *http.Request) store.QuoteType {
	qt := store.QuoteType{
		Prefix: strings.ToUpper(strings.TrimSpace(r.FormValue("prefix"))),
		Name:   strings.TrimSpace(r.FormValue("name")),
		Terms:  strings.Join(store.SplitTerms(r.FormValue("terms")), "\n"),
		// One line, spaces tidied, as the builders keep what the vendedor types.
		DefaultDeliveryTime: strings.Join(strings.Fields(r.FormValue("default_delivery_time")), " "),
		QuoteTypeBehavior: store.QuoteTypeBehavior{
			FreeLinesOnly:     r.FormValue("free_lines_only") != "",
			HideAddress:       r.FormValue("hide_address") != "",
			SortLast:          r.FormValue("sort_last") != "",
			KgPriced:          r.FormValue("kg_priced") != "",
			CopperPriceMargin: r.FormValue("copper_price_margin") != "",
			Letterhead:        r.FormValue("letterhead"),
		},
	}
	if id, err := strconv.ParseInt(r.FormValue("family_id"), 10, 64); err == nil && id > 0 {
		qt.FamilyID = &id
	}
	// "Fin de mes" sends no days; a number that doesn't parse is refused by the store.
	if r.FormValue("vigencia") == "dias" {
		qt.ValidityDays = -1
		if n, err := strconv.Atoi(strings.TrimSpace(r.FormValue("validity_days"))); err == nil && n >= 1 {
			qt.ValidityDays = n
		}
	}
	return qt
}

// tipoErrors turns what the store refused into the form's field errors, or returns
// false for an error that isn't the form's fault.
func tipoErrors(err error) (map[string]string, bool) {
	switch {
	case errors.Is(err, store.ErrBadPrefix):
		return map[string]string{"prefix": "La serie es una Q seguida de 1 a 5 letras, p. ej. QCCA."}, true
	case errors.Is(err, store.ErrDuplicateSeries):
		return map[string]string{"prefix": "Esa serie ya la tiene o la usó otro tipo de cotización; elige otra."}, true
	case errors.Is(err, store.ErrBadDeliveryTime):
		return map[string]string{"default_delivery_time": fmt.Sprintf("El tiempo de entrega puede tener hasta %d caracteres.", store.MaxDeliveryTime)}, true
	case errors.Is(err, store.ErrBadValidity):
		return map[string]string{"validity_days": "Escribe un número de días de 1 a 365, o elige hasta el fin de mes."}, true
	case errors.Is(err, store.ErrBadLetterhead):
		return map[string]string{"letterhead": "Elige un membrete de la lista."}, true
	}
	return nil, false
}

func (t *Tipos) Create(w http.ResponseWriter, r *http.Request) {
	values := parseTipoForm(r)
	_, err := t.store.CreateQuoteType(r.Context(), values)
	if err == nil {
		http.Redirect(w, r, familiasPath+"?guardado=tipo-creado", http.StatusSeeOther)
		return
	}
	errs, ok := tipoErrors(err)
	if !ok {
		serverError(w, r, err)
		return
	}
	t.renderNew(w, r, values, errs, http.StatusUnprocessableEntity)
}

// loadTipoOrNotFound finds the type named by the {id} path value, writing a 404 and
// returning nil if there isn't one.
func (t *Tipos) loadTipoOrNotFound(w http.ResponseWriter, r *http.Request) *store.QuoteType {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.NotFound(w, r)
		return nil
	}
	qt, err := t.store.QuoteTypeByID(r.Context(), id)
	if err != nil {
		serverError(w, r, err)
		return nil
	}
	if qt == nil {
		http.NotFound(w, r)
	}
	return qt
}

func (t *Tipos) EditPage(w http.ResponseWriter, r *http.Request) {
	qt := t.loadTipoOrNotFound(w, r)
	if qt == nil {
		return
	}
	t.renderEdit(w, r, *qt, *qt, nil, http.StatusOK)
}

func (t *Tipos) renderEdit(w http.ResponseWriter, r *http.Request, saved, values store.QuoteType, errs map[string]string, status int) {
	ctx := r.Context()
	families, err := t.store.ListAllFamilies(ctx)
	if err != nil {
		serverError(w, r, err)
		return
	}
	user, _ := UserFromContext(ctx)
	w.WriteHeader(status)
	views.TipoEdit(saved, values, families, errs, navUserView(user)).Render(ctx, w)
}

func (t *Tipos) Update(w http.ResponseWriter, r *http.Request) {
	saved := t.loadTipoOrNotFound(w, r)
	if saved == nil {
		return
	}
	values := parseTipoForm(r)
	values.ID = saved.ID
	values.FreeLinesOnly = saved.FreeLinesOnly
	err := t.store.UpdateQuoteType(r.Context(), values)
	switch {
	case err == nil:
		http.Redirect(w, r, familiasPath+"?guardado=tipo-editado", http.StatusSeeOther)
		return
	case errors.Is(err, sql.ErrNoRows):
		http.NotFound(w, r)
		return
	}
	errs, ok := tipoErrors(err)
	if !ok {
		serverError(w, r, err)
		return
	}
	t.renderEdit(w, r, *saved, values, errs, http.StatusUnprocessableEntity)
}
