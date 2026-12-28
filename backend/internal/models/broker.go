package models

import (
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
)

var (
	errBrokerIdRequired   = errors.New("broker-required")
	errBrokerNameRequired = errors.New("name-required")
	// ErrCountryInvalid: the country is not an ISO 3166-1 alpha-2 code
	ErrCountryInvalid       = errors.New("country-invalid")
	errBrokerDetailsInvalid = errors.New("broker-details-invalid")
)

// Maximum lengths of the broker details
const (
	brokerLegalNameMaxLength = 200
	brokerAddressMaxLength   = 300
	brokerWebsiteMaxLength   = 200
)

// Broker represents a broker entity in the system
type Broker struct {
	ID       uuid.UUID     `json:"id" db:"id"`
	Name     string        `json:"name" db:"name"`
	ImageID  uuid.NullUUID `json:"image_id" db:"image_id" swaggertype:"string"`
	Disabled bool          `json:"disabled" db:"disabled"`
	// Details of the institution, asked by the French form 3916. On update: absent keeps the value, an empty string clears it.
	// Country is an ISO 3166-1 alpha-2 code
	Country   *string `json:"country,omitempty" db:"country" example:"DE"`
	LegalName *string `json:"legal_name,omitempty" db:"legal_name" example:"Trade Republic Bank GmbH"`
	Address   *string `json:"address,omitempty" db:"address"`
	Website   *string `json:"website,omitempty" db:"website" example:"https://traderepublic.com"`
}

// Normalize trims the details and upper-cases the country
func (b *Broker) Normalize() {
	for _, field := range []**string{&b.Country, &b.LegalName, &b.Address, &b.Website} {
		if *field != nil {
			value := strings.TrimSpace(**field)
			*field = &value
		}
	}
	if b.Country != nil {
		country := strings.ToUpper(*b.Country)
		b.Country = &country
	}
}

// IsValid checks if the Broker is valid (call Normalize first)
func (b Broker) IsValid() (bool, error) {
	if b.Name == "" {
		return false, errBrokerNameRequired
	}
	if b.Country != nil && *b.Country != "" && !IsValidCountry(*b.Country) {
		return false, ErrCountryInvalid
	}
	tooLong := func(value *string, limit int) bool { return value != nil && utf8.RuneCountInString(*value) > limit }
	if tooLong(b.LegalName, brokerLegalNameMaxLength) || tooLong(b.Address, brokerAddressMaxLength) ||
		tooLong(b.Website, brokerWebsiteMaxLength) {
		return false, errBrokerDetailsInvalid
	}
	return true, nil
}
