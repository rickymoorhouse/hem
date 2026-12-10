package hem

import (
	"fmt"
	"os"
	"time"

	"gopkg.in/yaml.v3"
)

// discoverFileHosts returns hosts from a YAML (or JSON) file.
//
// The file may contain:
//   - a list of host strings
//   - a list of objects (with the "key" option selecting the host field)
//   - a map of objects (keyed by name)
//
// The optional "enabled_key" option filters entries whose field is true
// (entries missing the key are enabled by default).
func discoverFileHosts(src map[string]interface{}, metrics Metrics, logger *Logger) ([]interface{}, error) {
	name, _ := src["name"].(string)
	start := time.Now()
	results := []interface{}{}

	data, err := os.ReadFile(name)
	if err != nil {
		logger.Error("File not found")
	} else {
		var hosts interface{}
		if err := yaml.Unmarshal(data, &hosts); err != nil {
			return nil, err
		}

		key, hasKey := src["key"].(string)
		enabledKey, hasEnabledKey := src["enabled_key"].(string)

		hostsMap, hostsIsDict := hosts.(map[string]interface{})
		var items []interface{}
		if hostsIsDict {
			for k := range hostsMap {
				items = append(items, k)
			}
		} else if list, ok := hosts.([]interface{}); ok {
			items = list
		}

		for _, host := range items {
			var hostObject interface{}
			if s, isStr := host.(string); isStr && hostsIsDict {
				// if this is just the key then we need the object
				hostObject = hostsMap[s]
			} else {
				hostObject = host
			}
			// Note: the Python driver prints each host object; this
			// is replicated for compatibility.
			fmt.Printf("%v\n", hostObject)

			if !hasKey {
				results = append(results, host)
				continue
			}
			m, isMap := hostObject.(map[string]interface{})
			if !isMap {
				return nil, fmt.Errorf("cannot extract key %q from host entry %v", key, host)
			}
			if hasEnabledKey {
				v, present := m[enabledKey]
				enabled := true
				if present {
					b, isBool := v.(bool)
					enabled = isBool && b
				}
				if !enabled {
					continue
				}
			}
			results = append(results, m[key])
		}
	}
	elapsed := time.Since(start)
	logger.Info("Lookup from %s took %v", name, elapsed)
	if metrics != nil {
		metrics.Stage(metricName("discovery_file", name)+".time", elapsed.Seconds())
	}
	return results, nil
}
