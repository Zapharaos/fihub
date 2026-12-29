-- +goose Up
-- +goose StatementBegin

-- What the user says about a payee: a recurring payment, or not, whatever is detected. "payee" is the simplified name
-- (lower case, no accent nor number) which groups its payments.
CREATE TABLE "spending_recurring"
(
    "user_id"   uuid         NOT NULL REFERENCES "users" ("id") ON DELETE CASCADE,
    "payee"     varchar(200) NOT NULL,
    "recurring" boolean      NOT NULL,
    PRIMARY KEY ("user_id", "payee")
);

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin

DROP TABLE IF EXISTS "spending_recurring";

-- +goose StatementEnd
