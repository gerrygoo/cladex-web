package web

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"github.com/gerrygoo/cladex-web/internal/money"
	"github.com/gerrygoo/cladex-web/internal/store"
	"github.com/gerrygoo/cladex-web/internal/views"
)

// A price list prices every product of the tipo's familia as a quote of that tipo would,
// takes edited quantities (0 leaves a product off), and, generated for a lead, is kept
// with its PDF and written to the lead's history (#82, slice L3).
func TestPriceListForLead(t *testing.T) {
	a := newTestAuth(t)
	q := newTestQuotes(t, a)
	h := NewPriceLists(q)
	userID := createTestUser(t, a, "vendedor1", "vendedor", "hunter2")
	_, flatID, costID := seedQuoteBuilderFixtures(t, a)
	setDefaultMarginPercent(t, a, userID, "30") // $70 → $100.00, $45 → $64.29
	ctx := context.Background()
	qaID, _ := a.store.QuoteTypeIDByPrefix(ctx, "QA")
	qa := strconv.FormatInt(qaID, 10)
	leadID, err := a.store.CreateLead(ctx, store.LeadInput{ContactName: "Juan Pérez", Company: "Eléctrica Norte", Phone: "55", UserID: userID}, "", userID)
	if err != nil {
		t.Fatal(err)
	}
	lead := strconv.FormatInt(leadID, 10)

	rec := doForm(t, a, userID, h.NewPage, "GET", "/listas-de-precios/nueva?tipo="+qa+"&lead="+lead, nil, nil, false)
	body := rec.Body.String()
	if rec.Code != http.StatusOK || !strings.Contains(body, "Foco LED") || !strings.Contains(body, "Cable THW 14") ||
		!strings.Contains(body, "$100.00") || !strings.Contains(body, "$64.29") || !strings.Contains(body, `value="Juan Pérez · Eléctrica Norte"`) {
		t.Fatalf("NewPage = %d:\n%s", rec.Code, body)
	}
	// #85: a Partida column, and "Otro margen (%)" hidden until Otro margen is picked.
	// #98: the margin and each quantity recalculate the prices in place.
	recalc := `hx-post="/listas-de-precios/nueva" hx-select="#price-list-builder" hx-swap="outerHTML" hx-target="#price-list-builder"`
	for _, want := range []string{`<th class="num">Partida</th>`, `<span id="margin-custom" hidden>`, "margin.js",
		`<div id="price-list-builder" tabindex="-1" data-announce="Precios recalculados. Total: $`,
		`id="margin-select" ` + recalc + ` hx-trigger="change delay:20ms"`,
		`id="qty-` + strconv.FormatInt(flatID, 10) + `" name="qty_` + strconv.FormatInt(flatID, 10) + `"`} {
		if !strings.Contains(body, want) {
			t.Errorf("NewPage missing %q", want)
		}
	}
	if n := strings.Count(body, recalc+` hx-trigger="change"`); n < 3 { // the % field and both quantities
		t.Errorf("%d fields recalculate on change, want at least 3", n)
	}

	// #98: a new list starts with the tipo's default delivery time; a recalculation keeps
	// what the form says, even emptied.
	qaType, _ := a.store.QuoteTypeByID(ctx, qaID)
	qaType.DefaultDeliveryTime = "3 a 4 semanas"
	qaType.Terms = "Tiempo de entrega: " + store.DeliveryTimeToken
	if err := a.store.UpdateQuoteType(ctx, *qaType); err != nil {
		t.Fatal(err)
	}
	if body := doForm(t, a, userID, h.NewPage, "GET", "/listas-de-precios/nueva?tipo="+qa+"&lead="+lead, nil, nil, false).Body.String(); !strings.Contains(body, `name="delivery_time" value="3 a 4 semanas"`) {
		t.Error("a new list doesn't start with the default delivery time")
	}
	if body := doForm(t, a, userID, h.Build, "POST", "/listas-de-precios/nueva", nil, url.Values{"tipo": {qa}, "lead": {lead}, "delivery_time": {""}}, false).Body.String(); !strings.Contains(body, `name="delivery_time" value=""`) {
		t.Error("an emptied delivery time came back filled")
	}

	form := func(extra url.Values) url.Values {
		f := url.Values{"tipo": {qa}, "lead": {lead}, "para": {"Juan Pérez"}, "delivery_time": {"2 semanas"},
			"qty_" + strconv.FormatInt(flatID, 10): {"10"}, "qty_" + strconv.FormatInt(costID, 10): {"0"}}
		for k, v := range extra {
			f[k] = v
		}
		return f
	}
	rec = doForm(t, a, userID, h.Build, "POST", "/listas-de-precios/nueva", nil, form(nil), false)
	if body := rec.Body.String(); rec.Code != http.StatusOK || !strings.Contains(body, "$1,000.00") || !strings.Contains(body, "No va en la lista") {
		t.Fatalf("Recalcular = %d", rec.Code)
	}
	if body := rec.Body.String(); !strings.Contains(body, `<td class="num">1</td>`) {
		t.Errorf("the product on the list isn't Partida 1")
	}
	rec = doForm(t, a, userID, h.Build, "POST", "/listas-de-precios/nueva", nil, form(url.Values{"margin_option_id": {views.CustomMarginValue}, "margin_pct": {"20"}}), false)
	if body := rec.Body.String(); !strings.Contains(body, `<span id="margin-custom">`) || !strings.Contains(body, `name="margin_pct" id="margin-pct" value="20"`) {
		t.Errorf("Otro margen picked doesn't show its percentage")
	}
	rec = doForm(t, a, userID, h.Build, "POST", "/listas-de-precios/nueva", nil, form(url.Values{"generar": {"1"}, "qty_" + strconv.FormatInt(costID, 10): {"x"}}), false)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("Generar with a bad quantity = %d, want 422", rec.Code)
	}
	rec = doForm(t, a, userID, h.Build, "POST", "/listas-de-precios/nueva", nil, form(url.Values{"generar": {"1"}}), false)
	if rec.Code != http.StatusSeeOther || !strings.HasPrefix(rec.Header().Get("Location"), "/leads/"+lead+"?lista=") {
		t.Fatalf("Generar = %d → %q: %s", rec.Code, rec.Header().Get("Location"), rec.Body.String())
	}

	lists, err := a.store.ListPriceLists(ctx, leadID)
	if err != nil || len(lists) != 1 {
		t.Fatalf("lead's lists = %+v, %v", lists, err)
	}
	pl := lists[0]
	if pl.Lines != 1 || pl.MarginMicros != 300_000 || pl.Recipient != "Juan Pérez" || pl.ValidUntil == "" {
		t.Errorf("kept list = %+v", pl)
	}
	comments, _ := a.store.ListLeadComments(ctx, leadID)
	if len(comments) != 1 || !strings.Contains(comments[0].Body, "Lista de precios") || !strings.Contains(comments[0].Body, "1 productos") {
		t.Errorf("lead history = %+v", comments)
	}
	id := strconv.FormatInt(pl.ID, 10)
	rec = doForm(t, a, userID, h.PDF, "GET", "/listas-de-precios/"+id+"/pdf/x.pdf", map[string]string{"id": id, "name": "x.pdf"}, nil, false)
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "application/pdf" || !strings.HasPrefix(rec.Body.String(), "%PDF") {
		t.Errorf("PDF = %d %q", rec.Code, rec.Header().Get("Content-Type"))
	}

	rec = doForm(t, a, userID, h.List, "GET", "/listas-de-precios", nil, nil, false)
	if body := rec.Body.String(); rec.Code != http.StatusOK || !strings.Contains(body, "Juan Pérez") || strings.Contains(body, ">QL") {
		t.Errorf("List = %d, or it offers QL", rec.Code)
	}
	qlID, _ := a.store.QuoteTypeIDByPrefix(ctx, "QL")
	rec = doForm(t, a, userID, h.NewPage, "GET", "/listas-de-precios/nueva?tipo="+strconv.FormatInt(qlID, 10), nil, nil, false)
	if rec.Code != http.StatusNotFound {
		t.Errorf("a QL list = %d, want 404", rec.Code)
	}
}

