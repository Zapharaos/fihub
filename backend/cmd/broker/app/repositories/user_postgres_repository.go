package repositories

import (
	"github.com/Zapharaos/fihub-backend/internal/models"
	"github.com/Zapharaos/fihub-backend/internal/utils"
	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
)

// UserPostgresRepository is a postgres interface for UserRepository
type UserPostgresRepository struct {
	conn *sqlx.DB
}

// NewUserPostgresRepository returns a new instance of UserPostgresRepository
func NewUserPostgresRepository(dbClient *sqlx.DB) UserRepository {
	r := UserPostgresRepository{
		conn: dbClient,
	}
	var repo UserRepository = &r
	return repo
}

const userBrokerColumns = `b.id AS "broker.id", b.name AS "broker.name", b.image_id AS "broker.image_id",
				b.country AS "broker.country", b.legal_name AS "broker.legal_name", b.address AS "broker.address",
				b.website AS "broker.website", ub.country AS "details.country", ub.legal_name AS "details.legal_name",
				ub.address AS "details.address", ub.website AS "details.website"`

// SaveDetails sets the details of a broker filled in by a user, and links the broker to the user if it is not yet: an
// account does not need the link. It returns false when the broker does not exist.
func (r *UserPostgresRepository) SaveDetails(userBroker models.BrokerUser) (bool, error) {
	result, err := r.conn.Exec(`INSERT INTO user_brokers (user_id, broker_id, country, legal_name, address, website)
		SELECT $1, b.id, $3, $4, $5, $6 FROM brokers b WHERE b.id = $2
		ON CONFLICT (user_id, broker_id) DO UPDATE SET country = EXCLUDED.country, legal_name = EXCLUDED.legal_name,
			address = EXCLUDED.address, website = EXCLUDED.website`,
		userBroker.UserID, userBroker.Broker.ID, userBroker.Details.Country, userBroker.Details.LegalName,
		userBroker.Details.Address, userBroker.Details.Website)
	if err != nil {
		return false, err
	}
	affected, err := result.RowsAffected()
	return affected > 0, err
}

// Create use to create a BrokerUser
func (r *UserPostgresRepository) Create(userBroker models.BrokerUser) error {
	// Prepare query
	query := `INSERT INTO user_brokers (user_id, broker_id)
				VALUES (:user_id, :broker_id)`
	params := map[string]interface{}{
		"user_id":   userBroker.UserID,
		"broker_id": userBroker.Broker.ID,
	}

	// Execute query
	_, err := r.conn.NamedExec(query, params)
	if err != nil {
		return err
	}

	return nil
}

// Get use to retrieve a BrokerUser by its id
func (r *UserPostgresRepository) Get(userBroker models.BrokerUser) (models.BrokerUser, bool, error) {
	// Prepare query
	query := `SELECT ` + userBrokerColumns + `
			  FROM user_brokers as ub
			  JOIN brokers AS b ON ub.broker_id = b.id
			  WHERE ub.user_id = :user_id AND ub.broker_id = :broker_id`
	params := map[string]interface{}{
		"user_id":   userBroker.UserID,
		"broker_id": userBroker.Broker.ID,
	}

	// Execute query
	rows, err := r.conn.NamedQuery(query, params)
	if err != nil {
		return models.BrokerUser{}, false, err
	}
	defer func() { _ = rows.Close() }()

	return utils.ScanFirstStruct[models.BrokerUser](rows)
}

// Delete use to delete a BrokerUser
func (r *UserPostgresRepository) Delete(userBroker models.BrokerUser) error {
	// Prepare query
	query := `DELETE FROM user_brokers as ub
			  WHERE ub.user_id = :user_id AND ub.broker_id = :broker_id`
	params := map[string]interface{}{
		"user_id":   userBroker.UserID,
		"broker_id": userBroker.Broker.ID,
	}

	// Execute query
	result, err := r.conn.NamedExec(query, params)
	if err != nil {
		return err
	}

	return utils.CheckRowAffected(result, 1)
}

// Exists use to check if a BrokerUser exists
func (r *UserPostgresRepository) Exists(userBroker models.BrokerUser) (bool, error) {
	// Prepare query
	query := `SELECT *
			  FROM user_brokers as ub
			  WHERE ub.user_id = :user_id AND ub.broker_id = :broker_id`
	params := map[string]interface{}{
		"user_id":   userBroker.UserID,
		"broker_id": userBroker.Broker.ID,
	}

	// Execute query
	rows, err := r.conn.NamedQuery(query, params)
	if err != nil {
		return false, err
	}
	defer func() { _ = rows.Close() }()

	return rows.Next(), nil
}

// GetAll use to get all Broker for a BrokerUser
func (r *UserPostgresRepository) GetAll(userID uuid.UUID) ([]models.BrokerUser, error) {
	// Prepare query
	query := `SELECT ` + userBrokerColumns + `
			  FROM user_brokers as ub
			  JOIN brokers AS b ON ub.broker_id = b.id
			  WHERE ub.user_id = :user_id`
	params := map[string]interface{}{
		"user_id": userID,
	}

	// Execute query
	rows, err := r.conn.NamedQuery(query, params)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	return utils.ScanAllStruct[models.BrokerUser](rows)
}
