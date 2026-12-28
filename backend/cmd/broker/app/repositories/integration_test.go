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
}
