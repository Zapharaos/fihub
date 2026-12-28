package service

import (
	"os"
	"testing"

	"github.com/Zapharaos/fihub-backend/internal/app"
)

// TestMain sets the configuration defaults, as InitConfiguration does at startup
func TestMain(m *testing.M) {
	app.SetConfigurationDefaults()
	os.Exit(m.Run())
}
