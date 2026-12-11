package hem

import (
	"fmt"
	"net"
	"strings"
	"sync"
	"time"
)

// GraphiteMetrics buffers metrics and sends them to a graphite server
// over TCP using the plaintext protocol.
type GraphiteMetrics struct {
	config map[string]interface{}
	server string
	port   int
	prefix string

	mu    sync.Mutex
	cache []string

	logger *Logger
}

// NewGraphiteMetrics builds a graphite metrics driver.
func NewGraphiteMetrics(cfg map[string]interface{}, logger *Logger) *GraphiteMetrics {
	m := &GraphiteMetrics{
		config: cfg,
		server: "localhost",
		port:   2003,
		prefix: "hem",
		logger: logger,
	}
	if cfg != nil {
		if s, ok := cfg["server"].(string); ok && s != "" {
			m.server = s
		}
		if p, ok := toInt(cfg["port"]); ok {
			m.port = p
		}
		if p, ok := cfg["prefix"].(string); ok && p != "" {
			m.prefix = p
		}
	}
	return m
}

// Stage buffers a data point as "<prefix>.<name> <value> <timestamp>".
func (m *GraphiteMetrics) Stage(name string, value float64) {
	m.mu.Lock()
	defer m.mu.Unlock()
	message := fmt.Sprintf("%s.%s %v %d", m.prefix, name, value, time.Now().Unix())
	m.cache = append(m.cache, message)
	m.logger.Debug("storing %s", message)
}

// Store sends the buffered records to the graphite server and clears the
// buffer. On failure the buffer is retained, as in the Python driver.
func (m *GraphiteMetrics) Store() {
	m.mu.Lock()
	messages := make([]string, len(m.cache))
	copy(messages, m.cache)
	m.mu.Unlock()

	conn, err := net.DialTimeout("tcp", fmt.Sprintf("%s:%d", m.server, m.port), 30*time.Second)
	if err != nil {
		m.logger.Error("%v", err)
		return
	}
	defer conn.Close()
	m.logger.Info("Storing %d records", len(messages))
	m.logger.Debug("%s", strings.Join(messages, "\n"))
	payload := strings.Join(messages, "\n") + "\n"
	if _, err := conn.Write([]byte(payload)); err != nil {
		m.logger.Error("%v", err)
		return
	}
	// Clear out the records that were sent; anything staged
	// concurrently is kept for the next store.
	m.mu.Lock()
	if len(m.cache) >= len(messages) {
		m.cache = m.cache[len(messages):]
	} else {
		m.cache = nil
	}
	m.mu.Unlock()
}
