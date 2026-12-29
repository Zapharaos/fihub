-- +goose Up
-- +goose StatementBegin

-- Amounts to reach by a day, in the money of today. The progress and the projection are computed when read from the account
-- snapshots. "all_accounts" is explicit: a goal whose chosen accounts are all deleted must not count every other account.
CREATE TABLE "goals"
(
    "id"           uuid PRIMARY KEY NOT NULL DEFAULT (gen_random_uuid()),
    "user_id"      uuid             NOT NULL REFERENCES "users" ("id") ON DELETE CASCADE,
    "name"         varchar(100)     NOT NULL,
    "currency"     varchar(10)      NOT NULL,
    "target"       numeric(18, 2)   NOT NULL CHECK ("target" > 0),
    "target_date"  date             NOT NULL,
    "monthly"      numeric(18, 2)   NULL, -- monthly saving (NULL: suggested from the recent net flows)
    "return_rate"  numeric(5, 2)    NOT NULL, -- expected yearly return, in %
    "inflation"    numeric(5, 2)    NOT NULL, -- yearly, in %
    "all_accounts" boolean          NOT NULL DEFAULT true,
    "created_at"   timestamptz      NOT NULL DEFAULT (NOW())
);
CREATE INDEX "goals_user_id_idx" ON "goals" ("user_id");

CREATE TABLE "goal_accounts"
(
    "goal_id"    uuid NOT NULL REFERENCES "goals" ("id") ON DELETE CASCADE,
    "account_id" uuid NOT NULL REFERENCES "accounts" ("id") ON DELETE CASCADE,
    PRIMARY KEY ("goal_id", "account_id")
);
CREATE INDEX "goal_accounts_account_id_idx" ON "goal_accounts" ("account_id");

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin

DROP TABLE IF EXISTS "goal_accounts";
DROP TABLE IF EXISTS "goals";

-- +goose StatementEnd
