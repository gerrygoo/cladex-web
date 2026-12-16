package views

import (
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/xuri/excelize/v2"

	"github.com/gerrygoo/cladex-web/internal/money"
	"github.com/gerrygoo/cladex-web/internal/store"
)

// CashFlowExcelName is the downloaded file's name on day today.
func CashFlowExcelName(today string) string { return "flujo-de-efectivo-" + today + ".xlsx" }

// FilterText says which filters the page has on, for the export's heading: "Sin filtros"
// or "Tipo: Por cobrar · Moneda: MXN".
func (p CashFlowPage) FilterText() string {
	var parts []string
	for _, c := range CashFlowPeriods {
		if c.Value == p.Periodo && p.Periodo != "" {
			parts = append(parts, "Periodo: "+c.Label)
		}
	}
	if p.Tipo != "" {
		parts = append(parts, "Tipo: "+store.CashFlowKinds[p.Tipo])
	}
	if p.Estado != "" {
		parts = append(parts, "Estado: "+store.ReceivableLabels[p.Estado])
	}
	if p.Moneda != "" {
		parts = append(parts, "Moneda: "+p.Moneda)
	}
	if len(parts) == 0 {
		return "Sin filtros"
	}
	return strings.Join(parts, " · ")
}

// WriteCashFlowExcel writes the page as an Excel workbook: Detalle, the lines with the
// filters applied (Vencido first) and their totals; Por semana and Por mes, the summary
// of each moneda apart. Amounts are numbers and dates are dates, so they can be summed and
// sorted; nothing is converted between monedas.
func WriteCashFlowExcel(w io.Writer, p CashFlowPage) error {
	x := excelize.NewFile()
	defer x.Close()
	st, err := newCashFlowStyles(x)
	if err != nil {
		return err
	}
	if err := x.SetSheetName("Sheet1", "Detalle"); err != nil {
		return err
	}
	sh := sheetWriter{x: x, sheet: "Detalle"}
	sh.title("Flujo de efectivo", st)
	sh.next(cashFlowExcelSubtitle(p))
	sh.row++
	sh.header(st, "Grupo", "Tipo", "Cliente o proveedor", "Proyecto", "Factura", "Moneda", "Total", "Retención ISR",
		"Retención IVA", "Saldo", "Vencimiento", "Estado")
	for _, l := range p.Lines {
		group := "Por vencimiento"
		if l.Overdue() {
			group = "Vencido"
		}
		doc := l.Document
		if l.NoFactura {
			doc += " (sin factura en el sistema)"
		}
		var due any = "Contado"
		if d, err := time.Parse("2006-01-02", l.DueOn); err == nil {
			due = d
		}
		sh.values(st, group, store.CashFlowKinds[l.Kind], l.Party, l.ProjectLabel, doc, l.Currency,
			l.Total, l.RetencionISR, l.RetencionIVA, l.Balance, due, store.ReceivableLabels[l.State])
	}
	sh.row++
	for _, t := range p.Totals() {
		sh.values(st, "Por cobrar en "+t.Moneda, "", "", "", "", t.Moneda, "", "", "", t.Cobrar)
		sh.values(st, "Por pagar en "+t.Moneda, "", "", "", "", t.Moneda, "", "", "", t.Pagar)
		sh.values(st, "Neto en "+t.Moneda, "", "", "", "", t.Moneda, "", "", "", t.Neto())
	}
	if p.PendingInvoices > 0 {
		sh.row++
		sh.next(pendingInvoicesText(p.PendingInvoices))
	}
	sh.next("Montos de las facturas, con IVA y con las retenciones ya descontadas del total y del saldo. Los dólares no se convierten a pesos.")
	if err := sh.widths(14, 12, 30, 30, 16, 8, 14, 14, 14, 14, 13, 13); err != nil {
		return err
	}

	for _, s := range []struct {
		name  string
		weeks bool
	}{{"Por semana", true}, {"Por mes", false}} {
		if _, err := x.NewSheet(s.name); err != nil {
			return err
		}
		sh := sheetWriter{x: x, sheet: s.name}
		sh.title("Flujo de efectivo "+strings.ToLower(s.name), st)
		sh.next(cashFlowExcelSubtitle(p))
		if !p.Projects {
			sh.next("Con el filtro de tipo o de estado, el resumen suma solo lo que se ve y no proyecta el saldo en bancos.")
		}
		for _, sum := range p.Summaries {
			sh.row++
			sh.title(map[string]string{"MXN": "Pesos (MXN)", "USD": "Dólares (USD)"}[sum.Moneda], st)
			heads := []any{"Periodo", "Desde", "Hasta", "Por cobrar", "Por pagar", "Neto"}
			if sum.Balance != nil {
				sh.next("Saldo en bancos: " + bankBalanceText(*sum.Balance))
				heads = append(heads, "Saldo al cierre")
			}
			sh.header(st, heads...)
			rows := sum.Months
			if s.weeks {
				rows = sum.Weeks
			}
			for _, b := range rows {
				label := cashFlowMonthText(b)
				if s.weeks {
					label = cashFlowWeekText(b)
				}
				var from, to any = "", ""
				if !b.Vencido {
					from, to = dayValue(b.Start), dayValue(b.End)
				}
				vals := []any{label, from, to, b.Cobrar, b.Pagar, b.Neto()}
				if sum.Balance != nil {
					vals = append(vals, b.Closing)
				}
				sh.values(st, vals...)
			}
		}
		if err := sh.widths(26, 12, 12, 16, 16, 16, 16); err != nil {
			return err
		}
	}
	x.SetActiveSheet(0)
	return x.Write(w)
}

