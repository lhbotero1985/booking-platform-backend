-- Anchors of Booka Clínica's access log (C3.0, CQ7 of the clinical repository). Every hour the
-- clinical backend sends, signed with its own Ed25519 key, the hash of the last entry of each
-- business's access log chain. They live here, in another system with another database and
-- other administrators: whoever controls the clinical database can no longer rewrite a chain
-- and recompute its hashes unnoticed, because its anchored hashes stop matching. Append-only:
-- a trigger refuses UPDATE, DELETE and TRUNCATE, even to the table's owner.

-- +goose Up
CREATE TABLE clinical_access_anchors (
    business_id uuid        NOT NULL,
    seq         bigint      NOT NULL,
    hash        bytea       NOT NULL,
    received_at timestamptz NOT NULL,
    PRIMARY KEY (business_id, seq),
    CONSTRAINT clinical_access_anchors_seq_positive CHECK (seq > 0),
    CONSTRAINT clinical_access_anchors_hash_length CHECK (octet_length(hash) = 32)
);

-- +goose StatementBegin
CREATE FUNCTION clinical_access_anchors_append_only() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    RAISE EXCEPTION 'clinical_access_anchors is append-only (% refused)', TG_OP;
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER clinical_access_anchors_no_change BEFORE UPDATE OR DELETE ON clinical_access_anchors
    FOR EACH ROW EXECUTE FUNCTION clinical_access_anchors_append_only();
CREATE TRIGGER clinical_access_anchors_no_truncate BEFORE TRUNCATE ON clinical_access_anchors
    FOR EACH STATEMENT EXECUTE FUNCTION clinical_access_anchors_append_only();

-- +goose Down
DROP TABLE clinical_access_anchors;
DROP FUNCTION clinical_access_anchors_append_only();
