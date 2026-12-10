package hem

import "fmt"

// ConsoleMetrics prints staged metrics to the console.
type ConsoleMetrics struct{}

// NewConsoleMetrics builds a console metrics driver.
func NewConsoleMetrics(cfg map[string]interface{}) *ConsoleMetrics {
	return &ConsoleMetrics{}
}

// Stage prints the data point.
func (m *ConsoleMetrics) Stage(name string, value float64) {
	fmt.Printf("Stage: %s => %v\n", name, value)
}

// Store prints a store marker.
func (m *ConsoleMetrics) Store() {
	fmt.Println("  store")
}
