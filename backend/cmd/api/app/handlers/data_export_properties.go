package handlers

import (
	"context"
	"strings"

	"github.com/Zapharaos/fihub-backend/cmd/api/app/clients"
	"github.com/Zapharaos/fihub-backend/gen/go/portfoliopb"
	"github.com/Zapharaos/fihub-backend/internal/mappers"
	"github.com/google/uuid"
)

// exportProperties adds the properties and loans of a user to a bundle
func exportProperties(response *portfoliopb.GetPropertiesResponse, bundle *ProfileExport) {
	estate := mappers.PropertiesFromProto(response)
	for _, p := range estate.Properties {
		bundle.Properties = append(bundle.Properties, p.Property)
	}
	for _, l := range estate.Loans {
		bundle.Loans = append(bundle.Loans, l.Loan)
	}
}

// importProperties adds the properties and loans of a bundle. The ones the user already has (same name and day) are kept.
func importProperties(ctx context.Context, userID string, bundle ProfileExport, result *ProfileImportResult) error {
	client := clients.C().Portfolio()
	response, err := client.GetProperties(ctx, &portfoliopb.GetPropertiesRequest{UserId: userID})
	if err != nil {
		return err
	}
	estate := mappers.PropertiesFromProto(response)
	key := func(name, day string) string {
		return strings.ToLower(strings.TrimSpace(name)) + "/" + strings.TrimSpace(day)
	}

	// bundle id -> id on this instance
	ids := map[uuid.UUID]uuid.UUID{}
	properties := map[string]uuid.UUID{}
	for _, p := range estate.Properties {
		properties[key(p.Name, p.PurchasedOn)] = p.ID
	}
	for _, p := range bundle.Properties {
		if id, ok := properties[key(p.Name, p.PurchasedOn)]; ok {
			ids[p.ID] = id
			result.PropertiesExisting++
			continue
		}
		bundleID := p.ID
		p.ID = uuid.Nil
		saved, err := client.SaveProperty(ctx, &portfoliopb.SavePropertyRequest{UserId: userID, Property: mappers.PropertyToProto(p)})
		if err != nil {
			result.Errors = append(result.Errors, "property "+p.Name+": "+err.Error())
			continue
		}
		ids[bundleID], _ = uuid.Parse(saved.GetId())
		result.PropertiesCreated++
	}

	loans := map[string]bool{}
	for _, l := range estate.Loans {
		loans[key(l.Name, l.StartedOn)] = true
	}
	for _, l := range bundle.Loans {
		if loans[key(l.Name, l.StartedOn)] {
			result.PropertiesExisting++
			continue
		}
		l.ID = uuid.Nil
		if l.PropertyID != nil {
			if id, ok := ids[*l.PropertyID]; ok {
				l.PropertyID = &id
			} else {
				l.PropertyID = nil // its property was refused: the debt still counts
			}
		}
		if _, err := client.SaveLoan(ctx, &portfoliopb.SaveLoanRequest{UserId: userID, Loan: mappers.LoanToProto(l)}); err != nil {
			result.Errors = append(result.Errors, "loan "+l.Name+": "+err.Error())
			continue
		}
		result.PropertiesCreated++
	}
	return nil
}
