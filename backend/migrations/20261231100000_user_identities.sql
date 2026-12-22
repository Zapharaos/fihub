-- +goose Up
-- +goose StatementBegin

-- Single sign-on identities linked to an account. The first link of an existing account is a sensitive step
-- (see GenerateExternalToken), so it must be told apart from the next logins.
CREATE TABLE IF NOT EXISTS "user_identities"
(
    "issuer"     text        NOT NULL,
    "subject"    text        NOT NULL,
    "user_id"    uuid        NOT NULL,
    "created_at" timestamptz NOT NULL DEFAULT (NOW()),
    PRIMARY KEY ("issuer", "subject"),
    FOREIGN KEY ("user_id") REFERENCES "users" ("id") ON DELETE CASCADE
);
CREATE INDEX IF NOT EXISTS "user_identities_user_id_idx" ON "user_identities" ("user_id");

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS "user_identities";
-- +goose StatementEnd
