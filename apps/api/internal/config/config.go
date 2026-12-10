// Package config turns the process environment into the settings the API needs.
// Everything has a working default so `go run ./cmd/api` starts with no setup.
package config

import (
	"strconv"
	"strings"
)

// Environment variables. They are prefixed to keep them apart from anything
// else running on the machine.
const (
	envAddr              = "PCL_API_ADDR"
	envDataDir           = "PCL_API_DATA_DIR"
	envCORSOrigins       = "PCL_API_CORS_ORIGINS"
	envSupabaseURL       = "PCL_SUPABASE_URL"
	envSupabaseAnonKey   = "PCL_SUPABASE_ANON_KEY"
	envSupabaseJWTSecret = "PCL_SUPABASE_JWT_SECRET"
	envSupabaseJWTAud    = "PCL_SUPABASE_JWT_AUD"
	envAuthCookieName    = "PCL_AUTH_COOKIE_NAME"
	envAuthCookieSecure  = "PCL_AUTH_COOKIE_SECURE"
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

	// SupabaseURL and SupabaseAnonKey enable the auth endpoints. Empty values
	// leave the catalogue working and make auth answer unavailable.
	SupabaseURL     string
	SupabaseAnonKey string
	// SupabaseJWTSecret is optional. When set, access tokens are verified
	// locally with HS256; when empty, Supabase Auth validates them.
	SupabaseJWTSecret string
	// SupabaseJWTAudience is the expected "aud" claim.
	SupabaseJWTAudience string

	// AuthCookieName is the HttpOnly cookie that carries the session.
	AuthCookieName string
	// AuthCookieSecure marks that cookie Secure; false is only for local HTTP.
	AuthCookieSecure bool
}

// Load reads the environment through getenv, which keeps this testable without
// touching the real process environment. Empty values fall back to defaults.
func Load(getenv func(string) string) Config {
	return Config{
		Addr:                valueOrDefault(getenv(envAddr), ":8080"),
		DataDir:             valueOrDefault(getenv(envDataDir), "./data"),
		CORSOrigins:         splitOrigins(getenv(envCORSOrigins)),
		SupabaseURL:         valueOrDefault(getenv(envSupabaseURL), ""),
		SupabaseAnonKey:     valueOrDefault(getenv(envSupabaseAnonKey), ""),
		SupabaseJWTSecret:   valueOrDefault(getenv(envSupabaseJWTSecret), ""),
		SupabaseJWTAudience: valueOrDefault(getenv(envSupabaseJWTAud), "authenticated"),
		AuthCookieName:      valueOrDefault(getenv(envAuthCookieName), "pcl_session"),
		AuthCookieSecure:    boolOrDefault(getenv(envAuthCookieSecure), false),
	}
}

func valueOrDefault(value, fallback string) string {
	if strings.TrimSpace(value) == "" {
		return fallback
	}
	return strings.TrimSpace(value)
}

// boolOrDefault keeps an invalid environment value from turning a security flag
// on: anything but a recognized boolean keeps the safe fallback.
func boolOrDefault(value string, fallback bool) bool {
	parsed, err := strconv.ParseBool(strings.TrimSpace(value))
	if err != nil {
		return fallback
	}
	return parsed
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
