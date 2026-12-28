-- +goose Up
-- +goose StatementBegin

-- Monthly budget of a spending category, in the analysis currency of the user (NULL: none)
ALTER TABLE "spending_categories" ADD COLUMN "budget" numeric(14, 2) NULL
    CONSTRAINT "spending_categories_budget_check" CHECK ("budget" > 0);

-- Alert preference: a budget is about to be reached, or is reached (sent once per threshold and month, see alerts_sent)
ALTER TABLE "users" ADD COLUMN "alert_budget" boolean NOT NULL DEFAULT true;

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin

DELETE FROM "alerts_sent" WHERE "kind" = 'budget';
ALTER TABLE "users" DROP COLUMN IF EXISTS "alert_budget";
ALTER TABLE "spending_categories" DROP COLUMN IF EXISTS "budget";

-- +goose StatementEnd
