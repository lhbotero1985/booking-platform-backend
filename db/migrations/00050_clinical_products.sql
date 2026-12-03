-- +goose Up
-- C1.5 (ADR-0034): the Booka Clínica product of a business, separate from its plan. The platform
-- administrator turns it on until ends_at (no payment yet, P55); after ends_at the clinical
-- backend serves the business read-only. A row is never deleted: a business that ever had the
-- product keeps clinical records for 15 years (P54), so the retention of ADR-0025 and the deletion
-- of an owner's account skip it, and the foreign key refuses to delete the business.
CREATE TABLE clinical_products (
    business_id uuid        PRIMARY KEY REFERENCES businesses (id) ON DELETE RESTRICT,
    since       timestamptz NOT NULL,
    ends_at     timestamptz NOT NULL,
    created_at  timestamptz NOT NULL,
    updated_at  timestamptz NOT NULL,
    -- The administrator who made the last change (accounts are anonymized, never deleted).
    updated_by  uuid,
    CONSTRAINT clinical_products_ends_after_since CHECK (ends_at >= since)
);

-- +goose StatementBegin
CREATE FUNCTION clinical_products_guard() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    RAISE EXCEPTION 'clinical_products rows are never deleted (C1.5)';
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER clinical_products_no_delete BEFORE DELETE ON clinical_products
    FOR EACH ROW EXECUTE FUNCTION clinical_products_guard();
CREATE TRIGGER clinical_products_no_truncate BEFORE TRUNCATE ON clinical_products
    FOR EACH STATEMENT EXECUTE FUNCTION clinical_products_guard();

-- +goose Down
DROP TABLE clinical_products;
DROP FUNCTION clinical_products_guard();
