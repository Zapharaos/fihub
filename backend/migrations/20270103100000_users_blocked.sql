-- +goose Up
-- A blocked user keeps the account and its data, but cannot log in nor use a session or a token
ALTER TABLE "users" ADD COLUMN "blocked_at" timestamptz;

-- +goose Down
ALTER TABLE "users" DROP COLUMN IF EXISTS "blocked_at";
