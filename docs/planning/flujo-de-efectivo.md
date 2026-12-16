# Flujo de efectivo

Designed 2026-12-15 for #95; F1–F4 built 2026-12-15 (branch
`worktree-flujo-efectivo`). One admin-only view that puts what the
clients owe Cladex (#93, Cuentas por cobrar) next to what Cladex owes its suppliers
(#94, Cuentas por pagar), with a weekly and monthly summary, an optional projection
from the bank balance, and an Excel export. #96 (Gastos de operación) later adds a
third kind of line; see "Room for #96".

## What exists today (shipped)

- **Cuentas por cobrar** (`store.ListReceivables`, SQL): every en curso proyecto that
  is invoiced and not pagado. Its total is the **quote's** (`q.total`), its paid amount
  the proyecto's payments, its vencimiento the factura's day plus `credit_days`;
  Contado has none and is never Vencido (#91).
- **Cuentas por pagar** (`store.ListPayables`, states in Go): one cuenta per confirmed
  O.C. Its amount is the supplier factura's `Total` once uploaded, **the O.C.'s total
  until then** (`Payable.Owed`).
- **CFDI parsing** (`internal/cfdi`): reads `TotalImpuestosRetenidos`, not the
  individual `Retencion` lines. `supplier_invoices.retenciones` stores that combined
  figure; `comprobantes` (our own facturas, stamped or uploaded by hand) has no
  retenciones at all. Both keep the full XML.
- A CFDI's `Total` is already net of retenciones (subtotal − descuentos + trasladados −
  retenidos), so every saldo computed from a factura's total is already what moves
  through the bank.

## Decisions

1. **Amounts come only from facturas and payments.** A receivable's total becomes its
   factura's `comprobantes.total` (the quote's only for a proyecto invoiced before
   facturación was in the app, which has no factura row; see 3). A payable with no
   supplier factura yet is **left out** of the flow, and the page says how many there
   are ("3 O.C. sin factura del proveedor") with a link to Cuentas por pagar.
2. **ISR and IVA retenciones are split.** The parser reads
   `Impuestos/Retenciones/Retencion` (`Impuesto` 001 = ISR, 002 = IVA). New nullable
   columns `retencion_isr` and `retencion_iva` on `supplier_invoices` and
   `comprobantes`, filled on upload from now on and backfilled once from the stored
   XML (a Go step after migrations, idempotent: rows whose columns are NULL and that
   have XML). Facturas the app stamps carry no retenciones and won't for the
   foreseeable future (#101, postponed); manual ones get whatever their XML has.
3. **Legacy receivables** (typed-in invoice ref, no factura row) keep the proyecto's
   total and show a "sin factura en el sistema" badge; they have no retenciones.
4. **Weeks start Monday, in Mexico City time**; months are calendar months.
5. **Vencido goes first, on both sides.** In the list, overdue lines from both sides
   sit in their own group at the top. In the summary, overdue lines are their own
   **Vencido** row before the first week, with its por cobrar, por pagar and neto.
   The projection runs through it: the first week starts from the bank balance plus
   the Vencido neto, so an overdue payment to a supplier lowers it right away instead
   of never showing.
6. **Contado receivables** (no vencimiento, never Vencido) count in the current week:
   they are due on delivery, and nothing says when that is.
7. **Pesos and dólares are never converted.** Every total, row and projection is per
   moneda, side by side.
8. **Bank balance keeps its history.** A new table `bank_balances` (moneda, amount,
   as_of date, created_by, created_at); the current balance per moneda is the latest
   row. It shows "Actualizado el 1/12/2026" and, from 8 days old, "saldo
   desactualizado". Without a balance the summary shows only each week's neto.
9. **Excel export through `github.com/xuri/excelize/v2`** (BSD-3, pure Go). Built as
   three sheets: Detalle (the list with the filters applied, its totals), Por semana and
   Por mes (the summary, pesos and dólares apart); amounts are numbers, dates are dates. Same rows as the screen, built from the same store call.

## The view

`GET /flujo-de-efectivo`, admin only, in the admin nav next to the two cuentas.

**List** (built as decided, plus a Periodo of todo / 4 / 8 weeks / 3 months, which never
hides Vencido), one line per cuenta: tipo (Por cobrar / Por pagar), cliente or proveedor,
proyecto, documento (our factura's folio, or the supplier's), moneda, total, retención
ISR, retención IVA, saldo, vencimiento, estado. Vencido group first, then by
vencimiento. Filters: periodo (vencimiento between two days), tipo, estado, moneda,
the same `Filters` the other lists use.

**Summary** (built: weekly table per moneda, monthly folded under it; with a Tipo or
Estado filter it sums what is shown but doesn't project, since the neto is no longer
everything), per moneda: Vencido, then one row per week (and a monthly table) with por
cobrar, por pagar, neto and, with a bank balance, saldo proyectado al cierre. A week
that closes below zero is marked.

Both read one store call, `ListCashFlow(ctx, filters, today)`, that builds lines from
`ListReceivables` and `ListPayables` (so the list always matches those two screens)
and groups them in Go. A payment recorded on either side changes the saldo or drops
the line, as it already does there.

## Slices

| Slice | What | Notes |
|---|---|---|
| F1 ✅ | Retenciones split and amounts from facturas | parser, migration + backfill, receivable total from its factura, tests on sample XMLs with ISR and IVA retenidos |
| F2 ✅ | The list | `ListCashFlow`, page, filters, Vencido group, O.C.-sin-factura notice |
| F3 ✅ | Summary and bank balance | weekly/monthly tables, `bank_balances` with history, projection, stale mark |
| F4 ✅ | Excel export | excelize, two sheets, same filters |

Each slice ships on its own; F1 also fixes Cuentas por cobrar, which today shows the
quote's total.

## Room for #96

Gastos de operación arrive as a third line kind (tipo Gasto, from closed months,
approved only). The summary's por pagar then splits into Costo de venta (payables) and
Gastos de operación, plus Total de salidas. `ListCashFlow` gets a third source; nothing
in F1–F4 should assume exactly two.
