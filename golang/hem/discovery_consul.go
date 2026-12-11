package hem

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

// discoverConsulHosts returns hosts from the Consul catalog API over http.
func discoverConsulHosts(src map[string]interface{}, metrics Metrics, logger *Logger) ([]interface{}, error) {
	server := "127.0.0.1"
	if s, ok := src["server"].(string); ok && s != "" {
		server = s
	}
	service := "consul"
	if s, ok := src["name"].(string); ok && s != "" {
		service = s
	}
	port := 8500
	if p, ok := toInt(src["port"]); ok {
		port = p
	}

	start := time.Now()
	catalogURL := fmt.Sprintf("http://%s:%d/v1/catalog/service/%s", server, port, service)
	resp, err := http.Get(catalogURL) //nolint:gosec,noctx // URL is built from config
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	var catalog []struct {
		Address     string `json:"Address"`
		ServicePort int    `json:"ServicePort"`
	}
	if err := json.Unmarshal(body, &catalog); err != nil {
		return nil, err
	}
	results := []interface{}{}
	for _, node := range catalog {
		results = append(results, fmt.Sprintf("%s:%d", node.Address, node.ServicePort))
	}
	elapsed := time.Since(start)
	logger.Info("Lookup of %s took %v", service, elapsed)
	if metrics != nil {
		metrics.Stage(metricName("discovery_consul", service)+".time", elapsed.Seconds())
	}
	return results, nil
}
