package models

import (
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"strings"
	"testing"
)

// TestBroker_IsValid tests the IsValid method of the Broker struct
func TestBroker_IsValid(t *testing.T) {
	// Define valid values
	validUUID := uuid.New()
	validName := "Valid Broker Name"

	// Define test cases
	tests := []struct {
		name     string // Test case name
		broker   Broker // Broker instance to test
		expected bool   // Expected result
		err      error  // Expected error
	}{
		{
			name: "valid broker",
			broker: Broker{
				ID:   validUUID,
				Name: validName,
			},
			expected: true,
			err:      nil,
		},
		{
			name: "invalid broker with empty name",
			broker: Broker{
				ID:   validUUID,
				Name: "",
			},
			expected: false,
			err:      errBrokerNameRequired,
		},
	}

	// Run tests
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := tt.broker.IsValid()
			assert.Equal(t, tt.expected, got)
			if tt.err != nil {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
			}
		})
	}
}

func TestBrokerDetails(t *testing.T) {
	country, address, long := " de ", " Berlin ", strings.Repeat("é", brokerAddressMaxLength+1)
	b := Broker{Name: "Trade Republic", Country: &country, Address: &address}
	b.Normalize()
	_, err := b.IsValid()
	assert.NoError(t, err)
	assert.Equal(t, "DE", *b.Country)
	assert.Equal(t, "Berlin", *b.Address)
	assert.Nil(t, b.LegalName, "absent stays absent: the update keeps the value")

	b.Address = &long
	_, err = b.IsValid()
	assert.ErrorIs(t, err, errBrokerDetailsInvalid)
	country = "Germany"
	_, err = Broker{Name: "x", Country: &country}.IsValid()
	assert.ErrorIs(t, err, ErrCountryInvalid)
	country = ""
	_, err = Broker{Name: "x", Country: &country}.IsValid()
	assert.NoError(t, err, "the country is optional")
}
