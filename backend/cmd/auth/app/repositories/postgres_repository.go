package repositories

import (
	"database/sql"
	"errors"
	"time"

	"github.com/Zapharaos/fihub-backend/internal/models"
	"github.com/Zapharaos/fihub-backend/internal/utils"
	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
)

// PostgresRepository is a postgres implementation of Repository
type PostgresRepository struct {
	conn *sqlx.DB
}

// NewPostgresRepository returns a new instance of PostgresRepository
func NewPostgresRepository(dbClient *sqlx.DB) Repository {
	var repo Repository = &PostgresRepository{conn: dbClient}
	return repo
}

const sessionColumns = `s.id, s.user_id, s.user_agent, s.ip_address, s.country_code, s.created_at, s.last_seen_at, s.expires_at, s.revoked_at`

// CreateSession stores a new session
func (r *PostgresRepository) CreateSession(session models.Session) error {
	query := `INSERT INTO user_sessions (id, user_id, user_agent, ip_address, country_code, created_at, last_seen_at, expires_at)
			  VALUES (:id, :user_id, :user_agent, :ip_address, :country_code, :created_at, :last_seen_at, :expires_at)`
	_, err := r.conn.NamedExec(query, map[string]interface{}{
		"id":           session.ID,
		"user_id":      session.UserID,
		"user_agent":   session.UserAgent,
		"ip_address":   session.IPAddress,
		"country_code": session.CountryCode,
		"created_at":   session.CreatedAt,
		"last_seen_at": session.LastSeenAt,
		"expires_at":   session.ExpiresAt,
	})
	return err
}

// GetSession returns a session, whatever its state
func (r *PostgresRepository) GetSession(id uuid.UUID) (models.Session, bool, error) {
	rows, err := r.conn.Queryx(`SELECT `+sessionColumns+` FROM user_sessions as s WHERE s.id = $1
								AND NOT EXISTS (SELECT 1 FROM users u WHERE u.id = s.user_id AND u.blocked_at IS NOT NULL)`, id)
	if err != nil {
		return models.Session{}, false, err
	}
	defer func() { _ = rows.Close() }()

	return utils.ScanFirstStruct[models.Session](rows)
}

// TouchSession records the activity of a session (at most once per TouchInterval)
func (r *PostgresRepository) TouchSession(id uuid.UUID) error {
	_, err := r.conn.Exec(`UPDATE user_sessions SET last_seen_at = NOW() WHERE id = $1 AND last_seen_at < $2`,
		id, time.Now().Add(-TouchInterval))
	return err
}

// DeviceKnown reports whether the user already has sessions, and whether one has this user agent
func (r *PostgresRepository) DeviceKnown(userID uuid.UUID, userAgent string) (bool, bool, error) {
	var result struct {
		Total int64 `db:"total"`
		Match int64 `db:"match"`
	}
	err := r.conn.Get(&result, `SELECT COUNT(*) AS total, COUNT(*) FILTER (WHERE user_agent = $2) AS match
								FROM user_sessions WHERE user_id = $1`, userID, userAgent)
	if err != nil {
		return false, false, err
	}
	return result.Total > 0, result.Match > 0, nil
}

