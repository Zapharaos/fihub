-- +goose Up
-- +goose StatementBegin

-- 1. Spending categories of a user. "key" marks a default category: the merchant category codes are mapped to it and
-- its name is translated by the clients until the user renames it ("name"). "icon" is an emoji or a
-- small image (data URL); NULL: the default one.
CREATE TABLE "spending_categories"
(
    "id"         uuid PRIMARY KEY NOT NULL DEFAULT (gen_random_uuid()),
    "user_id"    uuid             NOT NULL REFERENCES "users" ("id") ON DELETE CASCADE,
    "key"        varchar(30)      NULL,
    "name"       varchar(60)      NULL,
    "icon"       text             NULL,
    "created_at" timestamptz      NOT NULL DEFAULT (NOW()),
    CONSTRAINT "spending_categories_label_check" CHECK ("key" IS NOT NULL OR "name" IS NOT NULL)
);
CREATE UNIQUE INDEX "spending_categories_user_id_key_key" ON "spending_categories" ("user_id", "key");
CREATE UNIQUE INDEX "spending_categories_user_id_name_key" ON "spending_categories" ("user_id", lower("name"));

-- 2. Rules of a user: "counterparty contains pattern -> category"
CREATE TABLE "spending_rules"
(
    "id"          uuid PRIMARY KEY NOT NULL DEFAULT (gen_random_uuid()),
    "user_id"     uuid             NOT NULL REFERENCES "users" ("id") ON DELETE CASCADE,
    "pattern"     varchar(100)     NOT NULL,
    "category_id" uuid             NOT NULL REFERENCES "spending_categories" ("id") ON DELETE CASCADE,
    "created_at"  timestamptz      NOT NULL DEFAULT (NOW())
);
CREATE UNIQUE INDEX "spending_rules_user_id_pattern_key" ON "spending_rules" ("user_id", lower("pattern"));
CREATE INDEX "spending_rules_category_id_idx" ON "spending_rules" ("category_id");

-- 3. Categories chosen by hand. The automatic ones are computed when read, never stored. Kept out of "transactions",
-- whose updates recompute the portfolio.
CREATE TABLE "transaction_categories"
(
    "transaction_id" uuid PRIMARY KEY NOT NULL REFERENCES "transactions" ("id") ON DELETE CASCADE,
    "category_id"    uuid             NOT NULL REFERENCES "spending_categories" ("id") ON DELETE CASCADE
);
CREATE INDEX "transaction_categories_category_id_idx" ON "transaction_categories" ("category_id");

-- 4. Every user, existing or new, starts with the default categories (keys: internal/bankclass)
CREATE FUNCTION "spending_default_categories"() RETURNS SETOF varchar AS
$$
SELECT unnest(ARRAY ['housing', 'utilities', 'groceries', 'dining', 'transport', 'travel', 'shopping', 'leisure',
    'health', 'education', 'insurance', 'taxes', 'cash', 'fees', 'investments']::varchar[]);
$$ LANGUAGE sql IMMUTABLE;

INSERT INTO "spending_categories" ("user_id", "key")
SELECT u."id", k FROM "users" u CROSS JOIN "spending_default_categories"() k;

CREATE FUNCTION "spending_seed_user"() RETURNS trigger AS
$$
BEGIN
    INSERT INTO "spending_categories" ("user_id", "key")
    SELECT NEW."id", k FROM "spending_default_categories"() k;
    RETURN NULL;
END;
$$ LANGUAGE plpgsql;
CREATE TRIGGER "users_spending_categories"
    AFTER INSERT ON "users"
    FOR EACH ROW EXECUTE FUNCTION "spending_seed_user"();

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin

DROP TRIGGER IF EXISTS "users_spending_categories" ON "users";
DROP FUNCTION IF EXISTS "spending_seed_user"();
DROP FUNCTION IF EXISTS "spending_default_categories"();
DROP TABLE IF EXISTS "transaction_categories";
DROP TABLE IF EXISTS "spending_rules";
DROP TABLE IF EXISTS "spending_categories";

-- +goose StatementEnd
