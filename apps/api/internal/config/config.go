// Package config turns the process environment into the settings the API needs.
// Everything has a working default so `go run ./cmd/api` starts with no setup.
package config

import (
	"strconv"
	"strings"
	"time"
)

// Environment variables. They are prefixed to keep them apart from anything
// else running on the machine.
const (
	envAddr              = "PCL_API_ADDR"
	envPort              = "PORT"
	envCatalogueSource   = "PCL_API_CATALOGUE_SOURCE"
	envDataDir           = "PCL_API_DATA_DIR"
	envCORSOrigins       = "PCL_API_CORS_ORIGINS"
	envSanityProjectID   = "PCL_SANITY_PROJECT_ID"
	envSanityDataset     = "PCL_SANITY_DATASET"
	envSanityAPIVersion  = "PCL_SANITY_API_VERSION"
	envSanityToken       = "PCL_SANITY_TOKEN"
	envSanityCacheTTL    = "PCL_SANITY_CACHE_TTL"
	envSupabaseURL       = "PCL_SUPABASE_URL"
	envSupabaseAnonKey   = "PCL_SUPABASE_ANON_KEY"
	envSupabaseJWTSecret = "PCL_SUPABASE_JWT_SECRET"
	envSupabaseJWTAud    = "PCL_SUPABASE_JWT_AUD"
	envAuthCookieName    = "PCL_AUTH_COOKIE_NAME"
	envAuthCookieSecure  = "PCL_AUTH_COOKIE_SECURE"
	envRevalidateSecret  = "PCL_REVALIDATE_SECRET"
)

// Config is the resolved configuration.
type Config struct {
	// Addr is the listen address, e.g. ":8080".
	Addr string
	// CatalogueSource picks the store adapter: "sanity" reads the CMS, "json"
	// reads the local files (the API-only mode). Anything else falls back to
	// "sanity", the source of truth today.
	CatalogueSource string
	// DataDir is the directory the JSON adapter reads from. Relative paths
	// resolve against the process working directory.
	DataDir string
	// CORSOrigins are the browser origins allowed to call the API.
	CORSOrigins []string

	// Sanity connection. The project and dataset have the values the Studio
	// uses, so the API starts with no environment at all.
	SanityProjectID  string
	SanityDataset    string
	SanityAPIVersion string
	// SanityToken is optional: the dataset is public. Setting it makes the API
	// send a bearer token, which a private dataset or a rate limit would need.
	SanityToken string
	// SanityCacheTTL is how long one answer from Sanity is reused. The project
	// runs on the free plan, so the default is deliberately short but not zero.
	SanityCacheTTL time.Duration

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

	// RevalidateSecret guards POST /internal/cache/flush, the endpoint the
	// publish webhook calls. Empty disables the route.
	RevalidateSecret string
}

// Load reads the environment through getenv, which keeps this testable without
// touching the real process environment. Empty values fall back to defaults.
func Load(getenv func(string) string) Config {
	return Config{
		Addr:                listenAddr(getenv(envAddr), getenv(envPort)),
		CatalogueSource:     catalogueSource(getenv(envCatalogueSource)),
		DataDir:             valueOrDefault(getenv(envDataDir), "./data"),
		CORSOrigins:         splitOrigins(getenv(envCORSOrigins)),
		SanityProjectID:     valueOrDefault(getenv(envSanityProjectID), "8egd5wh9"),
		SanityDataset:       valueOrDefault(getenv(envSanityDataset), "production"),
		SanityAPIVersion:    valueOrDefault(getenv(envSanityAPIVersion), "2024-10-01"),
		SanityToken:         valueOrDefault(getenv(envSanityToken), ""),
		SanityCacheTTL:      durationOrDefault(getenv(envSanityCacheTTL), time.Minute),
		SupabaseURL:         valueOrDefault(getenv(envSupabaseURL), ""),
		SupabaseAnonKey:     valueOrDefault(getenv(envSupabaseAnonKey), ""),
		SupabaseJWTSecret:   valueOrDefault(getenv(envSupabaseJWTSecret), ""),
		SupabaseJWTAudience: valueOrDefault(getenv(envSupabaseJWTAud), "authenticated"),
		AuthCookieName:      valueOrDefault(getenv(envAuthCookieName), "pcl_session"),
		AuthCookieSecure:    boolOrDefault(getenv(envAuthCookieSecure), false),
		RevalidateSecret:    valueOrDefault(getenv(envRevalidateSecret), ""),
	}
}

// listenAddr resolves the address the HTTP server binds to. PCL_API_ADDR is
// explicit and wins over everything else. PORT is the variable a hosting
// platform injects (Render, Heroku) and carries only the number, so the
// wildcard host is prepended: a container has to listen on every interface for
// the platform to reach it. With neither set, ":8080" keeps `go run ./cmd/api`
// starting with no setup.
func listenAddr(explicit, platformPort string) string {
	if value := strings.TrimSpace(explicit); value != "" {
		return value
	}
	if port := strings.TrimSpace(platformPort); port != "" {
		return ":" + port
	}
	return ":8080"
}

// catalogueSource keeps an unknown value from selecting nothing: only the
// literal "json" switches to the local files, which is the explicit opt-in.
func catalogueSource(raw string) string {
	if strings.EqualFold(strings.TrimSpace(raw), "json") {
		return "json"
	}
	return "sanity"
}

// durationOrDefault keeps an unparsable TTL from disabling the cache by
// accident.
func durationOrDefault(value string, fallback time.Duration) time.Duration {
	parsed, err := time.ParseDuration(strings.TrimSpace(value))
	if err != nil {
		return fallback
	}
	return parsed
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
