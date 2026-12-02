-- #94 (phase A): cuentas por pagar, what Cladex owes its suppliers.
--
-- supplier_payables: one per supplier O.C. confirmed from now on (store.ConfirmPurchaseOrder
--   creates it). purchase_order_id is the O.C. in force: when a revision is confirmed the
--   payable moves to it, so its factura and payments follow the O.C. Older O.C.s get none:
--   proyectos already bought and paid stay as they are.
--   credit_days: NULL for contado, else the días de crédito (from the O.C., editable).
--   due_on: a vencimiento typed by hand (YYYY-MM-DD); NULL means the factura's date plus
--   the días de crédito.
-- supplier_invoices: the supplier's factura, read from its XML. At most one in force per
--   payable; a wrong one is removed (removed_*) and another uploaded. A folio fiscal is
--   recorded once among those in force. difference_accepted_* is "Ignorar" on a total that
--   doesn't match the O.C.'s.
-- supplier_payments: what Cladex paid the supplier, with an optional comprobante. A payment
--   recorded by mistake is deleted (deleted_*), never removed.
--
-- Only new tables: not exclusive.
CREATE TABLE supplier_payables (
    id                INTEGER PRIMARY KEY,
    purchase_order_id INTEGER NOT NULL UNIQUE REFERENCES purchase_orders (id),
    credit_days       INTEGER CHECK (credit_days IS NULL OR credit_days > 0),
    due_on            TEXT CHECK (due_on IS NULL OR due_on GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]'),
    created_at        TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now'))
);

CREATE TABLE supplier_invoices (
    id                     INTEGER PRIMARY KEY,
    payable_id             INTEGER NOT NULL REFERENCES supplier_payables (id),
    uuid                   TEXT NOT NULL,
    folio                  TEXT,
    issued_on              TEXT NOT NULL,
    emisor_rfc             TEXT NOT NULL,
    emisor_nombre          TEXT NOT NULL,
    receptor_rfc           TEXT NOT NULL,
    metodo_pago            TEXT NOT NULL CHECK (metodo_pago IN ('PUE', 'PPD')),
    forma_pago             TEXT,
    moneda                 TEXT NOT NULL CHECK (moneda IN ('MXN', 'USD')),
    subtotal               INTEGER NOT NULL,
    iva                    INTEGER NOT NULL,
    retenciones            INTEGER NOT NULL,
    total                  INTEGER NOT NULL,
    xml                    TEXT NOT NULL,
    pdf_name               TEXT,
    pdf                    BLOB,
    difference_accepted_by INTEGER REFERENCES users (id),
    difference_accepted_at TEXT,
    created_by             INTEGER NOT NULL REFERENCES users (id),
    created_at             TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    removed_by             INTEGER REFERENCES users (id),
    removed_at             TEXT,
    remove_reason          TEXT,
    CHECK ((removed_at IS NULL) = (removed_by IS NULL) AND (removed_at IS NULL) = (remove_reason IS NULL)),
    CHECK ((pdf IS NULL) = (pdf_name IS NULL))
);
CREATE UNIQUE INDEX idx_supplier_invoices_uuid ON supplier_invoices (uuid) WHERE removed_at IS NULL;
CREATE UNIQUE INDEX idx_supplier_invoices_payable ON supplier_invoices (payable_id) WHERE removed_at IS NULL;

CREATE TABLE supplier_payments (
    id            INTEGER PRIMARY KEY,
    payable_id    INTEGER NOT NULL REFERENCES supplier_payables (id),
    amount        INTEGER NOT NULL CHECK (amount > 0),
    paid_on       TEXT NOT NULL,
    forma_pago    TEXT NOT NULL,
    file_name     TEXT,
    file_type     TEXT,
    file          BLOB,
    created_by    INTEGER NOT NULL REFERENCES users (id),
    created_at    TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    deleted_by    INTEGER REFERENCES users (id),
    deleted_at    TEXT,
    delete_reason TEXT,
    CHECK ((deleted_at IS NULL) = (deleted_by IS NULL) AND (deleted_at IS NULL) = (delete_reason IS NULL)),
    CHECK ((file IS NULL) = (file_name IS NULL) AND (file IS NULL) = (file_type IS NULL))
);
CREATE INDEX idx_supplier_payments_payable ON supplier_payments (payable_id, paid_on);

