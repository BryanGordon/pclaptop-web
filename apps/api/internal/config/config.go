// Package config turns the process environment into the settings the API needs.
// Everything has a working default so `go run ./cmd/api` starts with no setup.
package config

import "strings"

// Environment variables. They are prefixed to keep them apart from anything
// else running on the machine.
const (
	envAddr        = "PCL_API_ADDR"
	envDataDir     = "PCL_API_DATA_DIR"
	envCORSOrigins = "PCL_API_CORS_ORIGINS"
)

// Config is the resolved configuration.
type Config struct {
	// Addr is the listen address, e.g. ":8080".
	Addr string
	// DataDir is the directory the JSON store reads from. Relative paths resolve
	// against the process working directory.
	DataDir string
	// CORSOrigins are the browser origins allowed to call the API.
	CORSOrigins []string
}

// Load reads the environment through getenv, which keeps this testable without
// touching the real process environment. Empty values fall back to defaults.
func Load(getenv func(string) string) Config {
	return Config{
		Addr:        valueOrDefault(getenv(envAddr), ":8080"),
		DataDir:     valueOrDefault(getenv(envDataDir), "./data"),
		CORSOrigins: splitOrigins(getenv(envCORSOrigins)),
	}
}

func valueOrDefault(value, fallback string) string {
	if strings.TrimSpace(value) == "" {
		return fallback
	}
	return strings.TrimSpace(value)
}

// splitOrigins splits the comma-separated list as written. Trimming each entry
// and dropping the blanks happens in one place only, withCORS, which is the code
// that consumes the origins; keeping the entries raw here avoids normalizing the
// same value twice.
func splitOrigins(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return []string{"http://localhost:4321"}
	}
	return strings.Split(raw, ",")
}
