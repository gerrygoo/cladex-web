-- Retenciones de ISR y de IVA (#95, docs/planning/flujo-de-efectivo.md, decision 2): the
-- flujo de efectivo shows each factura's ISR and IVA withheld apart. Until now only the
-- combined TotalImpuestosRetenidos was kept (supplier_invoices.retenciones), and our own
-- facturas (comprobantes) kept none.
--
--   retencion_isr, retencion_iva   centavos withheld, read from the XML's
--                                  Impuestos/Retenciones/Retencion (Impuesto 001, 002).
--
-- A factura without retenciones has 0 in both, which is every one the app stamps (#101,
-- postponed) and most uploaded ones. The rest, whose XML has TotalImpuestosRetenidos,
-- are filled from the stored XML by store.backfillRetenciones on start, which only
-- touches rows still at 0 and 0; supplier_invoices.retenciones stays as their sum.
ALTER TABLE supplier_invoices ADD COLUMN retencion_isr INTEGER NOT NULL DEFAULT 0;
ALTER TABLE supplier_invoices ADD COLUMN retencion_iva INTEGER NOT NULL DEFAULT 0;
ALTER TABLE comprobantes ADD COLUMN retencion_isr INTEGER NOT NULL DEFAULT 0;
ALTER TABLE comprobantes ADD COLUMN retencion_iva INTEGER NOT NULL DEFAULT 0;
