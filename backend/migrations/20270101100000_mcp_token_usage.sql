-- +goose Up
-- +goose StatementBegin

-- Calls of the MCP tools, counted per token, tool and day (UTC): neither the questions, the arguments nor the answers.
-- Kept apart from audit_events, which holds the actions of the users.
CREATE TABLE IF NOT EXISTS "mcp_token_usage"
(
    "day"            date        NOT NULL,
    "token_id"       uuid        NOT NULL,
    "tool"           varchar(64) NOT NULL,
    "calls"          integer     NOT NULL DEFAULT 0,
    "errors"         integer     NOT NULL DEFAULT 0,
    "last_called_at" timestamptz NOT NULL DEFAULT (NOW()),
    PRIMARY KEY ("day", "token_id", "tool"), -- the day first: the old rows are purged by day
    FOREIGN KEY ("token_id") REFERENCES "mcp_tokens" ("id") ON DELETE CASCADE
);

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS "mcp_token_usage";
-- +goose StatementEnd
