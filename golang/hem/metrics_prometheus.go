package hem

import (
	"errors"
	"fmt"
	"net"
	"net/http"
	"strings"
	"sync"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

// PrometheusMetrics exposes staged metrics on an http server, using
// gauges for "result" metrics and histograms for everything else.
type PrometheusMetrics struct {
	port int

	mu         sync.Mutex
	gauges     map[string]prometheus.Gauge
	histograms map[string]prometheus.Histogram

	logger *Logger
}

// NewPrometheusMetrics builds a prometheus metrics driver and starts the
// http server on the configured port (default 8000).
func NewPrometheusMetrics(cfg map[string]interface{}, logger *Logger) *PrometheusMetrics {
	m := &PrometheusMetrics{
		port:       8000,
		gauges:     map[string]prometheus.Gauge{},
		histograms: map[string]prometheus.Histogram{},
		logger:     logger,
	}
	if cfg != nil {
		if p, ok := toInt(cfg["port"]); ok {
			m.port = p
		}
	}
	handler := promhttp.Handler()
	mux := http.NewServeMux()
	mux.Handle("/metrics", handler)
	mux.Handle("/", handler)
	ln, err := net.Listen("tcp", fmt.Sprintf(":%d", m.port))
	if err != nil {
		logger.Error("Failed to start prometheus http server on port %d: %v", m.port, err)
		return m
	}
	if tcpAddr, ok := ln.Addr().(*net.TCPAddr); ok {
		m.port = tcpAddr.Port // supports port 0 for an ephemeral port
	}
	go func() {
		if err := http.Serve(ln, mux); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("prometheus http server stopped: %v", err)
		}
	}()
	return m
}

// Stage sets a gauge for metrics with "result" in the name, and observes
// a histogram for all other metrics.
func (m *PrometheusMetrics) Stage(name string, value float64) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if strings.Contains(name, "result") {
		g, ok := m.gauges[name]
		if !ok {
			g = prometheus.NewGauge(prometheus.GaugeOpts{
				Name: strings.ReplaceAll(name, ".", "_"),
				Help: name,
			})
			if err := prometheus.Register(g); err != nil {
				var are prometheus.AlreadyRegisteredError
				if errors.As(err, &are) {
					if existing, ok := are.ExistingCollector.(prometheus.Gauge); ok {
						g = existing
					} else {
						m.logger.Error("prometheus register: %v", err)
						return
					}
				} else {
					m.logger.Error("prometheus register: %v", err)
					return
				}
			}
			m.gauges[name] = g
		}
		g.Set(value)
	} else {
		h, ok := m.histograms[name]
		if !ok {
			h = prometheus.NewHistogram(prometheus.HistogramOpts{
				Name: strings.ReplaceAll(name, ".", "_"),
				Help: name,
			})
			if err := prometheus.Register(h); err != nil {
				var are prometheus.AlreadyRegisteredError
				if errors.As(err, &are) {
					if existing, ok := are.ExistingCollector.(prometheus.Histogram); ok {
						h = existing
					} else {
						m.logger.Error("prometheus register: %v", err)
						return
					}
				} else {
					m.logger.Error("prometheus register: %v", err)
					return
				}
			}
			m.histograms[name] = h
		}
		h.Observe(value)
	}
}

// Store is a no-op for prometheus, as in the Python driver.
func (m *PrometheusMetrics) Store() {}
