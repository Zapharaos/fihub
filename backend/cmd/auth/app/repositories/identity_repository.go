package repositories

import (
	"database/sql"
	"errors"

	"github.com/google/uuid"
)

// GetUserIDByIdentity returns the user linked to a single sign-on identity
func (r *PostgresRepository) GetUserIDByIdentity(issuer, subject string) (uuid.UUID, bool, error) {
	var userID uuid.UUID
	err := r.conn.Get(&userID, `SELECT user_id FROM user_identities WHERE issuer = $1 AND subject = $2`, issuer, subject)
	if errors.Is(err, sql.ErrNoRows) {
		return uuid.Nil, false, nil
	}
	return userID, err == nil, err
}

// LinkIdentity links a single sign-on identity to a user (idempotent)
func (r *PostgresRepository) LinkIdentity(userID uuid.UUID, issuer, subject string) error {
	_, err := r.conn.Exec(`INSERT INTO user_identities (issuer, subject, user_id) VALUES ($1, $2, $3)
						   ON CONFLICT (issuer, subject) DO NOTHING`, issuer, subject, userID)
	return err
}

// HasIdentity reports whether a user is linked to a single sign-on identity
func (r *PostgresRepository) HasIdentity(userID uuid.UUID) (bool, error) {
	var exists bool
	err := r.conn.Get(&exists, `SELECT EXISTS (SELECT 1 FROM user_identities WHERE user_id = $1)`, userID)
	return exists, err
}
