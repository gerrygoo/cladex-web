package facturacion

import (
	"context"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gerrygoo/cladex-web/internal/pdf"
	"github.com/gerrygoo/cladex-web/internal/store"
)

func TestEnLetra(t *testing.T) {
	for in, want := range map[string]string{
		"116.00":     "CIENTO DIECISÉIS PESOS 00/100 M.N.",
		"1.50":       "UN PESO 50/100 M.N.",
		"56738.33":   "CINCUENTA Y SEIS MIL SETECIENTOS TREINTA Y OCHO PESOS 33/100 M.N.",
		"1000000.00": "UN MILLÓN DE PESOS 00/100 M.N.",
		"2021100.1":  "DOS MILLONES VEINTIÚN MIL CIEN PESOS 10/100 M.N.",
		"100":        "CIEN PESOS 00/100 M.N.",
	} {
		if got := enLetra(in, "MXN"); got != want {
			t.Errorf("enLetra(%s) = %q, want %q", in, got, want)
		}
	}
	if got := enLetra("21.00", "USD"); got != "VEINTIÚN DÓLARES 00/100 USD" {
		t.Errorf("USD = %q", got)
	}
	if amount("48912.35") != "$48,912.35" || amount("116.00") != "$116.00" || amount("1250.000") != "$1,250.000" {
		t.Error("amount formatting")
	}
}

func TestPrintedSandboxFactura(t *testing.T) {
	b, err := os.ReadFile("../cfdi/testdata/sandbox-factura.xml")
	if err != nil {
		t.Fatal(err)
	}
	c := &store.Comprobante{XML: string(b), Sandbox: true, StampedAt: "2026-10-20T22:37:15.000Z"}
	doc, err := Printed(c)
	if err != nil {
		t.Fatalf("Printed: %v", err)
	}
	if doc.SerieFolio != "CLDX-1792535835" || doc.UUID != "679E4179-5AF4-4D67-994D-569A29497250" || len(doc.Conceptos) != 2 ||
		doc.Totals[2][1] != "$116.00" || !strings.Contains(doc.Details[0][1], "PUE") || doc.Details[1][1] != "01 - Efectivo" ||
		doc.TotalLetra != "CIENTO DIECISÉIS PESOS 00/100 M.N." || !doc.Sandbox {
		t.Errorf("Printed = %+v", doc)
	}
	a, err := pdf.RenderCFDI(context.Background(), doc)
	if err != nil {
		t.Fatalf("RenderCFDI: %v", err)
	}
	b2, _ := pdf.RenderCFDI(context.Background(), doc)
	if !strings.HasPrefix(string(a), "%PDF") || string(a) != string(b2) {
		t.Error("the printed PDF is not a deterministic PDF")
	}
	if os.Getenv("PREVIEW_OUT") != "" {
		os.WriteFile(os.Getenv("PREVIEW_OUT"), a, 0o644)
	}
}

// TestPreviewDocument lays out a factura that isn't stamped yet from its request (#63):
// the same partidas and totals the stamped one will have, marked as a preview.
func TestPreviewDocument(t *testing.T) {
	c := testFactura()
	c.CreditDays, c.CondicionesComerciales = 30, "2% de descuento pagando en 10 días."
	when := time.Date(2026, 11, 17, 18, 0, 0, 0, time.UTC)
	doc := previewDocument(BuildRequest(c, nil, testEmisor, "TF", 7, when))
	// #92: printed under the total, one bullet each.
	if want := []string{"Condiciones de crédito: 30 días naturales a partir de la fecha de emisión (Vencimiento: 17/12/2026).", "2% de descuento pagando en 10 días."}; !slices.Equal(doc.Condiciones, want) {
		t.Errorf("Condiciones = %q, want %q", doc.Condiciones, want)
	}
	if !doc.Draft || doc.SerieFolio != "TF-7" || doc.UUID != "se asigna al timbrar" || len(doc.Conceptos) != 3 ||
		doc.Conceptos[2].Cantidad != "607.800" || doc.Conceptos[2].Unidad != "KGM Kilogramo" || doc.Conceptos[2].Importe != "$123,811.11" ||
		doc.Totals[0][1] != "$176,427.16" || doc.Totals[1][1] != "$28,228.35" || doc.Totals[2][1] != "$204,655.51" ||
		!strings.Contains(doc.Details[0][1], "PPD") || doc.Details[1][1] != "99 - Por definir" ||
		doc.Receptor[0] != "INDISTRIA ILUMINADORA DE ALMACENES" || doc.Fecha != "2026-11-17 12:00:00" {
		t.Errorf("preview = %+v", doc)
	}
	if got := previewDocument(BuildRequest(c, nil, testEmisor, "", 0, when)).SerieFolio; got != "(sin folio)" {
		t.Errorf("a draft never validated = %q", got)
	}
	a, err := pdf.RenderCFDI(context.Background(), doc)
	if err != nil {
		t.Fatalf("RenderCFDI: %v", err)
	}
	if !strings.HasPrefix(string(a), "%PDF") {
		t.Error("not a PDF")
	}
	if os.Getenv("PREVIEW_OUT") != "" {
		os.WriteFile(os.Getenv("PREVIEW_OUT"), a, 0o644)
	}
}

// TestCondicionesItems lists a factura's Condiciones de pago one bullet each (#92): the
// credit terms, then the condiciones comerciales ending with a period, also on facturas
// stamped before the period was added, and only the note on a de contado one.
func TestCondicionesItems(t *testing.T) {
	credit := "Condiciones de crédito: 30 días naturales a partir de la fecha de emisión (Vencimiento: 13/01/2027)."
	for _, tc := range []struct {
		in   string
		want []string
	}{
		{"", nil},
		{credit, []string{credit}},
		{credit + " 2% de descuento si se paga dentro de 10 días", []string{credit, "2% de descuento si se paga dentro de 10 días."}},
		{credit + " Pago en dólares.", []string{credit, "Pago en dólares."}},
		{"2% de descuento si se paga dentro de 10 días", []string{"2% de descuento si se paga dentro de 10 días."}},
	} {
		if got := CondicionesItems(tc.in); !slices.Equal(got, tc.want) {
			t.Errorf("CondicionesItems(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
	c := testFactura()
	c.MetodoPago, c.CreditDays, c.CondicionesComerciales = "PUE", 0, "Entrega en planta"
	if got := CondicionesDePago(c, time.Now()); got != "Entrega en planta." {
		t.Errorf("de contado = %q", got)
	}
}
