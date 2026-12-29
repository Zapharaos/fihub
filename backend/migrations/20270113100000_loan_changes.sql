-- +goose Up
-- +goose StatementBegin

-- What changed on a loan from a day: capital repaid early, new rate (NULL: the same). Then the monthly payment is the
-- one entered, else the same one ("keep_payment": the loan ends sooner or later), else computed to keep the end.
CREATE TABLE "loan_changes"
(
    "loan_id"      uuid           NOT NULL REFERENCES "loans" ("id") ON DELETE CASCADE,
    "changed_on"   date           NOT NULL,
    "repaid"       numeric(18, 2) NOT NULL DEFAULT 0,
    "rate"         numeric(7, 4)  NULL,
    "payment"      numeric(18, 2) NULL,
    "keep_payment" boolean        NOT NULL DEFAULT FALSE,
    PRIMARY KEY ("loan_id", "changed_on")
);

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin

DROP TABLE IF EXISTS "loan_changes";

-- +goose StatementEnd
