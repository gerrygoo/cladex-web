-- Gastos de operación: approval, reembolsos, corrections and the history (#96 §4, §5, §8;
-- docs/planning/gastos-de-operacion.md slice G4). Only someone with
-- users.approves_expenses approves, rejects, marks reembolsado, corrects or deletes.
--
--   reviewed_by/at, rechazo_motivo   who approved or rejected it last, and why rejected.
--   reembolsado_on                   the day the uploader's own money was paid back
--                                    (efectivo, débito or crédito personal); with who
--                                    marked it and its comprobante, optional.
--   deleted_at/by, delete_motivo     a gasto deleted leaves every list and total; it is
--                                    kept, with its history.
ALTER TABLE gastos ADD COLUMN reviewed_by INTEGER REFERENCES users (id);
ALTER TABLE gastos ADD COLUMN reviewed_at TEXT;
ALTER TABLE gastos ADD COLUMN rechazo_motivo TEXT;
ALTER TABLE gastos ADD COLUMN reembolsado_on TEXT;
ALTER TABLE gastos ADD COLUMN reembolso_by INTEGER REFERENCES users (id);
ALTER TABLE gastos ADD COLUMN reembolso_file_name TEXT;
ALTER TABLE gastos ADD COLUMN reembolso_file BLOB;
ALTER TABLE gastos ADD COLUMN deleted_at TEXT;
ALTER TABLE gastos ADD COLUMN deleted_by INTEGER REFERENCES users (id);
ALTER TABLE gastos ADD COLUMN delete_motivo TEXT;

-- The gastos' history, one list in order (§8): every upload, approval, rejection,
-- correction, deletion and reembolso, and the attempts blocked, the formas de pago that
-- didn't match and the facturas uploaded with "No me permitieron refacturar". month is
-- the gasto's (its factura's) and after_close whether that month was already closed then,
-- so the list can say "después del cierre" on the line itself.
CREATE TABLE gasto_eventos (
    id          INTEGER PRIMARY KEY,
    gasto_id    INTEGER REFERENCES gastos (id),
    intento_id  INTEGER REFERENCES gasto_intentos (id),
    kind        TEXT NOT NULL,
    detail      TEXT NOT NULL,
    month       TEXT NOT NULL,
    after_close INTEGER NOT NULL DEFAULT 0 CHECK (after_close IN (0, 1)),
    user_id     INTEGER NOT NULL REFERENCES users (id),
    created_at  TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now'))
);
CREATE INDEX idx_gasto_eventos_gasto ON gasto_eventos (gasto_id, id);
CREATE INDEX idx_gasto_eventos_month ON gasto_eventos (month, id);
