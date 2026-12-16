package store

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/gerrygoo/cladex-web/internal/cfdi"
	"github.com/gerrygoo/cladex-web/internal/money"
)

// xmlRetenciones is what a CFDI withholds of ISR and of IVA, summed from its
// Impuestos/Retenciones/Retencion lines; 0 and 0 without them.
func xmlRetenciones(x *cfdi.Comprobante) (isr, iva money.Centavos, err error) {
	for _, r := range x.Impuestos.Retenciones {
		c, err := xmlCentavos(r.Importe)
		if err != nil {
			return 0, 0, fmt.Errorf("retención %s: %w", r.Impuesto, err)
		}
		switch r.Impuesto {
		case cfdi.ImpuestoISR:
			isr += c
		case cfdi.ImpuestoIVA:
			iva += c
		}
	}
	return isr, iva, nil
}

// backfillRetenciones fills retencion_isr and retencion_iva (migration 0065) of the
// facturas recorded before them, from their stored XML. It only reads rows whose XML has
// retenciones and whose columns are still 0 and 0, so it does nothing once they are
// filled; an XML it can't read is left as is. Before migration 0065 (tests open older
// schemas) there is nothing to fill.
func backfillRetenciones(ctx context.Context, db *sql.DB) error {
	for _, table := range []string{"supplier_invoices", "comprobantes"} {
		var has int
		if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM pragma_table_info(?) WHERE name = 'retencion_isr'`, table).Scan(&has); err != nil {
			return fmt.Errorf("backfill retenciones: %w", err)
		}
		if has == 0 {
			continue
		}
		where := `retencion_isr = 0 AND retencion_iva = 0 AND instr(xml, 'TotalImpuestosRetenidos') > 0`
		if table == "comprobantes" {
			where += ` AND tipo = 'factura'`
		}
		rows, err := db.QueryContext(ctx, `SELECT id, xml FROM `+table+` WHERE `+where)
		if err != nil {
			return fmt.Errorf("backfill retenciones: %w", err)
		}
		type split struct {
			id       int64
			isr, iva money.Centavos
		}
		var todo []split
		for rows.Next() {
			var id int64
			var doc string
			if err := rows.Scan(&id, &doc); err != nil {
				rows.Close()
				return fmt.Errorf("backfill retenciones: %w", err)
			}
			x, err := cfdi.Parse(doc)
			if err != nil {
				continue
			}
			isr, iva, err := xmlRetenciones(x)
			if err != nil || isr == 0 && iva == 0 {
				continue
			}
			todo = append(todo, split{id, isr, iva})
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return fmt.Errorf("backfill retenciones: %w", err)
		}
		for _, s := range todo {
			if _, err := db.ExecContext(ctx, `UPDATE `+table+` SET retencion_isr = ?, retencion_iva = ? WHERE id = ?`,
				s.isr, s.iva, s.id); err != nil {
				return fmt.Errorf("backfill retenciones: %w", err)
			}
		}
	}
	return nil
}
