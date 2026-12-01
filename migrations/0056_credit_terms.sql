-- #91: condiciones de pago. A proyecto is Contado, or the client was given credit.
--
-- projects.credit_days: the days of credit, NULL for Contado. When it is due and whether
-- it is overdue (Vencido) aren't stored: they follow from the factura's date and the
-- payments (store.dueOnSQL, store.overdueSQL).
--
-- comprobantes.issued_on: the day the CFDI was issued (YYYY-MM-DD), its XML's Fecha, which
-- is local time. stamped_at can't say it: it is UTC when the app stamped it (after 18:00
-- in Mexico City, the next day) and the XML's FechaTimbrado, maybe another day, when it
-- was recorded by hand. Filled here from the saved XML, whose first Fecha="..." is the
-- root's (FechaTimbrado="..." and FechaPago="..." don't match).
--
-- Only adds nullable columns, fills a new one and recreates a trigger: not exclusive. A
-- factura the old build stamps meanwhile has no issued_on; store.invoicedOnSQL covers it.
ALTER TABLE projects ADD COLUMN credit_days INTEGER CHECK (credit_days IS NULL OR credit_days > 0);
ALTER TABLE comprobantes ADD COLUMN issued_on TEXT;

UPDATE comprobantes SET issued_on = substr(xml, instr(xml, 'Fecha="') + 7, 10)
WHERE instr(COALESCE(xml, ''), 'Fecha="') > 0
    AND substr(xml, instr(xml, 'Fecha="') + 7, 10) GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]';

DROP TRIGGER audit_projects_au;
CREATE TRIGGER audit_projects_au AFTER UPDATE ON projects BEGIN
    INSERT INTO audit_log (table_name, row_key, op, actor_id, source, old_values, new_values)
    VALUES ('projects', new.id, 'update',
            (SELECT user_id FROM audit_actor WHERE id = 1),
            (SELECT source FROM audit_actor WHERE id = 1),
            json_object('folio', old.folio, 'customer_id', old.customer_id,
                        'user_id', old.user_id, 'status', old.status,
                        'probability', old.probability,
                        'lost_reason', old.lost_reason, 'lost_from', old.lost_from,
                        'expected_oc_date', old.expected_oc_date,
                        'next_followup_date', old.next_followup_date,
                        'oc_number', old.oc_number, 'oc_date', old.oc_date,
                        'payment_method', old.payment_method,
                        'invoice_ref', old.invoice_ref, 'invoice_date', old.invoice_date,
                        'payment_status', old.payment_status,
                        'payment_ref', old.payment_ref, 'paid_at', old.paid_at,
                        'cancel_reason', old.cancel_reason, 'cancelled_from', old.cancelled_from,
                        'name', old.name, 'credit_days', old.credit_days),
            json_object('folio', new.folio, 'customer_id', new.customer_id,
                        'user_id', new.user_id, 'status', new.status,
                        'probability', new.probability,
                        'lost_reason', new.lost_reason, 'lost_from', new.lost_from,
                        'expected_oc_date', new.expected_oc_date,
                        'next_followup_date', new.next_followup_date,
                        'oc_number', new.oc_number, 'oc_date', new.oc_date,
                        'payment_method', new.payment_method,
                        'invoice_ref', new.invoice_ref, 'invoice_date', new.invoice_date,
                        'payment_status', new.payment_status,
                        'payment_ref', new.payment_ref, 'paid_at', new.paid_at,
                        'cancel_reason', new.cancel_reason, 'cancelled_from', new.cancelled_from,
                        'name', new.name, 'credit_days', new.credit_days));
END;
