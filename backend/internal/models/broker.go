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

// BrokerDetails are the details of a broker filled in by a user ("": same as the broker)
type BrokerDetails struct {
	// Country is an ISO 3166-1 alpha-2 code
	Country   string `json:"country" db:"country" example:"DE"`
	LegalName string `json:"legal_name" db:"legal_name" example:"Trade Republic Bank GmbH"`
	Address   string `json:"address" db:"address"`
	Website   string `json:"website" db:"website" example:"https://traderepublic.com"`
}

// Normalize trims the details and upper-cases the country
func (d *BrokerDetails) Normalize() {
	d.Country = strings.ToUpper(strings.TrimSpace(d.Country))
	d.LegalName, d.Address, d.Website = strings.TrimSpace(d.LegalName), strings.TrimSpace(d.Address), strings.TrimSpace(d.Website)
}

// IsValid checks the details (call Normalize first)
func (d BrokerDetails) IsValid() (bool, error) {
	if d.Country != "" && !IsValidCountry(d.Country) {
		return false, ErrCountryInvalid
	}
	if utf8.RuneCountInString(d.LegalName) > brokerLegalNameMaxLength || utf8.RuneCountInString(d.Address) > brokerAddressMaxLength ||
		utf8.RuneCountInString(d.Website) > brokerWebsiteMaxLength {
		return false, errBrokerDetailsInvalid
	}
	return true, nil
}

// details returns the details of the broker ("" when absent)
func (b Broker) details() BrokerDetails {
	value := func(s *string) string {
		if s == nil {
			return ""
		}
		return *s
	}
	return BrokerDetails{Country: value(b.Country), LegalName: value(b.LegalName), Address: value(b.Address), Website: value(b.Website)}
}

// Normalize trims the details and upper-cases the country
func (b *Broker) Normalize() {
	d := b.details()
	d.Normalize()
	for field, value := range map[**string]string{&b.Country: d.Country, &b.LegalName: d.LegalName, &b.Address: d.Address, &b.Website: d.Website} {
		if *field != nil {
			*field = &value
		}
	}
}

// IsValid checks if the Broker is valid (call Normalize first)
func (b Broker) IsValid() (bool, error) {
	if b.Name == "" {
		return false, errBrokerNameRequired
	}
	return b.details().IsValid()
}
