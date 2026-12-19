-- FID-6 (ADR-0043): una propuesta de cita del asistente puede pedir el servicio gratis de un
-- premio de fidelización; al tocar Agendar, scheduling aparta el premio en la misma transacción.
-- +goose Up
ALTER TABLE assistant_proposals
    ADD COLUMN use_loyalty_reward boolean NOT NULL DEFAULT false,
    ADD CONSTRAINT assistant_proposals_reward_book CHECK (NOT use_loyalty_reward OR kind = 'BOOK');

-- +goose Down
ALTER TABLE assistant_proposals
    DROP CONSTRAINT assistant_proposals_reward_book,
    DROP COLUMN use_loyalty_reward;
