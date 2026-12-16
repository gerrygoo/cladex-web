-- Tiempo de entrega of a supplier O.C. (#100 A.7), in días hábiles from its first
-- confirmation: lead_min_days, and lead_max_days when the supplier gave a range ("de 5 a
-- 10 días hábiles"). Both NULL when nobody captured it: then there is no Entrega
-- atrasada aviso. An admin sets it on the borrador or afterwards; a revision copies it,
-- and every change goes to the proyecto's history. The store checks max >= min.
ALTER TABLE purchase_orders ADD COLUMN lead_min_days INTEGER
    CHECK (lead_min_days IS NULL OR lead_min_days BETWEEN 1 AND 365);
ALTER TABLE purchase_orders ADD COLUMN lead_max_days INTEGER
    CHECK (lead_max_days IS NULL OR lead_max_days BETWEEN 1 AND 365);
