-- +goose Up
-- +goose StatementBegin

-- Months whose spending was checked by the user. "fingerprint" sums up the payments and categories of the month at that
-- time (empty: no payment): a different one later tells that the month changed since.
CREATE TABLE "spending_checks"
(
    "user_id"     uuid        NOT NULL REFERENCES "users" ("id") ON DELETE CASCADE,
    "month"       date        NOT NULL,
    "fingerprint" varchar(64) NOT NULL,
    "checked_at"  timestamptz NOT NULL DEFAULT (NOW()),
    PRIMARY KEY ("user_id", "month")
);

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin

DROP TABLE IF EXISTS "spending_checks";

-- +goose StatementEnd
