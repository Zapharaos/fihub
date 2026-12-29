package handlers_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/Zapharaos/fihub-backend/cmd/api/app/handlers"
	"github.com/Zapharaos/fihub-backend/gen/go/portfoliopb"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestPropertyHandlersRequireAuthentication(t *testing.T) {
	setPortfolioClient(t, "", false, uuid.New(), "")
	for _, h := range []http.HandlerFunc{handlers.GetNetWorth, handlers.GetProperties, handlers.CreateProperty, handlers.UpdateProperty,
		handlers.DeleteProperty, handlers.CreateLoan, handlers.UpdateLoan, handlers.DeleteLoan} {
		assert.Equal(t, http.StatusUnauthorized, serve(h, "POST", "/portfolio", strings.NewReader("{}"), "application/json").StatusCode)
	}
}

func TestPropertyHandlers(t *testing.T) {
	user, id := uuid.NewString(), uuid.New()
	pc := setPortfolioClient(t, user, true, id, "")

	pc.EXPECT().SaveProperty(gomock.Any(), gomock.Any()).DoAndReturn(func(_ any, req *portfoliopb.SavePropertyRequest, _ ...any) (*portfoliopb.Property, error) {
		assert.Equal(t, user, req.GetUserId())
		assert.Equal(t, id.String(), req.GetProperty().GetId(), "the id of the path, not the one of the body")
		assert.Empty(t, req.GetProperty().GetFees(), "out of bounds: refused by the service, never written out")
		return req.GetProperty(), status.Error(codes.InvalidArgument, "property-amount-invalid")
	})
	body := `{"id":"` + uuid.NewString() + `","name":"Flat","currency":"EUR","purchased_on":"2020-01-01","purchase_price":"1","fees":"1e9999","share":"100"}`
	resp := serve(handlers.UpdateProperty, "PUT", "/portfolio/properties/x", strings.NewReader(body), "application/json")
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)

	pc.EXPECT().SaveLoan(gomock.Any(), gomock.Any()).DoAndReturn(func(_ any, req *portfoliopb.SaveLoanRequest, _ ...any) (*portfoliopb.Loan, error) {
		assert.Empty(t, req.GetLoan().GetId(), "created")
		return req.GetLoan(), nil
	})
	body = `{"name":"Mortgage","currency":"EUR","amount":"1000","rate":"1.5","started_on":"2020-01-01","months":12,"payment":null,"insurance":"0","share":"100"}`
	resp = serve(handlers.CreateLoan, "POST", "/portfolio/loans", strings.NewReader(body), "application/json")
	require.Equal(t, http.StatusOK, resp.StatusCode)
	loan := decodeJSON(t, resp)
	assert.Equal(t, "1.5", loan["rate"])
	assert.Nil(t, loan["payment"])

	assert.Equal(t, http.StatusBadRequest, serve(handlers.CreateLoan, "POST", "/portfolio/loans", strings.NewReader("{"), "application/json").StatusCode)

	pc.EXPECT().DeleteLoan(gomock.Any(), gomock.Any()).Return(nil, status.Error(codes.NotFound, "loan-not-found"))
	assert.Equal(t, http.StatusNotFound, serve(handlers.DeleteLoan, "DELETE", "/portfolio/loans/x", nil, "").StatusCode)

	pc.EXPECT().GetNetWorth(gomock.Any(), gomock.Any()).Return(&portfoliopb.GetNetWorthResponse{BaseCurrency: "EUR"}, nil)
	resp = serve(handlers.GetNetWorth, "GET", "/portfolio/net-worth?granularity=month", nil, "")
	require.Equal(t, http.StatusOK, resp.StatusCode)
	assert.Equal(t, []any{}, decodeJSON(t, resp)["points"])
}
