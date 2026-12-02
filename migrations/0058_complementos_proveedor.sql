-- #94 (phase B): the supplier's complementos de pago, for its P.P.D. facturas.
--
-- supplier_complements: a complemento uploaded on a cuenta por pagar, read from its XML.
--   amount is what it pays on that cuenta's factura (the sum of its ImpPagado for the
--   factura's folio fiscal). One complemento may pay facturas of several cuentas: it is
--   recorded once per cuenta, so a folio fiscal is unique per cuenta among those in force.
--   A wrong one is removed (removed_*), never deleted.
-- supplier_payments.complement_id: the complemento that covers the payment. A payment of a
--   P.P.D. factura without one is "Falta complemento del proveedor".
--
-- Only a new table, a new nullable column and a recreated trigger: not exclusive.
CREATE TABLE supplier_complements (
    id            INTEGER PRIMARY KEY,
    payable_id    INTEGER NOT NULL REFERENCES supplier_payables (id),
    uuid          TEXT NOT NULL,
    issued_on     TEXT NOT NULL,
    amount        INTEGER NOT NULL CHECK (amount > 0),
    xml           TEXT NOT NULL,
    pdf_name      TEXT,
    pdf           BLOB,
    created_by    INTEGER NOT NULL REFERENCES users (id),
    created_at    TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    removed_by    INTEGER REFERENCES users (id),
    removed_at    TEXT,
    remove_reason TEXT,
    CHECK ((removed_at IS NULL) = (removed_by IS NULL) AND (removed_at IS NULL) = (remove_reason IS NULL)),
    CHECK ((pdf IS NULL) = (pdf_name IS NULL))
);
CREATE UNIQUE INDEX idx_supplier_complements_uuid ON supplier_complements (uuid, payable_id) WHERE removed_at IS NULL;
CREATE INDEX idx_supplier_complements_payable ON supplier_complements (payable_id);

ALTER TABLE supplier_payments ADD COLUMN complement_id INTEGER REFERENCES supplier_complements (id);

CREATE TRIGGER audit_supplier_complements_ai AFTER INSERT ON supplier_complements BEGIN
    INSERT INTO audit_log (table_name, row_key, op, actor_id, source, new_values)
    VALUES ('supplier_complements', new.id, 'insert',
            (SELECT user_id FROM audit_actor WHERE id = 1),
            (SELECT source FROM audit_actor WHERE id = 1),
            json_object('payable_id', new.payable_id, 'uuid', new.uuid, 'issued_on', new.issued_on,
                        'amount', new.amount, 'created_by', new.created_by));
END;

CREATE TRIGGER audit_supplier_complements_au AFTER UPDATE ON supplier_complements BEGIN
    INSERT INTO audit_log (table_name, row_key, op, actor_id, source, old_values, new_values)
    VALUES ('supplier_complements', new.id, 'update',
            (SELECT user_id FROM audit_actor WHERE id = 1),
            (SELECT source FROM audit_actor WHERE id = 1),
            json_object('removed_by', old.removed_by, 'remove_reason', old.remove_reason),
            json_object('removed_by', new.removed_by, 'remove_reason', new.remove_reason));
END;

DROP TRIGGER audit_supplier_payments_au;
CREATE TRIGGER audit_supplier_payments_au AFTER UPDATE ON supplier_payments BEGIN
    INSERT INTO audit_log (table_name, row_key, op, actor_id, source, old_values, new_values)
    VALUES ('supplier_payments', new.id, 'update',
            (SELECT user_id FROM audit_actor WHERE id = 1),
            (SELECT source FROM audit_actor WHERE id = 1),
            json_object('deleted_by', old.deleted_by, 'delete_reason', old.delete_reason,
                        'complement_id', old.complement_id),
            json_object('deleted_by', new.deleted_by, 'delete_reason', new.delete_reason,
                        'complement_id', new.complement_id));
END;
