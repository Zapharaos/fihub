-- +goose Up
-- +goose StatementBegin

-- French employee savings plan (PEE)
ALTER TABLE "accounts" DROP CONSTRAINT IF EXISTS "accounts_type_check";
ALTER TABLE "accounts"
    ADD CONSTRAINT "accounts_type_check" CHECK ("type" IN ('bank', 'brokerage', 'exchange', 'wallet', 'other',
                                                           'pea', 'pea_pme', 'cto', 'assurance_vie', 'per', 'pee', 'savings'));

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin

UPDATE "accounts" SET "type" = 'other' WHERE "type" = 'pee';
ALTER TABLE "accounts" DROP CONSTRAINT IF EXISTS "accounts_type_check";
ALTER TABLE "accounts"
    ADD CONSTRAINT "accounts_type_check" CHECK ("type" IN ('bank', 'brokerage', 'exchange', 'wallet', 'other',
                                                           'pea', 'pea_pme', 'cto', 'assurance_vie', 'per', 'savings'));

-- +goose StatementEnd
