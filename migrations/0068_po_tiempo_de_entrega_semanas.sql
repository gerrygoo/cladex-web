-- Tiempo de entrega of a supplier O.C. in días or semanas (#100, Emilio's follow-up):
-- lead_min_days and lead_max_days hold the numbers as the supplier gave them, and
-- lead_unit says what they count. A semana is 5 días hábiles; días are días hábiles
-- too (lunes a viernes, sin días inhábiles). Existing ones were captured in días.
ALTER TABLE purchase_orders ADD COLUMN lead_unit TEXT NOT NULL DEFAULT 'dias'
    CHECK (lead_unit IN ('dias', 'semanas'));
