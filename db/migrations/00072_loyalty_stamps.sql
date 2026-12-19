-- Customer loyalty, stamps and rewards (FID-2, ADR-0043). loyalty_cards keeps the stamps of the
-- card in progress of each customer of a business; every time they reach the program's
-- stamps_required a reward is created and the card starts again. loyalty_stamps is the ledger:
-- one row per completed appointment (unique, so an appointment never stamps twice) and, later,
-- the manual corrections of the business (FID-4, delta -1/+1 with a reason). Neither expires.
-- loyalty_rewards: AVAILABLE, RESERVED for one appointment (FID-3) or REDEEMED when it completes.

-- +goose Up
CREATE TABLE loyalty_cards (
    business_id  uuid        NOT NULL,
    customer_id  uuid        NOT NULL,
    stamps       integer     NOT NULL DEFAULT 0,
    total_stamps integer     NOT NULL DEFAULT 0,
    created_at   timestamptz NOT NULL,
    updated_at   timestamptz NOT NULL,
    PRIMARY KEY (business_id, customer_id),
    CONSTRAINT loyalty_cards_customer_fk FOREIGN KEY (business_id, customer_id)
        REFERENCES customers (business_id, id) ON DELETE CASCADE,
    CONSTRAINT loyalty_cards_stamps_valid CHECK (stamps >= 0 AND total_stamps >= 0)
);

CREATE TABLE loyalty_stamps (
    id             uuid        PRIMARY KEY,
    business_id    uuid        NOT NULL,
    customer_id    uuid        NOT NULL,
    appointment_id uuid,
    delta          smallint    NOT NULL,
    reason         text,
    created_by     uuid        REFERENCES users (id),
    created_at     timestamptz NOT NULL,
    CONSTRAINT loyalty_stamps_card_fk FOREIGN KEY (business_id, customer_id)
        REFERENCES loyalty_cards (business_id, customer_id) ON DELETE CASCADE,
    CONSTRAINT loyalty_stamps_appointment_fk FOREIGN KEY (business_id, appointment_id)
        REFERENCES appointments (business_id, id) ON DELETE CASCADE,
    CONSTRAINT loyalty_stamps_delta_valid CHECK (delta IN (-1, 1)),
    -- An appointment adds one stamp; a manual correction has a reason and an author.
    CONSTRAINT loyalty_stamps_source_valid CHECK (
        (appointment_id IS NOT NULL AND delta = 1 AND reason IS NULL)
        OR (appointment_id IS NULL AND char_length(reason) BETWEEN 3 AND 200 AND created_by IS NOT NULL))
);
CREATE UNIQUE INDEX loyalty_stamps_appointment_unique ON loyalty_stamps (appointment_id) WHERE appointment_id IS NOT NULL;
CREATE INDEX loyalty_stamps_card_idx ON loyalty_stamps (business_id, customer_id, created_at DESC);

CREATE TABLE loyalty_rewards (
    id             uuid        PRIMARY KEY,
    business_id    uuid        NOT NULL,
    customer_id    uuid        NOT NULL,
    status         text        NOT NULL,
    appointment_id uuid,
    earned_at      timestamptz NOT NULL,
    redeemed_at    timestamptz,
    updated_at     timestamptz NOT NULL,
    CONSTRAINT loyalty_rewards_card_fk FOREIGN KEY (business_id, customer_id)
        REFERENCES loyalty_cards (business_id, customer_id) ON DELETE CASCADE,
    -- Appointments are deleted only with their business (purge, ADR-0025): the rewards go too.
    CONSTRAINT loyalty_rewards_appointment_fk FOREIGN KEY (business_id, appointment_id)
        REFERENCES appointments (business_id, id) ON DELETE CASCADE,
    CONSTRAINT loyalty_rewards_status_valid CHECK (
        (status = 'AVAILABLE' AND appointment_id IS NULL AND redeemed_at IS NULL)
        OR (status = 'RESERVED' AND appointment_id IS NOT NULL AND redeemed_at IS NULL)
        OR (status = 'REDEEMED' AND appointment_id IS NOT NULL AND redeemed_at IS NOT NULL))
);
-- One reward per appointment (FID-3).
CREATE UNIQUE INDEX loyalty_rewards_appointment_unique ON loyalty_rewards (appointment_id) WHERE appointment_id IS NOT NULL;
CREATE INDEX loyalty_rewards_card_idx ON loyalty_rewards (business_id, customer_id, status);

-- +goose Down
DROP TABLE loyalty_rewards;
DROP TABLE loyalty_stamps;
DROP TABLE loyalty_cards;
