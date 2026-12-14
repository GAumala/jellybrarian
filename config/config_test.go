package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadWithoutAuthToken(t *testing.T) {
	t.Setenv("JELLYBRARIAN_AUTH_TOKEN", "")

	root := t.TempDir()
	sourceDir := filepath.Join(root, "source")
	if err := os.MkdirAll(sourceDir, 0755); err != nil {
		t.Fatalf("failed to create source dir: %v", err)
	}

	configPath := filepath.Join(root, "config.toml")
	body := `source = "` + filepath.ToSlash(sourceDir) + `"`
	if err := os.WriteFile(configPath, []byte(body), 0644); err != nil {
		t.Fatalf("failed to write config: %v", err)
	}

	cfg, err := Load(configPath)
	if err != nil {
		t.Fatalf("expected config to load without an auth token, got %v", err)
	}
	if cfg.AuthToken != "" {
		t.Fatalf("expected empty auth token, got %q", cfg.AuthToken)
	}
}

func TestLoadAuthToken(t *testing.T) {
	t.Setenv("JELLYBRARIAN_AUTH_TOKEN", "test-secret")

	root := t.TempDir()
	sourceDir := filepath.Join(root, "source")
	if err := os.MkdirAll(sourceDir, 0755); err != nil {
		t.Fatalf("failed to create source dir: %v", err)
	}

	configPath := filepath.Join(root, "config.toml")
	body := `source = "` + filepath.ToSlash(sourceDir) + `"`
	if err := os.WriteFile(configPath, []byte(body), 0644); err != nil {
		t.Fatalf("failed to write config: %v", err)
	}

	cfg, err := Load(configPath)
	if err != nil {
		t.Fatalf("expected config to load, got %v", err)
	}
	if cfg.AuthToken != "test-secret" {
		t.Fatalf("expected auth token to load, got %q", cfg.AuthToken)
	}
}
