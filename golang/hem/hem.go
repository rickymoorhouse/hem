package hem

import (
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"
)

// Version is the hem version, reported in the User-Agent header and by the
// CLI --version option. It is overridable at build time via:
//
//	go build -ldflags "-X main.version=1.2.3"
var Version = "dev"

// Metrics is the interface implemented by the metrics drivers
// (console, graphite, kafka and prometheus), mirroring the Python
// hemApp.Metrics abstract base class.
type Metrics interface {
	// Stage gathers a data point for storing.
	Stage(name string, value float64)
	// Store saves the current buffer.
	Store()
}

// HemStore is a simple thread-safe key/value store, used to share values
// (such as JWT tokens) between checks.
type HemStore struct {
	mu   sync.Mutex
	data map[string]interface{}
}

// NewHemStore creates an empty store.
func NewHemStore() *HemStore {
	return &HemStore{data: map[string]interface{}{}}
}

// Set stores a value under key.
func (s *HemStore) Set(key string, value interface{}) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.data[key] = value
}

// Get returns the value stored under key, or nil.
func (s *HemStore) Get(key string) interface{} {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.data[key]
}

// InitialiseMetrics builds the metrics driver named by the "type" key of
// the metrics config (default: console).
func InitialiseMetrics(cfg map[string]interface{}, logger *Logger) Metrics {
	metricType := "console"
	if cfg != nil {
		if t, ok := cfg["type"].(string); ok && t != "" {
			metricType = t
		}
	}
	switch metricType {
	case "console":
		return NewConsoleMetrics(cfg)
	case "graphite":
		return NewGraphiteMetrics(cfg, logger)
	case "kafka":
		return NewKafkaMetrics(cfg, logger)
	case "prometheus":
		return NewPrometheusMetrics(cfg, logger)
	default:
		logger.Error("Metrics method %s not found", metricType)
		return NewConsoleMetrics(cfg)
	}
}

// DiscoverHosts runs the discovery driver named by the "type" key of src
// and returns the host list. On failure it logs the error and returns an
// empty list, matching the Python behaviour.
func DiscoverHosts(src map[string]interface{}, metrics Metrics, logger *Logger) []interface{} {
	discoveryType, _ := src["type"].(string)
	var hosts []interface{}
	var err error
	switch discoveryType {
	case "dns":
		hosts, err = discoverDNSHosts(src, metrics, logger)
	case "file":
		hosts, err = discoverFileHosts(src, metrics, logger)
	case "consul":
		hosts, err = discoverConsulHosts(src, metrics, logger)
	default:
		fmt.Printf("Discovery method %s not found\n", discoveryType)
		return []interface{}{}
	}
	if err != nil {
		logger.Error("%s discovery of failed with exception", discoveryType)
		logger.Error("%v", err)
		return []interface{}{}
	}
	return hosts
}

// RunTests runs every test in the config once and stores the metrics.
// Hosts are always tested concurrently (the Python -t/--threads option
// selected an identical threaded implementation, so it is a no-op here).
// It returns the duration of the run in seconds.
func RunTests(cfg *Config, metrics Metrics, storage *HemStore, logger *Logger) float64 {
	start := time.Now()
	logger.Info("Started tests at %v", start.Unix())

	// Iterate tests in a deterministic (alphabetical) order.
	names := make([]string, 0, len(cfg.Tests))
	for name := range cfg.Tests {
		names = append(names, name)
	}
	sort.Strings(names)

	for _, testName := range names {
		test := cfg.Tests[testName]

		// Host list can be an array in the config or from discovery.
		var hosts []interface{}
		if test.Hosts != nil {
			hosts = test.Hosts
		} else if test.Discovery != nil {
			// Local discovery section inherits defaults but
			// overrides them.
			discovery := make(map[string]interface{}, len(cfg.Discovery)+len(test.Discovery))
			for k, v := range cfg.Discovery {
				discovery[k] = v
			}
			for k, v := range test.Discovery {
				discovery[k] = v
			}
			hosts = DiscoverHosts(discovery, metrics, logger)
		}
		logger.Info("Testing %s across %d hosts", testName, len(hosts))
		logger.Debug("%v", test)
		check := NewCheck(testName, test, metrics, storage, logger)
		startTest := time.Now()
		results := check.TestList(hosts)
		logger.Debug("%v", results)
		elapsedTest := time.Since(startTest).Seconds()
		metrics.Stage(fmt.Sprintf("hem.elapsed.%s", testName), elapsedTest)
	}
	elapsed := time.Since(start).Seconds()
	metrics.Stage("hem.elapsed.loop", elapsed)
	metrics.Store()
	return elapsed
}

// paramHost extracts the host to substitute into the URL template from a
// host-list parameter: either the string itself, or the "host" key of an
// object parameter.
func paramHost(param interface{}) string {
	switch p := param.(type) {
	case string:
		return p
	case map[string]interface{}:
		if h, ok := p["host"].(string); ok {
			return h
		}
	}
	return fmt.Sprintf("%v", param)
}

// paramMetric extracts the metric name from a host-list parameter: either
// the string itself, or the "metric" key of an object parameter.
func paramMetric(param interface{}) string {
	switch p := param.(type) {
	case string:
		return p
	case map[string]interface{}:
		if m, ok := p["metric"].(string); ok {
			return m
		}
		return ""
	}
	return fmt.Sprintf("%v", param)
}

// paramTruthy mirrors Python truthiness for host-list parameters: nil,
// empty strings, empty maps and empty slices are skipped.
func paramTruthy(param interface{}) bool {
	switch p := param.(type) {
	case nil:
		return false
	case string:
		return p != ""
	case map[string]interface{}:
		return len(p) > 0
	case []interface{}:
		return len(p) > 0
	}
	return true
}

// sanitizeMetricName replaces dots with underscores, as the Python
// implementation does for host-derived metric name segments.
func sanitizeMetricName(s string) string {
	return strings.ReplaceAll(s, ".", "_")
}

// metricName builds a driver metric name prefix of the form
// "<driver>.<name with dots escaped>".
func metricName(driver, name string) string {
	return driver + "." + sanitizeMetricName(name)
}
