package hem

import (
	"context"
	"fmt"
	"time"

	"github.com/segmentio/kafka-go"
)

// KafkaMetrics produces each metric directly to the "hem" kafka topic.
type KafkaMetrics struct {
	config map[string]interface{}
	server string
	port   int
	writer *kafka.Writer

	logger *Logger
}

// NewKafkaMetrics builds a kafka metrics driver.
func NewKafkaMetrics(cfg map[string]interface{}, logger *Logger) *KafkaMetrics {
	m := &KafkaMetrics{
		config: cfg,
		server: "localhost",
		port:   9092,
		logger: logger,
	}
	if cfg != nil {
		if s, ok := cfg["server"].(string); ok && s != "" {
			m.server = s
		}
		if p, ok := toInt(cfg["port"]); ok {
			m.port = p
		}
	}
	m.writer = &kafka.Writer{
		Addr:  kafka.TCP(fmt.Sprintf("%s:%d", m.server, m.port)),
		Topic: "hem",
	}
	return m
}

// Stage produces a "<name> <value> <timestamp>" message to the topic.
func (m *KafkaMetrics) Stage(name string, value float64) {
	message := fmt.Sprintf("%s %v %d", name, value, time.Now().Unix())
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := m.writer.WriteMessages(ctx, kafka.Message{Value: []byte(message)}); err != nil {
		m.logger.Error("kafka produce failed: %v", err)
	}
}

// Store is not implemented, as in the Python driver.
func (m *KafkaMetrics) Store() {
	m.logger.Debug("Not implemented")
}