CREATE TRIGGER audit_supplier_payables_ai AFTER INSERT ON supplier_payables BEGIN
    INSERT INTO audit_log (table_name, row_key, op, actor_id, source, new_values)
    VALUES ('supplier_payables', new.id, 'insert',
            (SELECT user_id FROM audit_actor WHERE id = 1),
            (SELECT source FROM audit_actor WHERE id = 1),
            json_object('purchase_order_id', new.purchase_order_id, 'credit_days', new.credit_days,
                        'due_on', new.due_on));
END;

CREATE TRIGGER audit_supplier_payables_au AFTER UPDATE ON supplier_payables BEGIN
    INSERT INTO audit_log (table_name, row_key, op, actor_id, source, old_values, new_values)
    VALUES ('supplier_payables', new.id, 'update',
            (SELECT user_id FROM audit_actor WHERE id = 1),
            (SELECT source FROM audit_actor WHERE id = 1),
            json_object('purchase_order_id', old.purchase_order_id, 'credit_days', old.credit_days,
                        'due_on', old.due_on),
            json_object('purchase_order_id', new.purchase_order_id, 'credit_days', new.credit_days,
                        'due_on', new.due_on));
END;

CREATE TRIGGER audit_supplier_invoices_ai AFTER INSERT ON supplier_invoices BEGIN
    INSERT INTO audit_log (table_name, row_key, op, actor_id, source, new_values)
    VALUES ('supplier_invoices', new.id, 'insert',
            (SELECT user_id FROM audit_actor WHERE id = 1),
            (SELECT source FROM audit_actor WHERE id = 1),
            json_object('payable_id', new.payable_id, 'uuid', new.uuid, 'issued_on', new.issued_on,
                        'emisor_rfc', new.emisor_rfc, 'moneda', new.moneda, 'total', new.total,
                        'created_by', new.created_by));
END;

CREATE TRIGGER audit_supplier_invoices_au AFTER UPDATE ON supplier_invoices BEGIN
    INSERT INTO audit_log (table_name, row_key, op, actor_id, source, old_values, new_values)
    VALUES ('supplier_invoices', new.id, 'update',
            (SELECT user_id FROM audit_actor WHERE id = 1),
            (SELECT source FROM audit_actor WHERE id = 1),
            json_object('difference_accepted_by', old.difference_accepted_by,
                        'removed_by', old.removed_by, 'remove_reason', old.remove_reason),
            json_object('difference_accepted_by', new.difference_accepted_by,
                        'removed_by', new.removed_by, 'remove_reason', new.remove_reason));
END;

CREATE TRIGGER audit_supplier_payments_ai AFTER INSERT ON supplier_payments BEGIN
    INSERT INTO audit_log (table_name, row_key, op, actor_id, source, new_values)
    VALUES ('supplier_payments', new.id, 'insert',
            (SELECT user_id FROM audit_actor WHERE id = 1),
            (SELECT source FROM audit_actor WHERE id = 1),
            json_object('payable_id', new.payable_id, 'amount', new.amount, 'paid_on', new.paid_on,
                        'forma_pago', new.forma_pago, 'file_name', new.file_name,
                        'created_by', new.created_by));
END;

CREATE TRIGGER audit_supplier_payments_au AFTER UPDATE ON supplier_payments BEGIN
    INSERT INTO audit_log (table_name, row_key, op, actor_id, source, old_values, new_values)
    VALUES ('supplier_payments', new.id, 'update',
            (SELECT user_id FROM audit_actor WHERE id = 1),
            (SELECT source FROM audit_actor WHERE id = 1),
            json_object('deleted_by', old.deleted_by, 'delete_reason', old.delete_reason),
            json_object('deleted_by', new.deleted_by, 'delete_reason', new.delete_reason));
END;
