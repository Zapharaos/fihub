-- +goose Up
-- +goose StatementBegin

-- Networks each MCP token was used from: a new one is recorded in audit_events (mcp_access)
CREATE TABLE IF NOT EXISTS "mcp_token_ips"
(
    "token_id"      uuid        NOT NULL,
    "network"       varchar(64) NOT NULL,
    "first_seen_at" timestamptz NOT NULL DEFAULT (NOW()),
    PRIMARY KEY ("token_id", "network"),
    FOREIGN KEY ("token_id") REFERENCES "mcp_tokens" ("id") ON DELETE CASCADE
);

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS "mcp_token_ips";
-- +goose StatementEnd
