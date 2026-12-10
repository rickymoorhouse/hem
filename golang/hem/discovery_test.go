package hem

import (
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestDiscoverFileHostsList(t *testing.T) {
	hosts := DiscoverHosts(map[string]interface{}{
		"type": "file",
		"name": "testdata/hosts.yaml",
	}, nil, testLogger())
	found := false
	for _, h := range hosts {
		if h == "hostone" {
			found = true
		}
	}
	if !found {
		t.Errorf("hosts = %v, want hostone", hosts)
	}
}

func TestDiscoverFileHostsNotFound(t *testing.T) {
	hosts := DiscoverHosts(map[string]interface{}{
		"type": "file",
		"name": "notfound.nonexistent",
	}, nil, testLogger())
	if len(hosts) != 0 {
		t.Errorf("hosts = %v, want empty", hosts)
	}
}

func TestDiscoverFileHostsKey(t *testing.T) {
	hosts := DiscoverHosts(map[string]interface{}{
		"type": "file",
		"name": "testdata/hosts_key.yaml",
		"key":  "hostname",
	}, nil, testLogger())
	found := false
	for _, h := range hosts {
		if h == "host1.example.com" {
			found = true
		}
	}
	if !found {
		t.Errorf("hosts = %v, want host1.example.com", hosts)
	}
}

func TestDiscoverFileHostsKeyEnabled(t *testing.T) {
	hosts := DiscoverHosts(map[string]interface{}{
		"type":        "file",
		"name":        "testdata/hosts_key.yaml",
		"enabled_key": "check",
		"key":         "hostname",
	}, nil, testLogger())
	joined := fmt.Sprintf("%v", hosts)
	if strings.Contains(joined, "host0.example.com") {
		t.Errorf("hosts = %v, want host0.example.com excluded", hosts)
	}
	for _, want := range []string{"host1.example.com", "host2.example.com"} {
		if !strings.Contains(joined, want) {
			t.Errorf("hosts = %v, want %s included", hosts, want)
		}
	}
}

func TestDiscoverFileHostsKeyedObjectsEnabled(t *testing.T) {
	hosts := DiscoverHosts(map[string]interface{}{
		"type":        "file",
		"name":        "testdata/hosts_keyed_objects.yaml",
		"enabled_key": "check",
		"key":         "hostname",
	}, nil, testLogger())
	joined := fmt.Sprintf("%v", hosts)
	if strings.Contains(joined, "host0.example.com") {
		t.Errorf("hosts = %v, want host0.example.com excluded", hosts)
	}
	for _, want := range []string{"host1.example.com", "host2.example.com"} {
		if !strings.Contains(joined, want) {
			t.Errorf("hosts = %v, want %s included", hosts, want)
		}
	}
}

func TestDiscoverFileHostsKeyOnStringList(t *testing.T) {
	// Extracting a key from a list of plain strings fails, as in the
	// Python driver (AttributeError), so no hosts are returned.
	hosts := DiscoverHosts(map[string]interface{}{
		"type": "file",
		"name": "testdata/hosts.yaml",
		"key":  "hostname",
	}, nil, testLogger())
	if len(hosts) != 0 {
		t.Errorf("hosts = %v, want empty", hosts)
	}
}

func TestDiscoverFileHostsMetrics(t *testing.T) {
	fm := &fakeMetrics{}
	DiscoverHosts(map[string]interface{}{
		"type": "file",
		"name": "testdata/hosts.yaml",
	}, fm, testLogger())
	if _, ok := fm.get("discovery_file.testdata/hosts_yaml.time"); !ok {
		t.Error("discovery_file time metric not staged")
	}
}

func TestDiscoverConsulHosts(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/catalog/service/testing" {
			http.NotFound(w, r)
			return
		}
		fmt.Fprint(w, `[
  {
    "ID": "40e4a748-2192-161a-0510-9bf59fe950b5",
    "Node": "foobar",
    "Address": "192.168.10.10",
    "Datacenter": "dc1",
    "TaggedAddresses": {
      "lan": "192.168.10.10",
      "wan": "10.0.10.10"
    },
    "NodeMeta": {
      "somekey": "somevalue"
    },
    "CreateIndex": 51,
    "ModifyIndex": 51,
    "ServiceAddress": "172.17.0.3",
    "ServiceEnableTagOverride": false,
    "ServiceID": "32a2a47f7992:nodea:5000",
    "ServiceName": "foobar",
    "ServicePort": 5000,
    "ServiceTags": [
      "tacos"
    ]
  }
]`)
	}))
	defer srv.Close()

	srvHost, srvPort, _ := net.SplitHostPort(hostOf(srv))
	hosts := DiscoverHosts(map[string]interface{}{
		"type":   "consul",
		"server": srvHost,
		"port":   srvPort,
		"name":   "testing",
	}, nil, testLogger())
	found := false
	for _, h := range hosts {
		if h == "192.168.10.10:5000" {
			found = true
		}
	}
	if !found {
		t.Errorf("hosts = %v, want 192.168.10.10:5000", hosts)
	}
}

func TestDiscoverConsulHostsDefaults(t *testing.T) {
	// With no server reachable the driver errors and no hosts are
	// returned (rather than crashing).
	hosts := DiscoverHosts(map[string]interface{}{
		"type": "consul",
		"name": "testing",
	}, nil, testLogger())
	if len(hosts) != 0 {
		t.Errorf("hosts = %v, want empty", hosts)
	}
}

func TestDiscoverDNSHosts(t *testing.T) {
	hosts := DiscoverHosts(map[string]interface{}{
		"type": "dns",
		"name": "localhost",
	}, nil, testLogger())
	found := false
	for _, h := range hosts {
		if h == "127.0.0.1" {
			found = true
		}
	}
	if !found {
		t.Errorf("hosts = %v, want 127.0.0.1", hosts)
	}
}

func TestDiscoverDNSHostsNotFound(t *testing.T) {
	hosts := DiscoverHosts(map[string]interface{}{
		"type": "dns",
		"name": "notfound.nonexistent",
	}, nil, testLogger())
	if len(hosts) != 0 {
		t.Errorf("hosts = %v, want empty", hosts)
	}
}
