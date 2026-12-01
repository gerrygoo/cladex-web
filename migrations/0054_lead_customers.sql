-- #82: a lead is added as a customer ("Agregar como cliente") instead of being converted
-- into a proyecto, and stays open, with its seguimiento, until someone closes it.
--
-- customer_contacts: a customer's contacts besides its main one, which stays on the
-- customers row. A lead of an existing customer adds its person here, so the main
-- contact is never overwritten. lead_id is the lead it came from.
--
-- leads.customer_added_at: when the lead's person was added to its customer, NULL until
-- then. Cleared if the lead is moved to another customer.
--
-- Closing such a lead ("Cerrado" in the app) stores status 'convertido' with no
-- quote_id. Leads converted into a proyecto before this always have their quote_id, so
-- the two can't be confused; store.leadStatus tells them apart. A fourth value in the
-- status CHECK would need a rebuild of leads, which three tables reference, and so a
-- pause of production.
--
-- Only adds a table, a nullable column and triggers: not exclusive.
CREATE TABLE customer_contacts (
    id          INTEGER PRIMARY KEY,
    customer_id INTEGER NOT NULL REFERENCES customers (id),
    name        TEXT NOT NULL CHECK (length(trim(name)) > 0),
    phone       TEXT NOT NULL DEFAULT '',
    email       TEXT NOT NULL DEFAULT '',
    lead_id     INTEGER REFERENCES leads (id),
    created_by  INTEGER REFERENCES users (id),
    created_at  TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now'))
);
CREATE INDEX idx_customer_contacts_customer ON customer_contacts (customer_id, id);

CREATE TRIGGER audit_customer_contacts_ai AFTER INSERT ON customer_contacts BEGIN
    INSERT INTO audit_log (table_name, row_key, op, actor_id, source, new_values)
    VALUES ('customer_contacts', new.id, 'insert',
            (SELECT user_id FROM audit_actor WHERE id = 1),
            (SELECT source FROM audit_actor WHERE id = 1),
            json_object('customer_id', new.customer_id, 'name', new.name, 'phone', new.phone,
                        'email', new.email, 'lead_id', new.lead_id));
END;

ALTER TABLE leads ADD COLUMN customer_added_at TEXT;

DROP TRIGGER audit_leads_au;
CREATE TRIGGER audit_leads_au AFTER UPDATE ON leads BEGIN
    INSERT INTO audit_log (table_name, row_key, op, actor_id, source, old_values, new_values)
    VALUES ('leads', new.id, 'update',
            (SELECT user_id FROM audit_actor WHERE id = 1),
            (SELECT source FROM audit_actor WHERE id = 1),
            json_object('contact_name', old.contact_name, 'customer_id', old.customer_id,
                        'company', old.company, 'phone', old.phone, 'email', old.email,
                        'user_id', old.user_id, 'next_followup_date', old.next_followup_date,
                        'status', old.status, 'lost_reason', old.lost_reason,
                        'quote_id', old.quote_id, 'customer_added_at', old.customer_added_at),
            json_object('contact_name', new.contact_name, 'customer_id', new.customer_id,
                        'company', new.company, 'phone', new.phone, 'email', new.email,
                        'user_id', new.user_id, 'next_followup_date', new.next_followup_date,
                        'status', new.status, 'lost_reason', new.lost_reason,
                        'quote_id', new.quote_id, 'customer_added_at', new.customer_added_at));
END;
