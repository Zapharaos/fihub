-- +goose Up
-- +goose StatementBegin

-- Categories of the money in ("income"), next to the ones of the spending
ALTER TABLE "spending_categories" ADD COLUMN "income" boolean NOT NULL DEFAULT false;

CREATE FUNCTION "income_default_categories"() RETURNS SETOF varchar AS
$$
SELECT unnest(ARRAY ['salary', 'benefits', 'rental', 'interest', 'sales']::varchar[]);
$$ LANGUAGE sql IMMUTABLE;

INSERT INTO "spending_categories" ("user_id", "key", "income")
SELECT u."id", k, true FROM "users" u CROSS JOIN "income_default_categories"() k;

CREATE OR REPLACE FUNCTION "spending_seed_user"() RETURNS trigger AS
$$
BEGIN
    INSERT INTO "spending_categories" ("user_id", "key", "income")
    SELECT NEW."id", k, false FROM "spending_default_categories"() k
    UNION ALL
    SELECT NEW."id", k, true FROM "income_default_categories"() k;
    RETURN NULL;
END;
$$ LANGUAGE plpgsql;

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin

CREATE OR REPLACE FUNCTION "spending_seed_user"() RETURNS trigger AS
$$
BEGIN
    INSERT INTO "spending_categories" ("user_id", "key")
    SELECT NEW."id", k FROM "spending_default_categories"() k;
    RETURN NULL;
END;
$$ LANGUAGE plpgsql;
DELETE FROM "spending_categories" WHERE "income";
DROP FUNCTION IF EXISTS "income_default_categories"();
ALTER TABLE "spending_categories" DROP COLUMN IF EXISTS "income";

-- +goose StatementEnd
