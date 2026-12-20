package service

import (
	"testing"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/Zapharaos/fihub-backend/internal/models"
)

// An archived account is read-only: no writes until it is unarchived
func TestArchivedAccountIsReadOnly(t *testing.T) {
	f := useStrictAccounts(t)
	userID := uuid.New()
	a := f.add(userID)

	if _, err := getWritableAccount(userID, a.ID); err != nil {
		t.Fatalf("active account: unexpected error %v", err)
	}

	a.Archived = true
	f.accounts[a.ID] = a
	_, err := getWritableAccount(userID, a.ID)
	if status.Code(err) != codes.Aborted || status.Convert(err).Message() != models.ErrAccountArchived.Error() {
		t.Fatalf("archived account: got %v, want Aborted account-archived", err)
	}
	if err := fillAccount(&models.TransactionInput{UserID: userID, AccountID: a.ID}); status.Code(err) != codes.Aborted {
		t.Fatalf("transaction on archived account: got %v, want Aborted", err)
	}
}
