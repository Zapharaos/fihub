package metrics

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/spf13/viper"
	"github.com/stretchr/testify/assert"
)

func TestHandler(t *testing.T) {
	t.Cleanup(func() { collectors = nil; viper.Set("METRICS_TOKEN", "") })
	get := func(authorization string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodGet, "/metrics", nil)
		r.Header.Set("Authorization", authorization)
		w := httptest.NewRecorder()
		Handler(w, r)
		return w
	}
	var err error
	Register(func(context.Context) ([]Metric, error) {
		return []Metric{{Name: "fihub_x", Help: "X.", Type: "gauge", Samples: map[string]float64{Labels("a", "b", "c", `"d"`): 1.5}}}, err
	})

	assert.Equal(t, http.StatusNotFound, get("Bearer ").Code, "disabled without token")
	viper.Set("METRICS_TOKEN", "secret")
	assert.Equal(t, http.StatusUnauthorized, get("").Code)
	assert.Equal(t, http.StatusUnauthorized, get("Bearer wrong").Code)
	w := get("Bearer secret")
	assert.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, "# HELP fihub_x X.\n# TYPE fihub_x gauge\nfihub_x{a=\"b\",c=\"\\\"d\\\"\"} 1.5\n", w.Body.String())
	err = errors.New("db down")
	assert.Equal(t, http.StatusInternalServerError, get("Bearer secret").Code)
}
