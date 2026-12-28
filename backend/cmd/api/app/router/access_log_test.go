package router

import (
	"bytes"
	"log"
	"net/http"
	"net/http/httptest"
	"testing"

	mw "github.com/go-chi/chi/v5/middleware"
	"github.com/stretchr/testify/assert"
)

func TestAccessLog_HidesCallbackCodes(t *testing.T) {
	var out bytes.Buffer
	handler := mw.RequestLogger(accessLog{&mw.DefaultLogFormatter{Logger: log.New(&out, "", 0), NoColor: true}})(
		http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
			assert.Equal(t, "v", r.URL.Query().Get("code"), "the handler still reads the query")
		}))

	handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/api/v1/bank/callback?code=v&state=s", nil))
	assert.Contains(t, out.String(), "/api/v1/bank/callback?[hidden]")
	assert.NotContains(t, out.String(), "code=v")

	out.Reset()
	handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/api/v1/assets?code=v", nil))
	assert.Contains(t, out.String(), "/api/v1/assets?code=v")
}
