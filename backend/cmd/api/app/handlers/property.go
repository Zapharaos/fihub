package handlers

import (
	"encoding/json"
	"net/http"

	"github.com/Zapharaos/fihub-backend/cmd/api/app/clients"
	"github.com/Zapharaos/fihub-backend/cmd/api/app/handlers/render"
	"github.com/Zapharaos/fihub-backend/gen/go/portfoliopb"
	"github.com/Zapharaos/fihub-backend/internal/mappers"
	"github.com/Zapharaos/fihub-backend/internal/models"
	"github.com/google/uuid"
)

// GetNetWorth godoc
//
// @Id 				GetNetWorth
//
// @Summary 		Net worth over time
// @Description 	Returns the value of the accounts plus the properties minus what is left to repay on the loans, over time, in the
// @Description 	base currency and for the share of the user. The other portfolio endpoints leave the properties and loans out.
// @Tags 			Portfolio
// @Produce 		json
// @Param 			from 		query 	string 		false 	"first day (YYYY-MM-DD, default: the first snapshot, purchase or loan)"
// @Param 			to 			query 	string 		false 	"last day (YYYY-MM-DD, default: the last snapshot)"
// @Param 			granularity query 	string 		false 	"day (default), week, month" Enums(day, week, month)
// @Security 		Bearer
// @Success 		200 {object} 	models.NetWorth 			"net worth"
// @Failure 		400 {object} 	render.ErrorResponse 		"Bad Request (date-invalid, granularity-invalid)"
// @Failure 		401 {string} 	string 						"Permission denied"
// @Failure 		500 {object} 	render.ErrorResponse 		"Internal Server Error"
// @Router /api/v1/portfolio/net-worth [get]
func GetNetWorth(w http.ResponseWriter, r *http.Request) {
	userID, ok := portfolioUser(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	response, err := clients.C().Portfolio().GetNetWorth(r.Context(), &portfoliopb.GetNetWorthRequest{
		UserId: userID, From: q.Get("from"), To: q.Get("to"), Granularity: q.Get("granularity"),
	})
	if err != nil {
		portfolioError(w, r, err, "Get net worth")
		return
	}
	render.JSON(w, r, mappers.NetWorthFromProto(response))
}

// GetProperties godoc
//
// @Id 				GetProperties
//
// @Summary 		List the properties and loans
// @Description 	Returns the properties (value, remaining debt and equity) and the loans (remaining balance, monthly payment, end) of
// @Description 	the user. The figures are the ones of today, for the share of the user and in the base currency.
// @Tags 			Portfolio
// @Produce 		json
// @Security 		Bearer
// @Success 		200 {object} 	models.Properties 			"properties and loans"
// @Failure 		401 {string} 	string 						"Permission denied"
// @Failure 		500 {object} 	render.ErrorResponse 		"Internal Server Error"
// @Router /api/v1/portfolio/properties [get]
func GetProperties(w http.ResponseWriter, r *http.Request) {
	userID, ok := portfolioUser(w, r)
	if !ok {
		return
	}
	response, err := clients.C().Portfolio().GetProperties(r.Context(), &portfoliopb.GetPropertiesRequest{UserId: userID})
	if err != nil {
		portfolioError(w, r, err, "Get properties")
		return
	}
	render.JSON(w, r, mappers.PropertiesFromProto(response))
}

// CreateProperty godoc
//
// @Id 				CreateProperty
//
// @Summary 		Create a property
// @Description 	The valuations replace the previous ones: one per day, from the purchase to today.
// @Tags 			Portfolio
// @Accept 			json
// @Produce 		json
// @Param 			property 	body 	models.PropertyInput 	true 	"property (json)"
// @Security 		Bearer
// @Success 		200 {object} 	models.Property 				"property"
// @Failure 		400 {object} 	render.ErrorResponse 		"Bad Request (body-invalid, property-name-invalid, property-currency-invalid, property-amount-invalid, property-share-invalid, property-date-invalid, property-valuation-invalid, property-limit-exceeded)"
// @Failure 		401 {string} 	string 						"Permission denied"
// @Failure 		500 {object} 	render.ErrorResponse 		"Internal Server Error"
// @Router /api/v1/portfolio/properties [post]
func CreateProperty(w http.ResponseWriter, r *http.Request) {
	saveProperty(w, r, uuid.Nil)
}

// UpdateProperty godoc
//
// @Id 				UpdateProperty
//
// @Summary 		Update a property
// @Description 	The valuations replace the previous ones: one per day, from the purchase to today.
// @Tags 			Portfolio
// @Accept 			json
// @Produce 		json
// @Param 			id 			path 	string 		true 	"property ID"
// @Param 			property 	body 	models.PropertyInput 	true 	"property (json)"
// @Security 		Bearer
// @Success 		200 {object} 	models.Property 				"property"
// @Failure 		400 {object} 	render.ErrorResponse 		"Bad Request (body-invalid, property-name-invalid, property-currency-invalid, property-amount-invalid, property-share-invalid, property-date-invalid, property-valuation-invalid, property-limit-exceeded)"
// @Failure 		401 {string} 	string 						"Permission denied"
// @Failure 		404 {string} 	string 						"Not Found"
// @Failure 		500 {object} 	render.ErrorResponse 		"Internal Server Error"
// @Router /api/v1/portfolio/properties/{id} [put]
func UpdateProperty(w http.ResponseWriter, r *http.Request) {
	id, ok := U().ParseParamUUID(w, r, "id")
	if !ok {
		return
	}
	saveProperty(w, r, id)
}

func saveProperty(w http.ResponseWriter, r *http.Request, id uuid.UUID) {
	userID, ok := portfolioUser(w, r)
	if !ok {
		return
	}
	property := models.Property{ID: id}
	if err := json.NewDecoder(r.Body).Decode(&property.PropertyInput); err != nil {
		render.BadRequest(w, r, errBodyInvalid)
		return
	}
	response, err := clients.C().Portfolio().SaveProperty(r.Context(), &portfoliopb.SavePropertyRequest{UserId: userID, Property: mappers.PropertyToProto(property)})
	if err != nil {
		portfolioError(w, r, err, "Save property")
		return
	}
	if property, err = mappers.PropertyFromProto(response); err != nil {
		portfolioError(w, r, err, "Save property")
		return
	}
	render.JSON(w, r, property)
}

// DeleteProperty godoc
//
// @Id 				DeleteProperty
//
// @Summary 		Delete a property
// @Description 	The loans of a deleted property are kept. To keep the history, set the day of the sale instead.
// @Tags 			Portfolio
// @Produce 		json
// @Param 			id 			path 	string 		true 	"property ID"
// @Security 		Bearer
// @Success 		200 {string} 	string 						"Status OK"
// @Failure 		401 {string} 	string 						"Permission denied"
// @Failure 		404 {string} 	string 						"Not Found"
// @Failure 		500 {object} 	render.ErrorResponse 		"Internal Server Error"
// @Router /api/v1/portfolio/properties/{id} [delete]
func DeleteProperty(w http.ResponseWriter, r *http.Request) {
	id, ok := U().ParseParamUUID(w, r, "id")
	if !ok {
		return
	}
	userID, ok := portfolioUser(w, r)
	if !ok {
		return
	}
	if _, err := clients.C().Portfolio().DeleteProperty(r.Context(), &portfoliopb.DeletePropertyRequest{UserId: userID, Id: id.String()}); err != nil {
		portfolioError(w, r, err, "Delete property")
		return
	}
	render.OK(w, r)
}

// CreateLoan godoc
//
// @Id 				CreateLoan
//
// @Summary 		Create a loan
// @Description 	Without a payment, it is computed from the rate and the duration. A payment equal to the interest leaves the capital
// @Description 	to the last one. The changes (partial early repayment, new rate) replace the previous ones.
// @Tags 			Portfolio
// @Accept 			json
// @Produce 		json
// @Param 			loan 	body 	models.LoanInput 	true 	"loan (json)"
// @Security 		Bearer
// @Success 		200 {object} 	models.Loan 				"loan"
// @Failure 		400 {object} 	render.ErrorResponse 		"Bad Request (body-invalid, property-name-invalid, property-currency-invalid, property-amount-invalid, property-share-invalid, property-date-invalid, loan-rate-invalid, loan-months-invalid, loan-payment-invalid, loan-change-invalid, property-limit-exceeded)"
// @Failure 		401 {string} 	string 						"Permission denied"
// @Failure 		404 {string} 	string 						"Not Found"
// @Failure 		500 {object} 	render.ErrorResponse 		"Internal Server Error"
// @Router /api/v1/portfolio/loans [post]
func CreateLoan(w http.ResponseWriter, r *http.Request) {
	saveLoan(w, r, uuid.Nil)
}

// UpdateLoan godoc
//
// @Id 				UpdateLoan
//
// @Summary 		Update a loan
// @Description 	Without a payment, it is computed from the rate and the duration. A payment equal to the interest leaves the capital
// @Description 	to the last one. The changes (partial early repayment, new rate) replace the previous ones.
// @Tags 			Portfolio
// @Accept 			json
// @Produce 		json
// @Param 			id 			path 	string 		true 	"loan ID"
// @Param 			loan 	body 	models.LoanInput 	true 	"loan (json)"
// @Security 		Bearer
// @Success 		200 {object} 	models.Loan 				"loan"
// @Failure 		400 {object} 	render.ErrorResponse 		"Bad Request (body-invalid, property-name-invalid, property-currency-invalid, property-amount-invalid, property-share-invalid, property-date-invalid, loan-rate-invalid, loan-months-invalid, loan-payment-invalid, loan-change-invalid, property-limit-exceeded)"
// @Failure 		401 {string} 	string 						"Permission denied"
// @Failure 		404 {string} 	string 						"Not Found"
// @Failure 		500 {object} 	render.ErrorResponse 		"Internal Server Error"
// @Router /api/v1/portfolio/loans/{id} [put]
func UpdateLoan(w http.ResponseWriter, r *http.Request) {
	id, ok := U().ParseParamUUID(w, r, "id")
	if !ok {
		return
	}
	saveLoan(w, r, id)
}

func saveLoan(w http.ResponseWriter, r *http.Request, id uuid.UUID) {
	userID, ok := portfolioUser(w, r)
	if !ok {
		return
	}
	loan := models.Loan{ID: id}
	if err := json.NewDecoder(r.Body).Decode(&loan.LoanInput); err != nil {
		render.BadRequest(w, r, errBodyInvalid)
		return
	}
	response, err := clients.C().Portfolio().SaveLoan(r.Context(), &portfoliopb.SaveLoanRequest{UserId: userID, Loan: mappers.LoanToProto(loan)})
	if err != nil {
		portfolioError(w, r, err, "Save loan")
		return
	}
	if loan, err = mappers.LoanFromProto(response); err != nil {
		portfolioError(w, r, err, "Save loan")
		return
	}
	render.JSON(w, r, loan)
}

// DeleteLoan godoc
//
// @Id 				DeleteLoan
//
// @Summary 		Delete a loan
// @Description 	To keep the history, set the day of the early repayment instead.
// @Tags 			Portfolio
// @Produce 		json
// @Param 			id 			path 	string 		true 	"loan ID"
// @Security 		Bearer
// @Success 		200 {string} 	string 						"Status OK"
// @Failure 		401 {string} 	string 						"Permission denied"
// @Failure 		404 {string} 	string 						"Not Found"
// @Failure 		500 {object} 	render.ErrorResponse 		"Internal Server Error"
// @Router /api/v1/portfolio/loans/{id} [delete]
func DeleteLoan(w http.ResponseWriter, r *http.Request) {
	id, ok := U().ParseParamUUID(w, r, "id")
	if !ok {
		return
	}
	userID, ok := portfolioUser(w, r)
	if !ok {
		return
	}
	if _, err := clients.C().Portfolio().DeleteLoan(r.Context(), &portfoliopb.DeleteLoanRequest{UserId: userID, Id: id.String()}); err != nil {
		portfolioError(w, r, err, "Delete loan")
		return
	}
	render.OK(w, r)
}
