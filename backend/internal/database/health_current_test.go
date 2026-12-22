package database

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	sqlmock "github.com/zhashkevych/go-sqlxmock"
)

// TestCurrentPostgres_RecoversOnce checks that the monitoring follows the connection replaced by a recovery:
// watching the one of the startup would close and reopen the pool at every check
func TestCurrentPostgres_RecoversOnce(t *testing.T) {
	defer ReplaceGlobals(Databases{})()
	db, _, err := sqlmock.Newx()
	require.NoError(t, err)
	defer func() { _ = db.Close() }()

	recoveries := make(chan struct{}, 100)
	stop := StartHealthMonitoring("Postgres", 10*time.Millisecond, CurrentPostgres{}, func() {
		DB().SetPostgres(PostgresDB{DB: db})
		recoveries <- struct{}{}
	})
	time.Sleep(200 * time.Millisecond)
	stop()

	assert.Len(t, recoveries, 1)
}
