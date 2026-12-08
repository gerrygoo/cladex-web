-- #92: a factura's condiciones comerciales, a note an admin writes on the draft (e.g. a
-- discount for paying early). It goes in the CFDI's CondicionesDePago, after the credit
-- terms when the factura is P.P.D. with credit, and so on its PDF.
--
-- Only a nullable column: not exclusive.
ALTER TABLE comprobantes ADD COLUMN condiciones_comerciales TEXT;
