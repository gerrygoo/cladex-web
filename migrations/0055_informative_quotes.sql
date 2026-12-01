-- #82: a cotización informativa is a price list of only the products picked for a lead.
-- It is priced, numbered (not at all) and kept like one, so it shares the table; kind
-- says which of the two a row is. Only adds a defaulted column: not exclusive.
ALTER TABLE price_lists ADD COLUMN kind TEXT NOT NULL DEFAULT 'lista'
    CHECK (kind IN ('lista', 'informativa'));
