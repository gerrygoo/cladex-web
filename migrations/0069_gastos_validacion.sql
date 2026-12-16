-- Gastos de operación, validation (#96 §3, docs/planning/gastos-de-operacion.md slice G3).
--
-- gasto_intentos is an upload that needs a refacturación, or a confirmation first:
--   por_confirmar        the uso de CFDI isn't G03 (case c): the upload waits here, files
--                        and answers included, until its uploader cancels it or uploads
--                        it anyway ("No me permitieron refacturar").
--   pedir_refacturacion  a refacturación is due: Cladex's data wrong or P.P.D. (a, b;
--                        nothing saved), c cancelled, or the forma de pago not matching
--                        the answer (d; the gasto was saved: gasto_id). Its pendiente
--                        (pendientes.gasto_intento_id, muy alta) is the uploader's.
--   subido               c uploaded anyway: gasto_id is the gasto.
--   resuelto             the right factura arrived (resolved_gasto_id): its pendiente is
--                        completed and, if gasto_id was saved, that gasto is replaced.
-- motivo is the exact reason shown, as the pendiente and the history say it.
CREATE TABLE gasto_intentos (
    id                INTEGER PRIMARY KEY,
    state             TEXT NOT NULL CHECK (state IN ('por_confirmar', 'pedir_refacturacion', 'subido', 'resuelto')),
    motivo            TEXT NOT NULL,
    uuid              TEXT NOT NULL,
    emisor_rfc        TEXT NOT NULL,
    emisor_nombre     TEXT NOT NULL,
    issued_on         TEXT NOT NULL,
    moneda            TEXT NOT NULL,
    total             INTEGER NOT NULL,
    categoria         TEXT NOT NULL,
    pagado_con        TEXT NOT NULL,
    comentario        TEXT,
    xml               TEXT NOT NULL,
    pdf_name          TEXT,
    pdf               BLOB,
    gasto_id          INTEGER REFERENCES gastos (id),
    resolved_gasto_id INTEGER REFERENCES gastos (id),
    resolved_at       TEXT,
    created_by        INTEGER NOT NULL REFERENCES users (id),
    created_at        TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now'))
);
CREATE INDEX idx_gasto_intentos_user ON gasto_intentos (created_by, state);

-- A gasto uploaded although its uso de CFDI isn't G03 (c), what the SAT said of it and of
-- its emisor (f, as #94's supplier facturas), and the gasto that replaced it when its
-- refacturación arrived (d): a replaced gasto leaves the month's list and totals.
ALTER TABLE gastos ADD COLUMN sin_refacturar INTEGER NOT NULL DEFAULT 0 CHECK (sin_refacturar IN (0, 1));
ALTER TABLE gastos ADD COLUMN sat_estado TEXT;
ALTER TABLE gastos ADD COLUMN sat_nota TEXT;
ALTER TABLE gastos ADD COLUMN sat_revisado_at TEXT;
ALTER TABLE gastos ADD COLUMN efos TEXT;
ALTER TABLE gastos ADD COLUMN efos_nota TEXT;
ALTER TABLE gastos ADD COLUMN replaced_by INTEGER REFERENCES gastos (id);
ALTER TABLE gastos ADD COLUMN replaced_at TEXT;

-- The "Pedir refacturación" pendiente of an intento, completed by itself when the
-- refacturación arrives.
ALTER TABLE pendientes ADD COLUMN gasto_intento_id INTEGER REFERENCES gasto_intentos (id);
