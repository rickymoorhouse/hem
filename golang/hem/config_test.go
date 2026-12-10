package hem

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadConfig(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "hem.yaml")
	content := `
settings:
  frequency: 10
discovery:
  type: dns
metrics:
  type: graphite
  server: nonexistent.graphite
tests:
  homepage:
    path: /index.html
    secure: true
    hosts:
      - rickymoorhouse.uk
      - rickymoorhouse.co.uk
`
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}
	cfg, err := LoadConfig(path)
	if err != nil {
		t.Fatalf("LoadConfig: %v", err)
	}
	if cfg.Frequency() != 10 {
		t.Errorf("frequency = %v, want 10", cfg.Frequency())
	}
	if cfg.Discovery["type"] != "dns" {
		t.Errorf("discovery type = %v, want dns", cfg.Discovery["type"])
	}
	test, ok := cfg.Tests["homepage"]
	if !ok {
		t.Fatalf("tests[homepage] missing")
	}
	if test.Path != "/index.html" {
		t.Errorf("path = %q, want /index.html", test.Path)
	}
	if !test.Secure {
		t.Error("secure = false, want true")
	}
	if len(test.Hosts) != 2 {
		t.Errorf("hosts = %v, want 2 entries", test.Hosts)
	}
}

func TestLoadConfigDefaults(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "hem.yaml")
	if err := os.WriteFile(path, []byte("tests: {}\n"), 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}
	cfg, err := LoadConfig(path)
	if err != nil {
		t.Fatalf("LoadConfig: %v", err)
	}
	if cfg.Frequency() != 30 {
		t.Errorf("frequency = %v, want default 30", cfg.Frequency())
	}
}

func TestLoadConfigNotFound(t *testing.T) {
	if _, err := LoadConfig(filepath.Join(t.TempDir(), "missing.yaml")); err != ErrNoConfig {
		t.Errorf("err = %v, want ErrNoConfig", err)
	}
}

func TestConfigSearchPaths(t *testing.T) {
	t.Setenv("HEM_CONFIG", "")
	paths := ConfigSearchPaths("custom.yaml")
	want := []string{"custom.yaml", "/etc/hem.yaml"}
	if len(paths) != len(want) {
		t.Fatalf("paths = %v, want %v", paths, want)
	}
	for i := range want {
		if paths[i] != want[i] {
			t.Errorf("paths[%d] = %q, want %q", i, paths[i], want[i])
		}
	}

	// Default path when none is given.
	paths = ConfigSearchPaths("")
	if paths[0] != "hem.yaml" {
		t.Errorf("paths[0] = %q, want hem.yaml", paths[0])
	}

	// HEM_CONFIG takes priority.
	t.Setenv("HEM_CONFIG", "/env/hem.yaml")
	paths = ConfigSearchPaths("custom.yaml")
	if paths[0] != "/env/hem.yaml" {
		t.Errorf("paths[0] = %q, want /env/hem.yaml", paths[0])
	}
	if len(paths) != 3 {
		t.Errorf("paths = %v, want 3 entries", paths)
	}
}

func TestLoadConfigEnvPriority(t *testing.T) {
	dir := t.TempDir()
	envPath := filepath.Join(dir, "env.yaml")
	givenPath := filepath.Join(dir, "given.yaml")
	if err := os.WriteFile(envPath, []byte("settings:\n  frequency: 5\n"), 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}
	if err := os.WriteFile(givenPath, []byte("settings:\n  frequency: 99\n"), 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}
	t.Setenv("HEM_CONFIG", envPath)
	cfg, err := LoadConfig(givenPath)
	if err != nil {
		t.Fatalf("LoadConfig: %v", err)
	}
	if cfg.Frequency() != 5 {
		t.Errorf("frequency = %v, want 5 (from HEM_CONFIG)", cfg.Frequency())
	}
}
