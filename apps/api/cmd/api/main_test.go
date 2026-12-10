package main

import (
	"os"
	"testing"
)

func TestLoadEnvFileReadsMissingVariablesWithoutOverridingProcess(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("PCL_TEST_FILE_VALUE", "from-process")
	t.Cleanup(func() {
		_ = os.Unsetenv("PCL_TEST_NEW_VALUE")
	})

	if err := os.WriteFile(
		".env",
		[]byte("PCL_TEST_FILE_VALUE=from-file\nPCL_TEST_NEW_VALUE=from-file\n"),
		0o600,
	); err != nil {
		t.Fatalf("writing .env: %v", err)
	}

	if err := loadEnvFile(); err != nil {
		t.Fatalf("loadEnvFile: %v", err)
	}

	if got := os.Getenv("PCL_TEST_FILE_VALUE"); got != "from-process" {
		t.Fatalf("process value must win, got %q", got)
	}
	if got := os.Getenv("PCL_TEST_NEW_VALUE"); got != "from-file" {
		t.Fatalf("missing variable must be loaded, got %q", got)
	}
}

func TestLoadEnvFileIgnoresMissingFile(t *testing.T) {
	t.Chdir(t.TempDir())

	if err := loadEnvFile(); err != nil {
		t.Fatalf("missing .env must not fail: %v", err)
	}
}
