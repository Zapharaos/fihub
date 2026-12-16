-- +goose Up
-- +goose StatementBegin
-- link existing bank-connection brokers to their users, which LinkAccounts did not do before
INSERT INTO "user_brokers" ("user_id", "broker_id")
SELECT DISTINCT "user_id", "broker_id" FROM "accounts" WHERE "type" = 'bank' AND "broker_id" IS NOT NULL
ON CONFLICT DO NOTHING;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
SELECT 1;
-- +goose StatementEnd
