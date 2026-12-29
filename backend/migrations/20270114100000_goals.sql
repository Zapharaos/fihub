-- +goose Up
-- +goose StatementBegin

-- Amounts to reach. The progress is computed when read from the account snapshots. "all_accounts" is explicit: a goal whose
-- chosen accounts are all deleted must not count every other account.
CREATE TABLE "goals"
(
    "id"           uuid PRIMARY KEY NOT NULL DEFAULT (gen_random_uuid()),
    "user_id"      uuid             NOT NULL REFERENCES "users" ("id") ON DELETE CASCADE,
    "name"         varchar(100)     NOT NULL,
    "kind"         varchar(10)      NOT NULL CHECK ("kind" IN ('value', 'saving')), -- what the accounts are worth, or the net deposits
    "currency"     varchar(10)      NOT NULL,
    "target"       numeric(18, 2)   NOT NULL CHECK ("target" > 0),
    "start_date"   date             NOT NULL, -- the saving is followed from this day
    "target_date"  date             NULL,
    "share"        numeric(5, 2)    NOT NULL CHECK ("share" > 0 AND "share" <= 100), -- part of the accounts kept for this goal, in %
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
