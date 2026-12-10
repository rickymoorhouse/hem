package hem

import (
	"net"
	"time"
)

// discoverDNSHosts returns hosts for the passed hostname, resolving A
// records like the Python dns.resolver based driver.
func discoverDNSHosts(src map[string]interface{}, metrics Metrics, logger *Logger) ([]interface{}, error) {
	name, _ := src["name"].(string)
	start := time.Now()
	results := []interface{}{}
	addrs, err := net.LookupIP(name)
	if err != nil {
		logger.Error("DNS name %s not found", name)
	} else {
		for _, addr := range addrs {
			if ip4 := addr.To4(); ip4 != nil {
				results = append(results, ip4.String())
			}
		}
	}
	elapsed := time.Since(start)
	logger.Info("Lookup of %s took %v", name, elapsed)
	if metrics != nil {
		metrics.Stage(metricName("discovery_dns", name)+".time", elapsed.Seconds())
	}
	return results, nil
}
