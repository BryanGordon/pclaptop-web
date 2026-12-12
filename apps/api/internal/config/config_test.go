package config

import "testing"

func envFrom(values map[string]string) func(string) string {
	return func(key string) string { return values[key] }
}

func TestLoadDefaults(t *testing.T) {
	cfg := Load(envFrom(nil))
	if cfg.Addr != ":8080" {
		t.Fatalf("unexpected addr %q", cfg.Addr)
	}
	if cfg.DataDir != "./data" {
		t.Fatalf("unexpected data dir %q", cfg.DataDir)
	}
	if len(cfg.CORSOrigins) != 1 || cfg.CORSOrigins[0] != "http://localhost:4321" {
		t.Fatalf("unexpected origins %v", cfg.CORSOrigins)
	}
	if cfg.SupabaseURL != "" || cfg.SupabaseAnonKey != "" || cfg.SupabaseJWTSecret != "" {
		t.Fatalf("Supabase must be disabled by default, got %+v", cfg)
	}
	if cfg.SupabaseJWTAudience != "authenticated" {
		t.Fatalf("unexpected JWT audience %q", cfg.SupabaseJWTAudience)
	}
	if cfg.AuthCookieName != "pcl_session" {
		t.Fatalf("unexpected cookie name %q", cfg.AuthCookieName)
	}
	if cfg.AuthCookieSecure {
		t.Fatal("the auth cookie must not be Secure by default")
	}
}

func TestLoadReadsTheEnvironment(t *testing.T) {
	cfg := Load(envFrom(map[string]string{
		"PCL_API_ADDR":            "127.0.0.1:9000",
		"PCL_API_DATA_DIR":        "/srv/pclaptop/data",
		"PCL_API_CORS_ORIGINS":    "http://localhost:4321, https://pclaptop.example, ",
		"PCL_SUPABASE_URL":        "https://project.supabase.co",
		"PCL_SUPABASE_ANON_KEY":   "anon-key",
		"PCL_SUPABASE_JWT_SECRET": "jwt-secret",
		"PCL_SUPABASE_JWT_AUD":    "authenticated",
		"PCL_AUTH_COOKIE_NAME":    "session",
		"PCL_AUTH_COOKIE_SECURE":  "true",
	}))
	if cfg.Addr != "127.0.0.1:9000" {
		t.Fatalf("unexpected addr %q", cfg.Addr)
	}
	if cfg.DataDir != "/srv/pclaptop/data" {
		t.Fatalf("unexpected data dir %q", cfg.DataDir)
	}
	if len(cfg.CORSOrigins) != 3 {
		t.Fatalf("expected the three raw entries, got %v", cfg.CORSOrigins)
	}
	if cfg.CORSOrigins[1] != " https://pclaptop.example" {
		t.Fatalf("splitOrigins must not normalize entries: %v", cfg.CORSOrigins)
	}
	if cfg.SupabaseURL != "https://project.supabase.co" || cfg.SupabaseAnonKey != "anon-key" {
		t.Fatalf("unexpected Supabase config %+v", cfg)
	}
	if cfg.SupabaseJWTSecret != "jwt-secret" || cfg.SupabaseJWTAudience != "authenticated" {
		t.Fatalf("unexpected JWT config %+v", cfg)
	}
	if cfg.AuthCookieName != "session" || !cfg.AuthCookieSecure {
		t.Fatalf("unexpected cookie config %+v", cfg)
	}
}

func TestLoadTreatsAnInvalidCookieSecureAsFalse(t *testing.T) {
	cfg := Load(envFrom(map[string]string{
		"PCL_AUTH_COOKIE_SECURE": "yes please",
	}))
	if cfg.AuthCookieSecure {
		t.Fatal("an invalid boolean must not enable Secure")
	}
}

func TestLoadUsesPortWhenNoListenAddressIsSet(t *testing.T) {
	cfg := Load(envFrom(map[string]string{"PORT": "10000"}))
	if cfg.Addr != ":10000" {
		t.Fatalf("unexpected addr %q", cfg.Addr)
	}
}

func TestLoadPrefersTheListenAddressOverPort(t *testing.T) {
	cfg := Load(envFrom(map[string]string{
		"PCL_API_ADDR": "127.0.0.1:9000",
		"PORT":         "10000",
	}))
	if cfg.Addr != "127.0.0.1:9000" {
		t.Fatalf("unexpected addr %q", cfg.Addr)
	}
}

func TestLoadFallsBackToPortWhenTheListenAddressIsBlank(t *testing.T) {
	cfg := Load(envFrom(map[string]string{
		"PCL_API_ADDR": "   ",
		"PORT":         "10000",
	}))
	if cfg.Addr != ":10000" {
		t.Fatalf("unexpected addr %q", cfg.Addr)
	}
}

func TestLoadIgnoresBlankValues(t *testing.T) {
	cfg := Load(envFrom(map[string]string{
		"PCL_API_ADDR":     "   ",
		"PCL_API_DATA_DIR": "",
	}))
	if cfg.Addr != ":8080" || cfg.DataDir != "./data" {
		t.Fatalf("blank values should fall back to defaults, got %+v", cfg)
	}
}