// A CCS list shows each metre's kilos and prices from the material's price per kilo, at
// the margin picked, Otro margen included.
func TestPriceListCCS(t *testing.T) {
	a := newTestAuth(t)
	q := newTestQuotes(t, a)
	h := NewPriceLists(q)
	userID := createTestUser(t, a, "vendedor1", "vendedor", "hunter2")
	seedQuoteBuilderFixtures(t, a)
	ccsID, _ := seedCCSProduct(t, a)
	ctx := context.Background()
	qsID, _ := a.store.QuoteTypeIDByPrefix(ctx, "QS")
	qs := strconv.FormatInt(qsID, 10)
	ccsMargin := typeMarginOption(t, a, "QS", "CCS & AC")

	// 0.1723 kg × $160 = $27.568; ÷ (1 − 0.2955) = $39.13; at Otro margen 50%, $55.14.
	f := url.Values{"tipo": {qs}, "margin_option_id": {strconv.FormatInt(ccsMargin.ID, 10)}, "qty_" + strconv.FormatInt(ccsID, 10): {"1"}}
	rec := doForm(t, a, userID, h.Build, "POST", "/listas-de-precios/nueva", nil, f, false)
	if body := rec.Body.String(); rec.Code != http.StatusOK || !strings.Contains(body, "Kg por metro") || !strings.Contains(body, "0.1723") || !strings.Contains(body, "39.13") {
		t.Fatalf("CCS list = %d:\n%s", rec.Code, body)
	}
	f.Set("margin_option_id", "custom")
	f.Set("margin_pct", "50")
	rec = doForm(t, a, userID, h.Build, "POST", "/listas-de-precios/nueva", nil, f, false)
	if body := rec.Body.String(); !strings.Contains(body, "55.14") {
		t.Errorf("Otro margen 50%% didn't price to $55.14")
	}
}