// cashFlowExcelSubtitle is each sheet's second line: when and with what filters.
func cashFlowExcelSubtitle(p CashFlowPage) string {
	return "Al " + dateText(p.Today) + " · " + p.FilterText()
}

func dayValue(iso string) any {
	if d, err := time.Parse("2006-01-02", iso); err == nil {
		return d
	}
	return iso
}

type cashFlowStyles struct{ title, header, money, date int }

func newCashFlowStyles(x *excelize.File) (cashFlowStyles, error) {
	var st cashFlowStyles
	var err error
	moneyFmt := `#,##0.00;-#,##0.00`
	dateFmt := `dd/mm/yyyy`
	for _, s := range []struct {
		dst   *int
		style excelize.Style
	}{
		{&st.title, excelize.Style{Font: &excelize.Font{Bold: true, Size: 13}}},
		{&st.header, excelize.Style{Font: &excelize.Font{Bold: true},
			Fill:   excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{"E8E8E8"}},
			Border: []excelize.Border{{Type: "bottom", Color: "999999", Style: 1}}}},
		{&st.money, excelize.Style{CustomNumFmt: &moneyFmt}},
		{&st.date, excelize.Style{CustomNumFmt: &dateFmt}},
	} {
		if *s.dst, err = x.NewStyle(&s.style); err != nil {
			return st, err
		}
	}
	return st, nil
}

// sheetWriter writes a sheet row by row; errors from excelize on valid cell names can't
// happen, so they are dropped.
type sheetWriter struct {
	x     *excelize.File
	sheet string
	row   int
}

func (s *sheetWriter) cell(col int) string {
	name, _ := excelize.CoordinatesToCellName(col, s.row)
	return name
}

func (s *sheetWriter) next(text string) {
	s.row++
	_ = s.x.SetCellValue(s.sheet, s.cell(1), text)
}

func (s *sheetWriter) title(text string, st cashFlowStyles) {
	s.next(text)
	_ = s.x.SetCellStyle(s.sheet, s.cell(1), s.cell(1), st.title)
}

func (s *sheetWriter) header(st cashFlowStyles, heads ...any) {
	s.values(st, heads...)
	_ = s.x.SetCellStyle(s.sheet, s.cell(1), s.cell(len(heads)), st.header)
}

// values writes one row: centavos as pesos with two decimals, times as dates.
func (s *sheetWriter) values(st cashFlowStyles, vals ...any) {
	s.row++
	for i, v := range vals {
		c := s.cell(i + 1)
		switch v := v.(type) {
		case money.Centavos:
			_ = s.x.SetCellFloat(s.sheet, c, float64(v)/100, 2, 64)
			_ = s.x.SetCellStyle(s.sheet, c, c, st.money)
		case time.Time:
			_ = s.x.SetCellValue(s.sheet, c, v)
			_ = s.x.SetCellStyle(s.sheet, c, c, st.date)
		default:
			_ = s.x.SetCellValue(s.sheet, c, fmt.Sprint(v))
		}
	}
}

func (s *sheetWriter) widths(w ...float64) error {
	for i, width := range w {
		col, _ := excelize.ColumnNumberToName(i + 1)
		if err := s.x.SetColWidth(s.sheet, col, col, width); err != nil {
			return err
		}
	}
	return nil
}
