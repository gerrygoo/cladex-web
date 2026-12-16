-- Gastos de operación (#96, docs/planning/gastos-de-operacion.md, slice G2): an operating
-- expense of Cladex (gasolina, alimentos, casetas, hospedaje, otros), recorded from its
-- CFDI XML (required) and PDF (optional). Every amount, the emisor, the concepto and the
-- forma, método and uso de CFDI are read from the XML; whoever uploads it only chooses
-- the categoría, says how they paid (pagado_con) and may comment. It belongs to no
-- proyecto or cliente.
--
--   status          pendiente until someone with users.approves_expenses approves or
--                   rejects it (G4); a gasto uploaded by one of them is aprobado at once.
--   pagado_con      the uploader's answer to "¿Cómo pagaste?". efectivo,
--                   debito_personal and credito_personal were their own money: a
--                   reembolso is owed to them (G4).
--   issued_on       the CFDI's day; its month is the gasto's month, closed once that
--                   month has passed in Mexico City (decision 2).
--
-- A folio fiscal is recorded once, among gastos and the rest of the app's CFDIs.
CREATE TABLE gastos (
    id             INTEGER PRIMARY KEY,
    uuid           TEXT NOT NULL UNIQUE,
    folio          TEXT,
    issued_on      TEXT NOT NULL,
    emisor_rfc     TEXT NOT NULL,
    emisor_nombre  TEXT NOT NULL,
    concepto       TEXT NOT NULL,
    moneda         TEXT NOT NULL CHECK (moneda IN ('MXN', 'USD')),
    subtotal       INTEGER NOT NULL,
    iva            INTEGER NOT NULL,
    total          INTEGER NOT NULL,
    forma_pago     TEXT,
    metodo_pago    TEXT NOT NULL,
    uso_cfdi       TEXT,
    categoria      TEXT NOT NULL CHECK (categoria IN ('gasolina', 'alimentos', 'casetas', 'hospedaje', 'otros')),
    pagado_con     TEXT NOT NULL CHECK (pagado_con IN
                       ('efectivo', 'transferencia', 'debito_cladex', 'debito_personal', 'credito_personal')),
    comentario     TEXT,
    status         TEXT NOT NULL CHECK (status IN ('pendiente', 'aprobado', 'rechazado')),
    xml            TEXT NOT NULL,
    pdf_name       TEXT,
    pdf            BLOB,
    created_by     INTEGER NOT NULL REFERENCES users (id),
    created_at     TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now'))
);
CREATE INDEX idx_gastos_issued ON gastos (issued_on);
