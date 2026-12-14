-- Business types (2026-11-28, decisions of the user; frontend gaps G-07 and G-08): a global list
-- the platform administrator manages (barbershop, spa, nails…), and each business has 1 to 3 of
-- them, the first one its main type. Required for new businesses; the existing ones have none
-- until their owner picks them. The public search filters by type.

-- +goose Up
CREATE TABLE business_types (
    key        text        PRIMARY KEY,
    name       text        NOT NULL,
    sort_order integer     NOT NULL DEFAULT 0,
    active     boolean     NOT NULL DEFAULT true,
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL,
    CONSTRAINT business_types_key_valid CHECK (key ~ '^[a-z0-9]+(-[a-z0-9]+)*$' AND char_length(key) BETWEEN 2 AND 40),
    CONSTRAINT business_types_name_length CHECK (char_length(name) BETWEEN 2 AND 60),
    CONSTRAINT business_types_sort_order_range CHECK (sort_order BETWEEN 0 AND 1000)
);
CREATE UNIQUE INDEX business_types_name_unique ON business_types (lower(name));

INSERT INTO business_types (key, name, sort_order, created_at, updated_at) VALUES
    ('barberia',          'Barbería',                       10,  now(), now()),
    ('peluqueria',        'Peluquería y salón de belleza',  20,  now(), now()),
    ('unas',              'Uñas (manos y pies)',            30,  now(), now()),
    ('spa',               'Spa',                            40,  now(), now()),
    ('estetica',          'Estética facial y corporal',     50,  now(), now()),
    ('cejas-pestanas',    'Cejas y pestañas',               60,  now(), now()),
    ('maquillaje',        'Maquillaje',                     70,  now(), now()),
    ('masajes',           'Masajes',                        80,  now(), now()),
    ('depilacion',        'Depilación',                     90,  now(), now()),
    ('tatuajes-piercing', 'Tatuajes y piercing',            100, now(), now());

-- The keys of the types of each business, the main one first. A type is never deleted (it is
-- deactivated), so the keys always exist; the application checks them when they are written.
ALTER TABLE businesses
    ADD COLUMN type_keys text[] NOT NULL DEFAULT '{}',
    ADD CONSTRAINT businesses_type_keys_count CHECK (cardinality(type_keys) <= 3);
CREATE INDEX businesses_type_keys_idx ON businesses USING gin (type_keys);

-- +goose Down
ALTER TABLE businesses DROP COLUMN type_keys;
DROP TABLE business_types;
