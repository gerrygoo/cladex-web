-- Calendario de días inhábiles (#100 C). A día hábil is Monday to Friday unless it is
-- non-working: Mexico's días de descanso obligatorio (Ley Federal del Trabajo, art. 74),
-- which the app works out for any year (store.OfficialHolidays), plus what an admin
-- changes here, each with its motivo: a day added (a puente, vacaciones) or an official
-- one taken off (non_working = 0). One row per day at most; restoring a day to the rule
-- deletes its row. It counts the tiempo de entrega of supplier O.C.s, their atraso and
-- the end-of-month avisos.
CREATE TABLE non_working_days (
    id          INTEGER PRIMARY KEY,
    day         TEXT NOT NULL UNIQUE CHECK (day GLOB '[0-9][0-9][0-9][0-9]-[0-1][0-9]-[0-3][0-9]'),
    non_working INTEGER NOT NULL CHECK (non_working IN (0, 1)),
    reason      TEXT NOT NULL CHECK (length(trim(reason)) BETWEEN 1 AND 200),
    created_by  INTEGER NOT NULL REFERENCES users (id),
    created_at  TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now'))
);

CREATE TRIGGER audit_non_working_days_ai AFTER INSERT ON non_working_days BEGIN
    INSERT INTO audit_log (table_name, row_key, op, actor_id, source, new_values)
    VALUES ('non_working_days', new.id, 'insert',
            (SELECT user_id FROM audit_actor WHERE id = 1),
            (SELECT source FROM audit_actor WHERE id = 1),
            json_object('day', new.day, 'non_working', new.non_working, 'reason', new.reason));
END;

CREATE TRIGGER audit_non_working_days_ad AFTER DELETE ON non_working_days BEGIN
    INSERT INTO audit_log (table_name, row_key, op, actor_id, source, old_values)
    VALUES ('non_working_days', old.id, 'delete',
            (SELECT user_id FROM audit_actor WHERE id = 1),
            (SELECT source FROM audit_actor WHERE id = 1),
            json_object('day', old.day, 'non_working', old.non_working, 'reason', old.reason));
END;