// On a QCCS list every margin shows its price per kg, and Otro margen takes either the
// percentage or that price. The one typed stays exact through Recalcular and Generar PDF:
// the percentage is shown rounded, and pricing from it would change the list (#85).
func TestPriceListKgPrice(t *testing.T) {
	a := newTestAuth(t)
	q := newTestQuotes(t, a)
	h := NewPriceLists(q)
	userID := createTestUser(t, a, "vendedor1", "vendedor", "hunter2")
	seedQuoteBuilderFixtures(t, a)
	ccsID, _ := seedCCSProduct(t, a)
	ctx := context.Background()
	qsID, _ := a.store.QuoteTypeIDByPrefix(ctx, "QS")
	ccsMargin := typeMarginOption(t, a, "QS", "CCS & AC")
	f := url.Values{"tipo": {strconv.FormatInt(qsID, 10)}, "margin_option_id": {strconv.FormatInt(ccsMargin.ID, 10)},
		"qty_" + strconv.FormatInt(ccsID, 10): {"1"}}
	build := func(wants ...string) {
		t.Helper()
		rec := doForm(t, a, userID, h.Build, "POST", "/listas-de-precios/nueva", nil, f, false)
		for _, want := range wants {
			if body := rec.Body.String(); rec.Code != http.StatusOK || !strings.Contains(body, want) {
				t.Errorf("list = %d, missing %q:\n%s", rec.Code, want, body)
			}
		}
	}

	// A menu option: $160 / (1 − 0.2955) = $227.11, read-only.
	build(`<span id="margin-custom">`, `data-copper-cost="160"`, "Precio CCS 30% ($/kg)", `id="copper-price" value="227.11" size="9" readonly`)

	// Otro margen by percentage: $160 / (1 − 0.2795) = $222.07.
	f.Set("margin_option_id", "custom")
	f.Set("margin_edited", "pct")
	f.Set("margin_pct", "27.95")
	build(`id="copper-price" value="222.07"`, `id="margin-edited" value=""`)

	// By price per kg: 0.1723 kg × $200.03 = $34.47 a metre. The 20.01% it shows would
	// give $34.46. The page keeps saying the price was typed, so posting it again as it
	// is (what the browser does next) prices the same.
	f.Set("margin_edited", "copper")
	f.Set("copper_price", "200.03")
	f.Set("margin_pct", "20.01")
	build("34.47", `name="margin_pct" id="margin-pct" value="20.01"`, `id="copper-price" value="200.03"`, `id="margin-edited" value="copper"`)
	build("34.47", `id="margin-edited" value="copper"`)
	f.Set("generar", "1")
	if rec := doForm(t, a, userID, h.Build, "POST", "/listas-de-precios/nueva", nil, f, false); rec.Code != http.StatusSeeOther {
		t.Fatalf("Generar = %d: %s", rec.Code, rec.Body.String())
	}
	if lists, err := a.store.ListPriceLists(ctx, 0); err != nil || len(lists) != 1 || lists[0].MarginMicros != 200_120 {
		t.Errorf("kept list = %+v, %v; want the price's own margin, 20.012%%", lists, err)
	}
	f.Del("generar")

	// A price at or below the cost is refused and stays as typed, still the one edited.
	f.Set("copper_price", "150")
	build(`id="copper-price" value="150"`, `id="margin-edited" value="copper"`, `<p class="error">`)

	// Familias not priced per kg don't have the field.
	qaID, _ := a.store.QuoteTypeIDByPrefix(ctx, "QA")
	rec := doForm(t, a, userID, h.NewPage, "GET", "/listas-de-precios/nueva?tipo="+strconv.FormatInt(qaID, 10), nil, nil, false)
	if body := rec.Body.String(); strings.Contains(body, "copper-price") || strings.Contains(body, "$/kg") {
		t.Error("a QA list shows a price per kg")
	}
}

