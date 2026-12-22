package service

import (
	"testing"

	"github.com/Zapharaos/fihub-backend/gen/go/transactionpb"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestParseTransactionFilterExactBounds: equal bounds select an exact value, both must be kept
func TestParseTransactionFilterExactBounds(t *testing.T) {
	filter, err := parseTransactionFilter(&transactionpb.ListTransactionsRequest{
		UserId: uuid.NewString(), MinAmount: "800", MaxAmount: "800", MinQuantity: "2", MaxQuantity: "2",
	})
	require.NoError(t, err)
	require.NotNil(t, filter.MinAmount)
	require.NotNil(t, filter.MaxAmount)
	require.NotNil(t, filter.MinQuantity)
	require.NotNil(t, filter.MaxQuantity)
	assert.Equal(t, "800", filter.MinAmount.String())
	assert.Equal(t, "2", filter.MaxQuantity.String())
}
