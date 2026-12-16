-- quote_types.default_delivery_time (#98): the delivery time a cotización informativa or a
-- lista de precios of the type starts with, for terms that hold {tiempo_de_entrega}.
-- Emilio: "que el tiempo de entrega en los leads lo tome del tiempo de entrega que viene
-- configurado en los T&C de cada familia". The terms only hold the token, so an admin
-- sets it per type; it starts empty everywhere (NULL), and then nothing is filled in.
ALTER TABLE quote_types ADD COLUMN default_delivery_time TEXT
    CHECK (default_delivery_time IS NULL OR length(default_delivery_time) BETWEEN 1 AND 120);
