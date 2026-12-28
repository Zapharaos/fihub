package app

import (
	"github.com/spf13/viper"
	"log"
)

// ConfigPath is the toml configuration file path
var ConfigPath = "config"

// EnvPrefix is the standard environment variable prefix
var EnvPrefix = "FIHUB"

// SetConfigurationDefaults sets the default configuration values.
// Startup only: viper is not safe for concurrent writes, never call it while serving requests.
func SetConfigurationDefaults() {
	viper.SetDefault("OIDC_REQUIRE_VERIFIED_EMAIL", true)
	viper.SetDefault("OIDC_SCOPES", "groups")
	viper.SetDefault("SIGNUP_ENABLED", true)
}

// InitConfiguration initializes the application configuration
func InitConfiguration(name string) error {
	SetConfigurationDefaults()

	// Set up Viper to read the main configuration file
	viper.SetConfigName("fihub-" + name)
	viper.AddConfigPath(ConfigPath)
	viper.SetEnvPrefix(EnvPrefix)
	viper.AutomaticEnv()

	// Read the configuration file
	err := viper.ReadInConfig()
	if err != nil {
		log.Printf("Failed to read configuration file: %v", err)
		return err
	}

	return nil
}
