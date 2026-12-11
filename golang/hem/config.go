package hem

import (
	"errors"
	"fmt"
	"os"
	"strconv"

	"gopkg.in/yaml.v3"
)

// ErrNoConfig is returned by LoadConfig when no config file could be found
// in any of the search paths. The CLI turns this into the "No config found
// in ..." message and exit code 2, matching the Python implementation.
var ErrNoConfig = errors.New("no config found")

// TestSpec is a single entry of the "tests" section of the config.
type TestSpec struct {
	Path        string                 `yaml:"path"`
	Secure      bool                   `yaml:"secure"`
	Verify      *bool                  `yaml:"verify"`
	Method      string                 `yaml:"method"`
	Timeout     float64                `yaml:"timeout"` // seconds
	Expected    *int                   `yaml:"expected"`
	InBody      string                 `yaml:"in_body"`
	Certificate string                 `yaml:"certificate"`
	Headers     map[string]interface{} `yaml:"headers"`
	Auth        map[string]interface{} `yaml:"auth"`
	Hosts       []interface{}          `yaml:"hosts"`
	Discovery   map[string]interface{} `yaml:"discovery"`
}

// Config is the top level hem.yaml structure.
type Config struct {
	Settings  map[string]interface{} `yaml:"settings"`
	Metrics   map[string]interface{} `yaml:"metrics"`
	Discovery map[string]interface{} `yaml:"discovery"`
	Tests     map[string]TestSpec    `yaml:"tests"`
}

// Frequency returns the configured run frequency in seconds (default 30).
func (c *Config) Frequency() float64 {
	if c.Settings != nil {
		if f, ok := toFloat(c.Settings["frequency"]); ok {
			return f
		}
	}
	return 30
}

// ConfigSearchPaths returns the list of paths searched for a config file,
// in priority order: $HEM_CONFIG, the given path (default hem.yaml) and
// /etc/hem.yaml.
func ConfigSearchPaths(path string) []string {
	if path == "" {
		path = "hem.yaml"
	}
	pathList := []string{path, "/etc/hem.yaml"}
	if envPath := os.Getenv("HEM_CONFIG"); envPath != "" {
		pathList = append([]string{envPath}, pathList...)
	}
	return pathList
}

// LoadConfig finds and parses the config file. If no file is found it
// returns ErrNoConfig.
func LoadConfig(path string) (*Config, error) {
	for _, p := range ConfigSearchPaths(path) {
		data, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		var cfg Config
		if err := yaml.Unmarshal(data, &cfg); err != nil {
			return nil, fmt.Errorf("failed to parse config %s: %w", p, err)
		}
		return &cfg, nil
	}
	return nil, ErrNoConfig
}

// boolPtr returns a pointer to b, for literal *bool values.
func boolPtr(b bool) *bool { return &b }

// toFloat converts common numeric types (as produced by YAML decoding)
// to a float64.
func toFloat(v interface{}) (float64, bool) {
	switch n := v.(type) {
	case int:
		return float64(n), true
	case int32:
		return float64(n), true
	case int64:
		return float64(n), true
	case float32:
		return float64(n), true
	case float64:
		return n, true
	case string:
		f, err := strconv.ParseFloat(n, 64)
		if err != nil {
			return 0, false
		}
		return f, true
	}
	return 0, false
}

// toInt converts common numeric types (as produced by YAML decoding)
// to an int.
func toInt(v interface{}) (int, bool) {
	if f, ok := toFloat(v); ok {
		return int(f), true
	}
	return 0, false
}
