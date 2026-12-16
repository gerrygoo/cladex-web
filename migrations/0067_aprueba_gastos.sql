-- Permisos de gastos (#96): who approves the gastos de operación, marks reembolsos paid,
-- corrects or deletes gastos and uploads to a closed month. It is a flag on the user, not
-- the admin role: the issue names three people, admins or not. An admin turns it on and
-- off on Usuarios; nobody has it until then.
-- The users audit triggers list their columns, so they're recreated with it.
ALTER TABLE users ADD COLUMN approves_expenses INTEGER NOT NULL DEFAULT 0 CHECK (approves_expenses IN (0, 1));

DROP TRIGGER audit_users_ai;
DROP TRIGGER audit_users_au;
DROP TRIGGER audit_users_ad;

CREATE TRIGGER audit_users_ai AFTER INSERT ON users BEGIN
    INSERT INTO audit_log (table_name, row_key, op, actor_id, source, new_values)
    VALUES ('users', new.id, 'insert',
            (SELECT user_id FROM audit_actor WHERE id = 1),
            (SELECT source FROM audit_actor WHERE id = 1),
            json_object('username', new.username, 'name', new.name, 'role', new.role,
                        'disabled_at', new.disabled_at, 'email', new.email,
                        'whatsapp', new.whatsapp, 'notify_email', new.notify_email,
                        'notify_whatsapp', new.notify_whatsapp,
                        'approves_expenses', new.approves_expenses));
END;

CREATE TRIGGER audit_users_au AFTER UPDATE ON users BEGIN
    INSERT INTO audit_log (table_name, row_key, op, actor_id, source, old_values, new_values)
    VALUES ('users', new.id, 'update',
            (SELECT user_id FROM audit_actor WHERE id = 1),
            (SELECT source FROM audit_actor WHERE id = 1),
            json_object('username', old.username, 'name', old.name, 'role', old.role,
                        'disabled_at', old.disabled_at, 'email', old.email,
                        'whatsapp', old.whatsapp, 'notify_email', old.notify_email,
                        'notify_whatsapp', old.notify_whatsapp,
                        'approves_expenses', old.approves_expenses),
            json_object('username', new.username, 'name', new.name, 'role', new.role,
                        'disabled_at', new.disabled_at, 'email', new.email,
                        'whatsapp', new.whatsapp, 'notify_email', new.notify_email,
                        'notify_whatsapp', new.notify_whatsapp,
                        'approves_expenses', new.approves_expenses,
                        'password_changed',
                        CASE WHEN old.password_hash <> new.password_hash THEN 1 ELSE 0 END));
END;

CREATE TRIGGER audit_users_ad AFTER DELETE ON users BEGIN
    INSERT INTO audit_log (table_name, row_key, op, actor_id, source, old_values)
    VALUES ('users', old.id, 'delete',
            (SELECT user_id FROM audit_actor WHERE id = 1),
            (SELECT source FROM audit_actor WHERE id = 1),
            json_object('username', old.username, 'name', old.name, 'role', old.role,
                        'disabled_at', old.disabled_at, 'email', old.email,
                        'whatsapp', old.whatsapp, 'notify_email', old.notify_email,
                        'notify_whatsapp', old.notify_whatsapp,
                        'approves_expenses', old.approves_expenses));
END;
