package hem

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestInitialiseMetrics(t *testing.T) {
	cases := []struct {
		cfg   map[string]interface{}
		types []string
	}{
		{map[string]interface{}{"type": "console"}, []string{"*hem.ConsoleMetrics"}},
		{map[string]interface{}{"type": "graphite"}, []string{"*hem.GraphiteMetrics"}},
		{map[string]interface{}{"type": "kafka"}, []string{"*hem.KafkaMetrics"}},
		{map[string]interface{}{"type": "prometheus", "port": 0}, []string{"*hem.PrometheusMetrics"}},
		{nil, []string{"*hem.ConsoleMetrics"}},
		{map[string]interface{}{"type": "unknown"}, []string{"*hem.ConsoleMetrics"}},
	}
	for _, tc := range cases {
		m := InitialiseMetrics(tc.cfg, testLogger())
		if got := fmt.Sprintf("%T", m); got != tc.types[0] {
			t.Errorf("InitialiseMetrics(%v) = %s, want %s", tc.cfg, got, tc.types[0])
		}
	}
}

func TestDiscoverHostsUnknownType(t *testing.T) {
	out := captureStdout(t, func() {
		hosts := DiscoverHosts(map[string]interface{}{"type": "nosuch"}, nil, testLogger())
		if len(hosts) != 0 {
			t.Errorf("hosts = %v, want empty", hosts)
		}
	})
	if !strings.Contains(out, "Discovery method nosuch not found") {
		t.Errorf("output = %q, want discovery method message", out)
	}
}

func TestRunTests(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "ok")
	}))
	defer srv.Close()

	cfg := &Config{
		Tests: map[string]TestSpec{
			"homepage": {Path: "/", Hosts: []interface{}{hostOf(srv)}},
		},
	}
	fm := &fakeMetrics{}
	storage := NewHemStore()
	duration := RunTests(cfg, fm, storage, testLogger())
	if duration < 0 {
		t.Errorf("duration = %v, want >= 0", duration)
	}
	mn := sanitizeMetricName(hostOf(srv))
	if got, ok := fm.get(fmt.Sprintf("homepage.%s.result", mn)); !ok || got != 200 {
		t.Errorf("result metric = %v (found=%v), want 200", got, ok)
	}
	if _, ok := fm.get("hem.elapsed.homepage"); !ok {
		t.Error("hem.elapsed.homepage not staged")
	}
	if _, ok := fm.get("hem.elapsed.loop"); !ok {
		t.Error("hem.elapsed.loop not staged")
	}
	if fm.stores != 1 {
		t.Errorf("stores = %d, want 1", fm.stores)
	}
}

func TestRunTestsDiscoveryMerge(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer srv.Close()

	// Write a hosts file for discovery to use, pointing at the test server.
	dir := t.TempDir()
	hostsPath := dir + "/discovered.yaml"
	writeFile(t, hostsPath, fmt.Sprintf("- %s\n", hostOf(srv)))
	otherPath := dir + "/other.yaml"
	writeFile(t, otherPath, "- otherhost\n")

	cfg := &Config{
		// Top level discovery sets the type; the test overrides the name.
		Discovery: map[string]interface{}{"type": "file", "name": otherPath},
		Tests: map[string]TestSpec{
			"discovered": {
				Path:      "/",
				Discovery: map[string]interface{}{"name": hostsPath},
			},
		},
	}
	fm := &fakeMetrics{}
	RunTests(cfg, fm, NewHemStore(), testLogger())
	mn := sanitizeMetricName(hostOf(srv))
	if got, ok := fm.get(fmt.Sprintf("discovered.%s.result", mn)); !ok || got != 200 {
		t.Errorf("discovered.%s.result = %v (found=%v), want 200", mn, got, ok)
	}
	// The other file must not have been used (name was overridden).
	if _, ok := fm.get("discovered.otherhost.result"); ok {
		t.Error("discovery merge did not override the name")
	}
}

func TestRunTestsNoHosts(t *testing.T) {
	cfg := &Config{
		Tests: map[string]TestSpec{
			"nohost": {Path: "/"},
		},
	}
	fm := &fakeMetrics{}
	RunTests(cfg, fm, NewHemStore(), testLogger())
	if _, ok := fm.get("hem.elapsed.nohost"); !ok {
		t.Error("hem.elapsed.nohost not staged")
	}
}

func TestHemStore(t *testing.T) {
	s := NewHemStore()
	if s.Get("missing") != nil {
		t.Error("Get on empty store should return nil")
	}
	s.Set("key", "value")
	if s.Get("key") != "value" {
		t.Errorf("Get = %v, want value", s.Get("key"))
	}
	s.Set("key", "other")
	if s.Get("key") != "other" {
		t.Errorf("Get = %v, want other", s.Get("key"))
	}
}