// QALC works the same, against its products' own cost per kg; with different costs there
// is no single price per kg, and the page says why.
func TestPriceListKgPriceQALC(t *testing.T) {
	a := newTestAuth(t)
	q := newTestQuotes(t, a)
	h := NewPriceLists(q)
	userID := createTestUser(t, a, "vendedor1", "vendedor", "hunter2")
	seedQuoteBuilderFixtures(t, a)
	ctx := context.Background()
	familyID := createQGFamily(t, a, "Cable Alumoclad", "Precios en pesos mexicanos (MXN), no incluyen IVA")
	add := func(sku string, cost money.Micros) string {
		kg := money.Micros(389_600)
		id, err := a.store.CreateProduct(ctx, store.Product{FamilyID: familyID, SKU: sku, Description: sku, CostMicros: &cost, KgPerMMicros: &kg})
		if err != nil {
			t.Fatal(err)
		}
		return "qty_" + strconv.FormatInt(id, 10)
	}
	qgID, _ := a.store.QuoteTypeIDByPrefix(ctx, "QG")
	// $110/kg × 0.3896 kg = $42.86 a metre.
	f := url.Values{"tipo": {strconv.FormatInt(qgID, 10)}, "margin_option_id": {"custom"}, "margin_edited": {"copper"},
		"copper_price": {"110"}, add("ALC-1", 95_000_000): {"1"}}
	body := doForm(t, a, userID, h.Build, "POST", "/listas-de-precios/nueva", nil, f, false).Body.String()
	for _, want := range []string{"Precio Alumoclad ($/kg)", `data-copper-cost="95"`, `id="copper-price" value="110"`, "42.86"} {
		if !strings.Contains(body, want) {
			t.Errorf("QG list missing %q:\n%s", want, body)
		}
	}

	f.Set(add("ALC-2", 99_000_000), "1")
	f.Set("margin_pct", "10")
	body = doForm(t, a, userID, h.Build, "POST", "/listas-de-precios/nueva", nil, f, false).Body.String()
	if !strings.Contains(body, mixedKgCostHint) || strings.Contains(body, `id="copper-price"`) {
		t.Errorf("a QG list of mixed costs per kg:\n%s", body)
	}
}

