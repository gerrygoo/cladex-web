-- Saldo en bancos (#95, docs/planning/flujo-de-efectivo.md, decision 8): the total in
-- the bank accounts of each moneda, as an admin types it, kept as a history. The current
-- one of a moneda is its latest row (by as_of, then id); the flujo de efectivo projects
-- each week's closing balance from it and marks it desactualizado after 7 days.
CREATE TABLE bank_balances (
    id         INTEGER PRIMARY KEY,
    moneda     TEXT NOT NULL CHECK (moneda IN ('MXN', 'USD')),
    amount     INTEGER NOT NULL, -- centavos; may be negative (an overdraft)
    as_of      TEXT NOT NULL,    -- YYYY-MM-DD, the day the balance is from
    created_by INTEGER NOT NULL REFERENCES users (id),
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now'))
);
CREATE INDEX idx_bank_balances_moneda ON bank_balances (moneda, as_of, id);
