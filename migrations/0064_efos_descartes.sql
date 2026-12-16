-- Descartar the "proveedor en la lista negra del SAT" line of a proyecto's operations
-- pendiente (#100 A.8): an admin dismisses it with a motivo ("Revisado con el contador:
-- desvirtuado"), which also goes to the proyecto's history. It is kept per proyecto,
-- RFC and the EFOS status it was dismissed at, so the line comes back if the SAT later
-- moves that RFC to another status (presunto → definitivo).
CREATE TABLE efos_dismissals (
    id          INTEGER PRIMARY KEY,
    project_id  INTEGER NOT NULL REFERENCES projects (id),
    rfc         TEXT NOT NULL,
    efos_status TEXT NOT NULL CHECK (efos_status IN ('presunto', 'definitivo')),
    reason      TEXT NOT NULL CHECK (length(trim(reason)) BETWEEN 1 AND 500),
    created_by  INTEGER NOT NULL REFERENCES users (id),
    created_at  TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    UNIQUE (project_id, rfc, efos_status)
);
