-- +goose Up
-- The details of a broker filled in by a user: they win over the ones of the administrator ('': same as the broker).
ALTER TABLE "user_brokers"
    ADD COLUMN "country"    varchar(2)   NOT NULL DEFAULT '',
    ADD COLUMN "legal_name" varchar(200) NOT NULL DEFAULT '',
    ADD COLUMN "address"    varchar(300) NOT NULL DEFAULT '',
    ADD COLUMN "website"    varchar(200) NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE "user_brokers"
    DROP COLUMN IF EXISTS "website",
    DROP COLUMN IF EXISTS "address",
    DROP COLUMN IF EXISTS "legal_name",
    DROP COLUMN IF EXISTS "country";
