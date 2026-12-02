-- Center of each city (P-18, lot 4): the frontend centers its map and biases the address
-- suggestions to the city without asking Google Places. Null until loaded; both or neither.

-- +goose Up
ALTER TABLE cities
    ADD COLUMN center_latitude  double precision,
    ADD COLUMN center_longitude double precision,
    ADD CONSTRAINT cities_center_valid CHECK (
        (center_latitude IS NULL) = (center_longitude IS NULL)
        AND (center_latitude IS NULL
             OR (center_latitude BETWEEN -90 AND 90 AND center_longitude BETWEEN -180 AND 180)));

-- The seeded cities (00005): their urban centers.
UPDATE cities SET center_latitude = v.lat, center_longitude = v.lng
FROM (VALUES
    ('01a20aae-7e5d-73d7-b7d3-a11c5afb9655'::uuid, 3.4516, -76.5320),  -- Cali
    ('01a20aae-7e5f-7d08-843b-f2502126e8d7'::uuid, 3.5850, -76.4958),  -- Yumbo
    ('01a20aae-7e61-7c3f-898e-2a023921bf54'::uuid, 6.2442, -75.5812),  -- Medellín
    ('01a20aae-7e63-7700-a138-6ae738ef0f2f'::uuid, 6.1719, -75.6114)   -- Itagüí
) AS v (id, lat, lng)
WHERE cities.id = v.id;

-- +goose Down
ALTER TABLE cities
    DROP CONSTRAINT cities_center_valid,
    DROP COLUMN center_longitude,
    DROP COLUMN center_latitude;
