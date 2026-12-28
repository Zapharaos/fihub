package repositories_test

import (
	"os"
	"testing"

	"github.com/Zapharaos/fihub-backend/cmd/broker/app/repositories"
	"github.com/Zapharaos/fihub-backend/internal/models"
	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	_ "github.com/lib/pq"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestPostgresIntegration: an update without the details (a rename) keeps them, an empty string clears them
func TestPostgresIntegration(t *testing.T) {
	dsn := os.Getenv("FIHUB_TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("FIHUB_TEST_POSTGRES_DSN not set")
	}
	db, err := sqlx.Connect("postgres", dsn)
	require.NoError(t, err)
	defer func() { _ = db.Close() }()

	repo := repositories.NewPostgresRepository(db)
	country, address, empty := "DE", "Berlin", ""
	name := "Details " + uuid.NewString()[:8]
	id, err := repo.Create(models.Broker{Name: name, Country: &country, Address: &address})
	require.NoError(t, err)
	defer func() { _ = repo.Delete(id) }()

	require.NoError(t, repo.Update(models.Broker{ID: id, Name: name + " renamed", Address: &empty}))
	broker, found, err := repo.Get(id)
	require.NoError(t, err)
	require.True(t, found)
	assert.Equal(t, name+" renamed", broker.Name)
	assert.Equal(t, "DE", *broker.Country)
	assert.Equal(t, "", *broker.Address)
	assert.Equal(t, "", *broker.LegalName)

	// the details of a user are their own, and link the broker
	userID, otherID := uuid.New(), uuid.New()
	for _, u := range []uuid.UUID{userID, otherID} {
		_, err = db.Exec(`INSERT INTO users (id, email, password, updated_at) VALUES ($1, $2, 'x', NOW())`, u, u.String()+"@test")
		require.NoError(t, err)
	}
	defer func() { _, _ = db.Exec(`DELETE FROM users WHERE id IN ($1, $2)`, userID, otherID) }()
	users := repositories.NewUserPostgresRepository(db)
	mine := models.BrokerUser{UserID: userID, Broker: models.Broker{ID: id}}
	require.NoError(t, users.Create(models.BrokerUser{UserID: otherID, Broker: models.Broker{ID: id}}))
	for _, legalName := range []string{"First", "Second"} { // creates the link, then updates it
		mine.Details = models.BrokerDetails{Country: "LU", LegalName: legalName}
		found, err = users.SaveDetails(mine)
		require.NoError(t, err)
		assert.True(t, found)
	}
	list, err := users.GetAll(userID)
	require.NoError(t, err)
	require.Len(t, list, 1)
	assert.Equal(t, models.BrokerDetails{Country: "LU", LegalName: "Second"}, list[0].Details)
	assert.Equal(t, "DE", *list[0].Broker.Country, "the broker is unchanged")
	list, err = users.GetAll(otherID)
	require.NoError(t, err)
	assert.Equal(t, models.BrokerDetails{}, list[0].Details)
	mine.Broker.ID = uuid.New()
	found, err = users.SaveDetails(mine)
	require.NoError(t, err)
	assert.False(t, found, "unknown broker")
}
