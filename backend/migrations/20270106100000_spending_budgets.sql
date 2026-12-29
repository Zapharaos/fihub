-- +goose Up
-- +goose StatementBegin

-- Monthly budgets of a spending category, in the analysis currency of the user: each one applies from its month until
-- the next one (NULL amount: no budget from this month), so that the past months keep theirs
CREATE TABLE "spending_budgets" (
    "category_id" uuid NOT NULL REFERENCES "spending_categories" ("id") ON DELETE CASCADE,
    "month" date NOT NULL CHECK (EXTRACT(DAY FROM "month") = 1),
    "amount" numeric(14, 2) NULL CHECK ("amount" > 0),
    PRIMARY KEY ("category_id", "month")
);

-- Alert preference: a budget is about to be reached, or is reached (sent once per threshold and month, see alerts_sent)
ALTER TABLE "users" ADD COLUMN "alert_budget" boolean NOT NULL DEFAULT true;

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin

DELETE FROM "alerts_sent" WHERE "kind" = 'budget';
ALTER TABLE "users" DROP COLUMN IF EXISTS "alert_budget";
DROP TABLE IF EXISTS "spending_budgets";

-- +goose StatementEnd