// ListSessions returns the active sessions of a user (most recent activity first)
func (r *PostgresRepository) ListSessions(userID uuid.UUID) ([]models.Session, error) {
	rows, err := r.conn.Queryx(`SELECT `+sessionColumns+` FROM user_sessions as s
								WHERE s.user_id = $1 AND s.revoked_at IS NULL AND s.expires_at > NOW()
								ORDER BY s.last_seen_at DESC, s.id`, userID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	return utils.ScanAllStruct[models.Session](rows)
}

// RevokeSession revokes an active session of a user
func (r *PostgresRepository) RevokeSession(userID, id uuid.UUID) error {
	result, err := r.conn.Exec(`UPDATE user_sessions SET revoked_at = NOW()
								WHERE id = $1 AND user_id = $2 AND revoked_at IS NULL AND expires_at > NOW()`, id, userID)
	if err != nil {
		return err
	}
	return noRowAsNotFound(result, models.ErrSessionNotFound)
}

// RevokeOtherSessions revokes every active session of a user but the given one
func (r *PostgresRepository) RevokeOtherSessions(userID, keepID uuid.UUID) (int64, error) {
	result, err := r.conn.Exec(`UPDATE user_sessions SET revoked_at = NOW()
								WHERE user_id = $1 AND id <> $2 AND revoked_at IS NULL AND expires_at > NOW()`, userID, keepID)
	if err != nil {
		return 0, err
	}
	return result.RowsAffected()
}

const mcpTokenColumns = `t.id, t.user_id, t.name, t.token_hash, t.created_at, t.expires_at, t.last_used_at, t.revoked_at`

// CreateMCPToken stores a new token (hash only)
func (r *PostgresRepository) CreateMCPToken(token models.MCPToken) error {
	query := `INSERT INTO mcp_tokens (id, user_id, name, token_hash, created_at, expires_at)
			  VALUES (:id, :user_id, :name, :token_hash, :created_at, :expires_at)`
	_, err := r.conn.NamedExec(query, map[string]interface{}{
		"id":         token.ID,
		"user_id":    token.UserID,
		"name":       token.Name,
		"token_hash": token.TokenHash,
		"created_at": token.CreatedAt,
		"expires_at": token.ExpiresAt,
	})
	return err
}

// GetMCPTokenByHash returns a token by its hash, whatever its state
func (r *PostgresRepository) GetMCPTokenByHash(hash string) (models.MCPToken, bool, error) {
	rows, err := r.conn.Queryx(`SELECT `+mcpTokenColumns+` FROM mcp_tokens as t WHERE t.token_hash = $1
								AND NOT EXISTS (SELECT 1 FROM users u WHERE u.id = t.user_id AND u.blocked_at IS NOT NULL)`, hash)
	if err != nil {
		return models.MCPToken{}, false, err
	}
	defer func() { _ = rows.Close() }()

	return utils.ScanFirstStruct[models.MCPToken](rows)
}

// ListMCPTokens returns the tokens of a user, newest first
func (r *PostgresRepository) ListMCPTokens(userID uuid.UUID) ([]models.MCPToken, error) {
	rows, err := r.conn.Queryx(`SELECT `+mcpTokenColumns+` FROM mcp_tokens as t
								WHERE t.user_id = $1 AND t.revoked_at IS NULL
								ORDER BY t.created_at DESC, t.id`, userID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	return utils.ScanAllStruct[models.MCPToken](rows)
}

// RevokeMCPToken revokes an active token of a user
func (r *PostgresRepository) RevokeMCPToken(userID, id uuid.UUID) error {
	result, err := r.conn.Exec(`UPDATE mcp_tokens SET revoked_at = NOW()
								WHERE id = $1 AND user_id = $2 AND revoked_at IS NULL`, id, userID)
	if err != nil {
		return err
	}
	return noRowAsNotFound(result, models.ErrMCPTokenNotFound)
}

// RevokeAllMCPTokens revokes every active token of a user
func (r *PostgresRepository) RevokeAllMCPTokens(userID uuid.UUID) error {
	_, err := r.conn.Exec(`UPDATE mcp_tokens SET revoked_at = NOW() WHERE user_id = $1 AND revoked_at IS NULL`, userID)
	return err
}

// TouchMCPToken records the usage of a token (at most once per TouchInterval)
func (r *PostgresRepository) TouchMCPToken(id uuid.UUID) error {
	_, err := r.conn.Exec(`UPDATE mcp_tokens SET last_used_at = NOW()
						   WHERE id = $1 AND (last_used_at IS NULL OR last_used_at < $2)`, id, time.Now().Add(-TouchInterval))
	return err
}

// AddMCPTokenNetwork stores a network the token is used from; false when it was already known
func (r *PostgresRepository) AddMCPTokenNetwork(tokenID uuid.UUID, network string, retentionDays int) (bool, error) {
	result, err := r.conn.Exec(`INSERT INTO mcp_token_ips (token_id, network) VALUES ($1, $2) ON CONFLICT DO NOTHING`, tokenID, network)
	if err != nil {
		return false, err
	}
	added, err := result.RowsAffected()
	if err != nil || added == 0 {
		return false, err
	}
	_, err = r.conn.Exec(`DELETE FROM mcp_token_ips WHERE first_seen_at < $1`, time.Now().AddDate(0, 0, -retentionDays))
	return true, err
}

// RecordMCPUsage counts a call of a tool, and removes the counters older than the retention
func (r *PostgresRepository) RecordMCPUsage(tokenID uuid.UUID, tool string, failed bool, retentionDays int) error {
	_, err := r.conn.Exec(`INSERT INTO mcp_token_usage AS u (day, token_id, tool, calls, errors)
						   VALUES ((NOW() AT TIME ZONE 'UTC')::date, $1, $2, 1, $3::boolean::int)
						   ON CONFLICT (day, token_id, tool) DO UPDATE
						   SET calls = u.calls + 1, errors = u.errors + EXCLUDED.errors, last_called_at = NOW()`, tokenID, tool, failed)
	if err != nil {
		return err
	}
	_, err = r.conn.Exec(`DELETE FROM mcp_token_usage WHERE day < (NOW() AT TIME ZONE 'UTC')::date - $1::int`, retentionDays)
	return err
}

// ListMCPUsage returns the calls of the active tokens of a user over the last 30 days, per tool, most used first
func (r *PostgresRepository) ListMCPUsage(userID uuid.UUID) ([]models.MCPToolUsage, error) {
	rows, err := r.conn.Queryx(`SELECT u.token_id, u.tool, SUM(u.calls) AS calls, SUM(u.errors) AS errors,
									   COALESCE(SUM(u.calls) FILTER (WHERE u.day = (NOW() AT TIME ZONE 'UTC')::date), 0) AS today,
									   MAX(u.last_called_at) AS last_called_at
								FROM mcp_token_usage AS u JOIN mcp_tokens AS t ON t.id = u.token_id
								WHERE t.user_id = $1 AND t.revoked_at IS NULL AND u.day > (NOW() AT TIME ZONE 'UTC')::date - 30
								GROUP BY u.token_id, u.tool
								ORDER BY calls DESC, u.tool`, userID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	return utils.ScanAllStruct[models.MCPToolUsage](rows)
}

func noRowAsNotFound(result interface{ RowsAffected() (int64, error) }, notFound error) error {
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return notFound
	}
	return nil
}

// LastSessionCountry returns the country of the most recent session of a user having one ("" when none)
func (r *PostgresRepository) LastSessionCountry(userID uuid.UUID) (string, error) {
	var country string
	err := r.conn.Get(&country, `SELECT country_code FROM user_sessions
								 WHERE user_id = $1 AND country_code <> ''
								 ORDER BY created_at DESC LIMIT 1`, userID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return country, err
}

// IsUserBlocked reports whether an administrator blocked the user
func (r *PostgresRepository) IsUserBlocked(userID uuid.UUID) (bool, error) {
	var blocked bool
	err := r.conn.Get(&blocked, `SELECT EXISTS (SELECT 1 FROM users WHERE id = $1 AND blocked_at IS NOT NULL)`, userID)
	return blocked, err
}
