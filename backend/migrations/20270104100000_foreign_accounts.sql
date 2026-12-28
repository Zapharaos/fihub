-- +goose Up
-- What the French form 3916 / 3916-bis asks for: the institution (filled in by an administrator) and the closing date.
-- The country of an account overrides the one of its broker ('': same as the broker).
ALTER TABLE "brokers"
    ADD COLUMN "country"    varchar(2)   NOT NULL DEFAULT '',
    ADD COLUMN "legal_name" varchar(200) NOT NULL DEFAULT '',
    ADD COLUMN "address"    varchar(300) NOT NULL DEFAULT '',
    ADD COLUMN "website"    varchar(200) NOT NULL DEFAULT '';
ALTER TABLE "accounts"
    ADD COLUMN "country"   varchar(2) NOT NULL DEFAULT '',
    ADD COLUMN "closed_at" date       NULL;

-- +goose Down
ALTER TABLE "accounts"
    DROP COLUMN IF EXISTS "closed_at",
    DROP COLUMN IF EXISTS "country";
ALTER TABLE "brokers"
    DROP COLUMN IF EXISTS "website",
    DROP COLUMN IF EXISTS "address",
    DROP COLUMN IF EXISTS "legal_name",
    DROP COLUMN IF EXISTS "country";
