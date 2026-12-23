// Package metrics exposes the metrics of the services running in this process in the Prometheus text format.
package metrics

import (
	"context"
	"crypto/subtle"
	"fmt"
	"net/http"
	"strings"

	"github.com/spf13/viper"
	"go.uber.org/zap"
)

// Metric is a metric and its samples, keyed by what follows its name (suffix and labels, "" for none)
type Metric struct {
	Name, Help, Type string
	Samples          map[string]float64
}

// Collector returns the current metrics of a service
type Collector func(ctx context.Context) ([]Metric, error)

var collectors []Collector

// Register adds a collector. It must be called at boot, before serving.
func Register(c Collector) {
	collectors = append(collectors, c)
}

// Labels formats the labels of a sample, given as name, value pairs
func Labels(pairs ...string) string {
	parts := make([]string, 0, len(pairs)/2)
	for i := 0; i+1 < len(pairs); i += 2 {
		parts = append(parts, fmt.Sprintf("%s=%q", pairs[i], pairs[i+1]))
	}
	return "{" + strings.Join(parts, ",") + "}"
}

// Handler answers the metrics to the requests bearing METRICS_TOKEN. Without token configured, or in the gateway of
// the microservices mode (which runs no collector), the endpoint does not exist.
func Handler(w http.ResponseWriter, r *http.Request) {
	token := viper.GetString("METRICS_TOKEN")
	if token == "" || len(collectors) == 0 {
		http.NotFound(w, r)
		return
	}
	if subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+token)) != 1 {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	var b strings.Builder
	for _, collect := range collectors {
		list, err := collect(r.Context())
		if err != nil {
			zap.L().Error("Collect metrics", zap.Error(err))
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		for _, m := range list {
			fmt.Fprintf(&b, "# HELP %s %s\n# TYPE %s %s\n", m.Name, m.Help, m.Name, m.Type)
			for key, value := range m.Samples {
				fmt.Fprintf(&b, "%s%s %v\n", m.Name, key, value)
			}
		}
	}
	w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
	_, _ = w.Write([]byte(b.String()))
}
