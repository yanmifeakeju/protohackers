package config

import "os"

// Port returns the listen address from PROTOHACKER_PORT, defaulting to :9000.
func Port() string {
	if port := os.Getenv("PROTOHACKER_PORT"); port != "" {
		return port
	}
	return ":9000"
}
