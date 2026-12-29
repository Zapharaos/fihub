-- +goose Up
-- +goose StatementBegin

-- What the user says about a payee, whatever is detected: not a recurring payment ("none"), or one with its period
-- ("1w", "2w", "1m", "2m", "3m", "6m", "12m"; "auto": the closest one). "payee" is the simplified name
-- (lower case, no accent nor number) which groups its payments.
CREATE TABLE "spending_recurring"
(
    "user_id" uuid         NOT NULL REFERENCES "users" ("id") ON DELETE CASCADE,
    "payee"   varchar(200) NOT NULL,
    "choice"  varchar(4)   NOT NULL,
    PRIMARY KEY ("user_id", "payee")
);

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin

DROP TABLE IF EXISTS "spending_recurring";

-- +goose StatementEnd
