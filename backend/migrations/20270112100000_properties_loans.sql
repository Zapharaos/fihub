-- +goose Up
-- +goose StatementBegin

-- Property and loans of a user. The net worth is computed when read from these tables and the account snapshots:
-- they are neither accounts nor assets, so that the performance only covers the financial investments.
-- "share" is the part owned (or owed) by the user, in %; the amounts are the ones of the whole property or loan.
CREATE TABLE "properties"
(
    "id"             uuid PRIMARY KEY NOT NULL DEFAULT (gen_random_uuid()),
    "user_id"        uuid             NOT NULL REFERENCES "users" ("id") ON DELETE CASCADE,
    "name"           varchar(100)     NOT NULL,
    "currency"       varchar(10)      NOT NULL,
    "purchased_on"   date             NOT NULL,
    "purchase_price" numeric(18, 2)   NOT NULL,
    "fees"           numeric(18, 2)   NOT NULL DEFAULT 0,
    "share"          numeric(5, 2)    NOT NULL DEFAULT 100,
    "sold_on"        date             NULL,
    "created_at"     timestamptz      NOT NULL DEFAULT (NOW()),
    CONSTRAINT "properties_share_check" CHECK ("share" > 0 AND "share" <= 100)
);
CREATE INDEX "properties_user_id_idx" ON "properties" ("user_id");

-- Values estimated by the user: each one holds until the next
CREATE TABLE "property_valuations"
(
    "property_id" uuid           NOT NULL REFERENCES "properties" ("id") ON DELETE CASCADE,
    "valued_on"   date           NOT NULL,
    "value"       numeric(18, 2) NOT NULL,
    PRIMARY KEY ("property_id", "valued_on")
);

-- "payment" is the monthly payment without the insurance (NULL: computed from the rate and the duration)
CREATE TABLE "loans"
(
    "id"          uuid PRIMARY KEY NOT NULL DEFAULT (gen_random_uuid()),
    "user_id"     uuid             NOT NULL REFERENCES "users" ("id") ON DELETE CASCADE,
    "property_id" uuid             NULL REFERENCES "properties" ("id") ON DELETE SET NULL,
    "name"        varchar(100)     NOT NULL,
    "currency"    varchar(10)      NOT NULL,
    "amount"      numeric(18, 2)   NOT NULL,
    "rate"        numeric(7, 4)    NOT NULL,
    "started_on"  date             NOT NULL,
    "months"      integer          NOT NULL,
    "payment"     numeric(18, 2)   NULL,
    "insurance"   numeric(18, 2)   NOT NULL DEFAULT 0,
    "share"       numeric(5, 2)    NOT NULL DEFAULT 100,
    "closed_on"   date             NULL,
    "created_at"  timestamptz      NOT NULL DEFAULT (NOW()),
    CONSTRAINT "loans_share_check" CHECK ("share" > 0 AND "share" <= 100),
    CONSTRAINT "loans_months_check" CHECK ("months" BETWEEN 1 AND 600)
);
CREATE INDEX "loans_user_id_idx" ON "loans" ("user_id");
CREATE INDEX "loans_property_id_idx" ON "loans" ("property_id");

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin

DROP TABLE IF EXISTS "loans";
DROP TABLE IF EXISTS "property_valuations";
DROP TABLE IF EXISTS "properties";

-- +goose StatementEnd
