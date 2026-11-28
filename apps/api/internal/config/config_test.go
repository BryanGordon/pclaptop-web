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
}

func TestLoadReadsTheEnvironment(t *testing.T) {
	cfg := Load(envFrom(map[string]string{
		"PCL_API_ADDR":         "127.0.0.1:9000",
		"PCL_API_DATA_DIR":     "/srv/pclaptop/data",
		"PCL_API_CORS_ORIGINS": "http://localhost:4321, https://pclaptop.example, ",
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
