-- Health business types (2026-12-04, decision of the user): consultorio médico, medicina
-- estética, odontología, fisioterapia, psicología and nutrición join the list, after the beauty ones. They prepare Booka
-- Clinical's automatic activation by type (still to be designed). An administrator may have
-- created one of them already from the portal: that row is kept.

-- +goose Up
INSERT INTO business_types (key, name, sort_order, created_at, updated_at) VALUES
    ('consultorio-medico', 'Consultorio médico', 110, now(), now()),
    ('medicina-estetica',  'Medicina estética',  115, now(), now()),
    ('odontologia',        'Odontología',        120, now(), now()),
    ('fisioterapia',       'Fisioterapia',       130, now(), now()),
    ('psicologia',         'Psicología',         140, now(), now()),
    ('nutricion',          'Nutrición',          150, now(), now())
ON CONFLICT DO NOTHING;

-- +goose Down
-- A type a business uses is kept (types are never deleted while in use).
DELETE FROM business_types t
WHERE t.key IN ('consultorio-medico', 'medicina-estetica', 'odontologia', 'fisioterapia', 'psicologia', 'nutricion')
  AND NOT EXISTS (SELECT 1 FROM businesses b WHERE t.key = ANY (b.type_keys));
