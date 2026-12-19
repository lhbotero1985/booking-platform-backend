-- Customer loyalty, stamp card (FID-1, ADR-0043): one program per business. Every completed
-- appointment of a service that earns adds a stamp (FID-2); stamps_required of them make one free
-- service, which the customer asks for when booking a service that can be rewarded (FID-3).
-- earn_all / reward_all = every service; otherwise the lists of loyalty_program_services.
-- activated_at is set while the program is active (the time it was last switched on); paused
-- programs keep their configuration and the rewards already earned.

-- +goose Up
CREATE TABLE loyalty_programs (
    business_id     uuid        PRIMARY KEY REFERENCES businesses (id) ON DELETE CASCADE,
    stamps_required smallint    NOT NULL,
    earn_all        boolean     NOT NULL,
    reward_all      boolean     NOT NULL,
    active          boolean     NOT NULL,
    activated_at    timestamptz,
    created_at      timestamptz NOT NULL,
    updated_at      timestamptz NOT NULL,
    CONSTRAINT loyalty_programs_stamps_range CHECK (stamps_required BETWEEN 2 AND 50),
    CONSTRAINT loyalty_programs_activated CHECK (active = (activated_at IS NOT NULL))
);

CREATE TABLE loyalty_program_services (
    business_id uuid NOT NULL REFERENCES loyalty_programs (business_id) ON DELETE CASCADE,
    kind        text NOT NULL,
    service_id  uuid NOT NULL,
    PRIMARY KEY (business_id, kind, service_id),
    CONSTRAINT loyalty_program_services_kind_valid CHECK (kind IN ('EARN', 'REWARD')),
    CONSTRAINT loyalty_program_services_service_fk FOREIGN KEY (business_id, service_id)
        REFERENCES services (business_id, id) ON DELETE CASCADE
);

-- +goose Down
DROP TABLE loyalty_program_services;
DROP TABLE loyalty_programs;
