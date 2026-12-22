package repositories_test

import (
	"testing"

	"github.com/Zapharaos/fihub-backend/cmd/auth/app/repositories"
	"github.com/Zapharaos/fihub-backend/test"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	sqlxmock "github.com/zhashkevych/go-sqlxmock"
)

func TestPostgresRepository_Identities(t *testing.T) {
	var sqlxMock test.Sqlx
	sqlxMock.CreateFullTestSqlx(t)
	defer sqlxMock.CleanTestSqlx()
	repository := repositories.NewPostgresRepository(sqlxMock.DB)
	userID := uuid.New()

	sqlxMock.Mock.ExpectQuery("FROM user_identities").WillReturnRows(sqlxmock.NewRows([]string{"user_id"}))
	_, found, err := repository.GetUserIDByIdentity("iss", "sub")
	assert.NoError(t, err)
	assert.False(t, found)

	sqlxMock.Mock.ExpectQuery("FROM user_identities").WillReturnRows(sqlxmock.NewRows([]string{"user_id"}).AddRow(userID.String()))
	got, found, err := repository.GetUserIDByIdentity("iss", "sub")
	assert.NoError(t, err)
	assert.True(t, found)
	assert.Equal(t, userID, got)

	sqlxMock.Mock.ExpectQuery("FROM user_identities").WillReturnError(assert.AnError)
	_, found, err = repository.GetUserIDByIdentity("iss", "sub")
	assert.Error(t, err)
	assert.False(t, found)

	sqlxMock.Mock.ExpectExec("INSERT INTO user_identities").WillReturnResult(sqlxmock.NewResult(0, 1))
	assert.NoError(t, repository.LinkIdentity(userID, "iss", "sub"))

	sqlxMock.Mock.ExpectQuery("SELECT EXISTS").WillReturnRows(sqlxmock.NewRows([]string{"exists"}).AddRow(true))
	linked, err := repository.HasIdentity(userID)
	assert.NoError(t, err)
	assert.True(t, linked)

	sqlxMock.Mock.ExpectExec("UPDATE mcp_tokens").WillReturnResult(sqlxmock.NewResult(0, 0))
	assert.NoError(t, repository.RevokeAllMCPTokens(userID), "no token is not an error")
}
