package bankclass

import (
	"testing"

	"github.com/Zapharaos/fihub-backend/internal/models"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
)

func TestCategorizer(t *testing.T) {
	groceries, dining, fees, investments, custom := id(1), id(2), id(3), id(4), id(5)
	c := NewCategorizer([]models.SpendingCategory{
		{ID: groceries, Key: "groceries"}, {ID: dining, Key: "dining", Name: "Eating out"},
		{ID: fees, Key: "fees"}, {ID: investments, Key: "investments"}, {ID: custom, Name: "Café"},
	}, []models.SpendingRule{
		{Pattern: "market", CategoryID: dining},
		{Pattern: "Market  Café", CategoryID: custom},
	}, []string{"Trade République", "Nova", "--"})
	manual := uuid.NullUUID{UUID: fees, Valid: true}
	tests := []struct {
		name string
		row  models.TransactionStatsRow
		want uuid.UUID // uuid.Nil: none
	}{
		{"merchant category code", models.TransactionStatsRow{Type: models.WITHDRAWAL, MCC: "5411"}, groceries},
		{"renamed default category", models.TransactionStatsRow{Type: models.WITHDRAWAL, MCC: "5812"}, dining},
		{"deleted default category", models.TransactionStatsRow{Type: models.WITHDRAWAL, MCC: "4111"}, uuid.Nil},
		{"unknown code", models.TransactionStatsRow{Type: models.WITHDRAWAL, MCC: "abcd"}, uuid.Nil},
		{"rule before the code", models.TransactionStatsRow{Type: models.WITHDRAWAL, MCC: "5411", Counterparty: "SUPERMARKET"}, dining},
		{"longest rule, accents and spaces ignored", models.TransactionStatsRow{Type: models.WITHDRAWAL, Counterparty: "The MARKET CAFE"}, custom},
		{"description without counterparty", models.TransactionStatsRow{Type: models.WITHDRAWAL, Description: "CARD 12/03 MARKET"}, dining},
		{"description ignored with a counterparty", models.TransactionStatsRow{Type: models.WITHDRAWAL, Counterparty: "Shop", Description: "market"}, uuid.Nil},
		{"manual choice first", models.TransactionStatsRow{Type: models.WITHDRAWAL, MCC: "5411", Counterparty: "market", CategoryID: manual}, fees},
		{"broker", models.TransactionStatsRow{Type: models.WITHDRAWAL, Counterparty: "TRADE-REPUBLIQUE Bank GmbH"}, investments},
		{"broker in the description, before the code", models.TransactionStatsRow{Type: models.WITHDRAWAL, MCC: "5411", Description: "SEPA NOVA 12"}, investments},
		{"broker name inside a word", models.TransactionStatsRow{Type: models.WITHDRAWAL, Counterparty: "Novatel"}, uuid.Nil},
		{"rule before the broker", models.TransactionStatsRow{Type: models.WITHDRAWAL, Counterparty: "Nova Market"}, dining},
		{"fee of a broker", models.TransactionStatsRow{Type: models.FEE, Counterparty: "Nova"}, fees},
		{"money back from a broker", models.TransactionStatsRow{Type: models.DEPOSIT, Counterparty: "Nova"}, uuid.Nil},
		{"bank fee", models.TransactionStatsRow{Type: models.FEE}, fees},
		{"income", models.TransactionStatsRow{Type: models.DEPOSIT, Counterparty: "market"}, uuid.Nil},
		{"card refund", models.TransactionStatsRow{Type: models.DEPOSIT, MCC: "5411"}, groceries},
		{"manual refund", models.TransactionStatsRow{Type: models.DEPOSIT, CategoryID: manual}, fees},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := c.Category(tt.row)
			assert.Equal(t, tt.want != uuid.Nil, got.Valid)
			assert.Equal(t, tt.want, got.UUID)
		})
	}
	assert.True(t, c.IsInvestment(uuid.NullUUID{UUID: investments, Valid: true}))
	assert.False(t, c.IsInvestment(uuid.NullUUID{}))
	assert.False(t, NewCategorizer(nil, nil, nil).IsInvestment(uuid.NullUUID{}))
}
