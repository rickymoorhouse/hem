package hem

import (
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestConsoleMetricsStage(t *testing.T) {
	m := NewConsoleMetrics(nil)
	out := captureStdout(t, func() {
		m.Stage("hello", 1)
	})
	if !strings.Contains(out, "Stage: hello => 1") {
		t.Errorf("output = %q, want staged metric", out)
	}
}

func TestConsoleMetricsStore(t *testing.T) {
	m := NewConsoleMetrics(nil)
	out := captureStdout(t, func() {
		m.Store()
	})
	if !strings.Contains(out, "store") {
		t.Errorf("output = %q, want store marker", out)
	}
}

func TestGraphiteMetricsStage(t *testing.T) {
	m := NewGraphiteMetrics(nil, testLogger())
	length := len(m.cache)
	m.Stage("hello", 1)
	if len(m.cache) != length+1 {
		t.Fatalf("cache length = %d, want %d", len(m.cache), length+1)
	}
	if !strings.Contains(m.cache[length], "hem.hello") {
		t.Errorf("cache entry = %q, want hem.hello prefix", m.cache[length])
	}
}

func TestGraphiteMetricsPrefix(t *testing.T) {
	m := NewGraphiteMetrics(map[string]interface{}{"prefix": "nothem"}, testLogger())
	if m.prefix != "nothem" {
		t.Errorf("prefix = %q, want nothem", m.prefix)
	}
	m.Stage("hello", 1)
	if !strings.Contains(m.cache[len(m.cache)-1], "nothem.") {
		t.Errorf("cache entry = %q, want nothem. prefix", m.cache[len(m.cache)-1])
	}
}

func TestGraphiteMetricsStore(t *testing.T) {
	ln, err := netListenLocal()
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer ln.Close()
	port := ln.Addr().(*net.TCPAddr).Port

	received := make(chan string, 1)
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		data, _ := io.ReadAll(conn)
		conn.Close()
		received <- string(data)
	}()

	m := NewGraphiteMetrics(map[string]interface{}{"server": "127.0.0.1", "port": port}, testLogger())
	m.Stage("hello", 1)
	m.Stage("world", 200)
	m.Store()

	select {
	case data := <-received:
		lines := strings.Split(strings.TrimSpace(data), "\n")
		if len(lines) != 2 {
			t.Fatalf("received %q, want 2 lines", data)
		}
		if !strings.HasPrefix(lines[0], "hem.hello 1 ") {
			t.Errorf("line 0 = %q, want hem.hello 1 <ts>", lines[0])
		}
		if !strings.HasPrefix(lines[1], "hem.world 200 ") {
			t.Errorf("line 1 = %q, want hem.world 200 <ts>", lines[1])
		}
	case <-time.After(2 * time.Second):
		t.Fatal("graphite store did not receive any data")
	}
	if len(m.cache) != 0 {
		t.Errorf("cache = %v, want cleared after store", m.cache)
	}
}

func TestGraphiteMetricsStoreFailure(t *testing.T) {
	// Nothing listening: store fails but the cache is retained.
	ln, err := netListenLocal()
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	ln.Close()

	m := NewGraphiteMetrics(map[string]interface{}{"server": "127.0.0.1", "port": port}, testLogger())
	m.Stage("hello", 1)
	m.Store()
	if len(m.cache) != 1 {
		t.Errorf("cache = %v, want retained after failed store", m.cache)
	}
}

func TestKafkaMetricsConfig(t *testing.T) {
	m := NewKafkaMetrics(map[string]interface{}{"server": "broker.example", "port": 9093}, testLogger())
	if m.server != "broker.example" {
		t.Errorf("server = %q, want broker.example", m.server)
	}
	if m.port != 9093 {
		t.Errorf("port = %d, want 9093", m.port)
	}
}

func TestPrometheusMetrics(t *testing.T) {
	m := NewPrometheusMetrics(map[string]interface{}{"port": 0}, testLogger())
	m.Stage("hello", 1)         // histogram
	m.Stage("some.result", 200) // gauge
	m.Stage("some.result", 522) // gauge update

	base := fmt.Sprintf("http://localhost:%d", m.port)
	for _, path := range []string{"/", "/metrics"} {
		resp, err := http.Get(base + path)
		if err != nil {
			t.Fatalf("GET %s: %v", path, err)
		}
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		text := string(body)
		if !strings.Contains(text, "hello") {
			t.Errorf("GET %s body missing hello histogram:\n%s", path, text)
		}
		if !strings.Contains(text, "some_result 522") {
			t.Errorf("GET %s body missing some_result gauge:\n%s", path, text)
		}
	}
}