// A cotización informativa has only the products picked one by one, priced as a price
// list at the familia's margins, and is kept on the lead, apart from its price lists,
// without a quote or a proyecto (#82).
func TestInformativeQuote(t *testing.T) {
	a := newTestAuth(t)
	q := newTestQuotes(t, a)
	h := NewPriceLists(q)
	userID := createTestUser(t, a, "vendedor1", "vendedor", "hunter2")
	_, flatID, costID := seedQuoteBuilderFixtures(t, a)
	setDefaultMarginPercent(t, a, userID, "30") // $70 → $100.00, $45 → $64.29
	ctx := context.Background()
	qaID, _ := a.store.QuoteTypeIDByPrefix(ctx, "QA")
	qa, flat, cost := strconv.FormatInt(qaID, 10), strconv.FormatInt(flatID, 10), strconv.FormatInt(costID, 10)
	leadID, err := a.store.CreateLead(ctx, store.LeadInput{ContactName: "Juan Pérez", Phone: "55", UserID: userID}, "", userID)
	if err != nil {
		t.Fatal(err)
	}
	lead := strconv.FormatInt(leadID, 10)
	path := "/listas-de-precios/nueva?doc=informativa&tipo=" + qa

	if rec := doForm(t, a, userID, h.NewPage, "GET", path, nil, nil, false); rec.Code != http.StatusNotFound {
		t.Errorf("without a lead = %d, want 404", rec.Code)
	}
	picked := func(id string) string { return `name="producto" value="` + id + `"` }
	offered := func(id string) string { return `name="add_product_id" value="` + id + `"` }
	check := func(body string, in, out []string) {
		t.Helper()
		for _, want := range in {
			if !strings.Contains(body, want) {
				t.Errorf("missing %q", want)
			}
		}
		for _, no := range out {
			if strings.Contains(body, no) {
				t.Errorf("has %q", no)
			}
		}
	}
	rec := doForm(t, a, userID, h.NewPage, "GET", path+"&lead="+lead, nil, nil, false)
	check(rec.Body.String(), []string{"<h1>Cotización informativa QA", "Agrega abajo los productos que pidió.", offered(flat), offered(cost)},
		[]string{`name="producto"`, "Esta familia no tiene"})

	form := url.Values{"doc": {"informativa"}, "tipo": {qa}, "lead": {lead}, "para": {"Juan Pérez"}, "delivery_time": {"2 semanas"}}
	build := func(extra url.Values) (int, string, string) {
		t.Helper()
		f := url.Values{}
		for _, src := range []url.Values{form, extra} {
			for k, v := range src {
				f[k] = v
			}
		}
		rec := doForm(t, a, userID, h.Build, "POST", "/listas-de-precios/nueva", nil, f, false)
		return rec.Code, rec.Body.String(), rec.Header().Get("Location")
	}
	if code, body, _ := build(url.Values{"generar": {"1"}}); code != http.StatusUnprocessableEntity || !strings.Contains(body, "La cotización no tiene productos") {
		t.Errorf("Generar without products = %d", code)
	}

	// Added at quantity 1, it stops being offered.
	_, body, _ := build(url.Values{"add_product_id": {flat}})
	check(body, []string{picked(flat), `name="qty_` + flat + `" value="1"`, "$100.00", offered(cost)}, []string{offered(flat), picked(cost)})
	// The form's first submit button, the one Enter uses, is a plain Recalcular.
	formAt := strings.Index(body, `action="/listas-de-precios/nueva"`)
	first := body[formAt+strings.Index(body[formAt:], "<button"):]
	if first = first[:strings.Index(first, "</button>")]; !strings.HasSuffix(first, "Recalcular") || strings.Contains(first, "name=") {
		t.Errorf("first submit button = %s", first)
	}

	// Adding another keeps the quantity typed and the order; a product is there once.
	form["producto"] = []string{flat}
	form.Set("qty_"+flat, "1000")
	_, body, _ = build(url.Values{"add_product_id": {cost}})
	check(body, []string{`value="1000"`, "$100,000.00", "$64.29"}, nil)
	if strings.Index(body, picked(flat)) > strings.Index(body, picked(cost)) {
		t.Error("the products aren't in the order picked")
	}
	if _, body, _ = build(url.Values{"add_product_id": {flat}}); strings.Count(body, picked(flat)) != 1 || !strings.Contains(body, `value="1000"`) {
		t.Error("adding a product twice repeats it or loses its quantity")
	}
	// Quitar takes it off; the search finds only what it matches, and keeps the picks.
	_, body, _ = build(url.Values{"producto": {flat, cost}, "quitar": {flat}})
	check(body, []string{picked(cost), offered(flat)}, []string{picked(flat)})
	_, body, _ = build(url.Values{"q": {"nada así"}})
	check(body, []string{picked(flat), "Ningún producto por agregar coincide"}, []string{offered(cost)})
	// Products of other familias can't be added.
	ccsID, _ := seedCCSProduct(t, a)
	_, body, _ = build(url.Values{"add_product_id": {strconv.FormatInt(ccsID, 10)}})
	check(body, nil, []string{picked(strconv.FormatInt(ccsID, 10))})

	code, body, loc := build(url.Values{"generar": {"1"}})
	if code != http.StatusSeeOther || !strings.HasPrefix(loc, "/leads/"+lead+"?informativa=") {
		t.Fatalf("Generar = %d → %q:\n%s", code, loc, body)
	}
	kept, err := a.store.ListPriceLists(ctx, leadID)
	if err != nil || len(kept) != 1 || kept[0].Kind != store.PriceListInformative || kept[0].Lines != 1 || kept[0].MarginMicros != 300_000 || kept[0].ValidUntil == "" {
		t.Fatalf("kept = %+v, %v", kept, err)
	}
	if name := views.PriceListPDFName(kept[0]); !strings.HasPrefix(name, "Cotización informativa QA") {
		t.Errorf("PDF name = %q", name)
	}
	if data, _ := a.store.PriceListPDF(ctx, kept[0].ID); !strings.HasPrefix(string(data), "%PDF") {
		t.Error("no PDF kept")
	}
	if comments, _ := a.store.ListLeadComments(ctx, leadID); len(comments) != 1 || !strings.HasPrefix(comments[0].Body, "Cotización informativa ") {
		t.Errorf("lead history = %+v", comments)
	}
	body = doForm(t, a, userID, NewLeads(a.store).Page, "GET", "/leads/"+lead, map[string]string{"id": lead}, nil, false).Body.String()
	at, lists := strings.Index(body, `id="informativas"`), strings.Index(body, `id="listas"`)
	if at < 0 || lists < at || !strings.Contains(body[at:lists], views.PriceListPDFPath(kept[0])) || strings.Contains(body[lists:], views.PriceListPDFPath(kept[0])) ||
		!strings.Contains(body[at:lists], "Crear cotización informativa") {
		t.Error("the lead's page doesn't list it under Cotización informativa only")
	}
	if body := doForm(t, a, userID, h.List, "GET", "/listas-de-precios", nil, nil, false).Body.String(); strings.Contains(body, "Juan Pérez") {
		t.Error("Listas de precios lists a cotización informativa")
	}
}
