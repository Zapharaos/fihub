package models

import (
	"testing"

	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
)

func TestParseAmount_Bounds(t *testing.T) {
	for _, value := range []string{"0", "-12.5", "0.000000000000000001", "1000000000000000", "1e3"} {
		_, err := ParseAmount(value)
		assert.NoError(t, err, value)
	}
	for _, value := range []string{"", "NaN", "Infinity", "1000000000000001", "-1e16", "1e2000000000", "1e-2000000000"} {
		_, err := ParseAmount(value)
		assert.Error(t, err, value)
	}
}

func TestTransactionInput_CheckAmounts(t *testing.T) {
	huge := decimal.New(1, 2000000000)
	assert.NoError(t, (&TransactionInput{}).CheckAmounts())
	assert.Equal(t, errQuantityInvalid, (&TransactionInput{Quantity: huge}).CheckAmounts())
	assert.Equal(t, errPriceInvalid, (&TransactionInput{PriceUnit: decimal.NewNullDecimal(huge)}).CheckAmounts())
	assert.Equal(t, errFeeInvalid, (&TransactionInput{Fee: huge}).CheckAmounts())
}
