-- #94 (phase C): what the SAT says about the suppliers' CFDIs and RFCs.
--
-- sat_estado: the SAT's Estado for the CFDI when it was last checked through Facturoporti
--   (Vigente, Cancelado, No Encontrado); NULL when it couldn't be checked, and then
--   sat_nota says why. sat_revisado_at: when it was last checked.
-- efos: whether the RFC is on the SAT's lista de EFOS (artículo 69-B), as Facturoporti
--   answered when it was last checked: '' (not on it), presunto, definitivo,
--   desvirtuado or sentencia_favorable; NULL when it couldn't be checked (efos_nota says
--   why). On suppliers it is the supplier's RFC; on supplier_invoices, the emisor's.
--
-- Only nullable columns: not exclusive.
ALTER TABLE supplier_invoices ADD COLUMN sat_estado TEXT;
ALTER TABLE supplier_invoices ADD COLUMN sat_nota TEXT;
ALTER TABLE supplier_invoices ADD COLUMN sat_revisado_at TEXT;
ALTER TABLE supplier_invoices ADD COLUMN efos TEXT;
ALTER TABLE supplier_invoices ADD COLUMN efos_nota TEXT;

ALTER TABLE supplier_complements ADD COLUMN sat_estado TEXT;
ALTER TABLE supplier_complements ADD COLUMN sat_nota TEXT;
ALTER TABLE supplier_complements ADD COLUMN sat_revisado_at TEXT;

ALTER TABLE suppliers ADD COLUMN efos TEXT;
ALTER TABLE suppliers ADD COLUMN efos_nota TEXT;
ALTER TABLE suppliers ADD COLUMN efos_revisado_at TEXT;
