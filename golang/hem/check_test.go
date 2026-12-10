package hem

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

func testLogger() *Logger { return NewLogger(LevelError) }

// fakeMetrics records staged metrics for assertions.
type fakeMetrics struct {
	mu     sync.Mutex
	staged map[string]float64
	stores int
}

func (f *fakeMetrics) Stage(name string, value float64) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.staged == nil {
		f.staged = map[string]float64{}
	}
	f.staged[name] = value
}

func (f *fakeMetrics) Store() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.stores++
}

func (f *fakeMetrics) get(name string) (float64, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	v, ok := f.staged[name]
	return v, ok
}

// captureStdout runs f while capturing everything written to stdout.
func captureStdout(t *testing.T, f func()) string {
	t.Helper()
	old := os.Stdout
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("pipe: %v", err)
	}
	os.Stdout = w
	f()
	w.Close()
	os.Stdout = old
	data, err := io.ReadAll(r)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	return string(data)
}

func hostOf(srv *httptest.Server) string {
	return strings.TrimPrefix(srv.URL, "http://")
}

func TestCheckInit(t *testing.T) {
	test := TestSpec{Path: "/", Secure: true, Verify: boolPtr(true)}
	check := NewCheck("test", test, nil, nil, testLogger())
	if check.URLTemplate != "https://{}/" {
		t.Errorf("url = %q, want %q", check.URLTemplate, "https://{}/")
	}
	if !check.Verify {
		t.Error("verify = false, want true")
	}
}

func TestCheckInvoke(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "hello")
	}))
	defer srv.Close()

	fm := &fakeMetrics{}
	check := NewCheck("test", TestSpec{Path: "/", Verify: boolPtr(true)}, fm, nil, testLogger())
	results := check.TestList([]interface{}{hostOf(srv)})
	if len(results) != 1 {
		t.Fatalf("got %d results, want 1", len(results))
	}
	if results[0].Status != 200 {
		t.Errorf("status = %d, want 200", results[0].Status)
	}
	if results[0].Elapsed <= 0 {
		t.Errorf("elapsed = %v, want > 0", results[0].Elapsed)
	}

	mn := sanitizeMetricName(hostOf(srv))
	for name, want := range map[string]float64{
		fmt.Sprintf("test.%s.result", mn):        200,
		fmt.Sprintf("test.%s.success.count", mn): 1,
		fmt.Sprintf("test.%s.failure.count", mn): 0,
		fmt.Sprintf("test.%s.size", mn):          5, // "hello"
	} {
		if got, ok := fm.get(name); !ok || got != want {
			t.Errorf("%s = %v (found=%v), want %v", name, got, ok, want)
		}
	}
	if _, ok := fm.get(fmt.Sprintf("test.%s.time", mn)); !ok {
		t.Errorf("time metric not staged")
	}
	if _, ok := fm.get(fmt.Sprintf("test.%s.roundtrip", mn)); !ok {
		t.Errorf("roundtrip metric not staged")
	}
}

func TestCheckDictList(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer srv.Close()

	check := NewCheck("test", TestSpec{Path: "/", Verify: boolPtr(true)}, nil, nil, testLogger())
	results := check.TestList([]interface{}{
		map[string]interface{}{"host": hostOf(srv), "name": "ones", "metric": "ones"},
	})
	if len(results) != 1 {
		t.Fatalf("got %d results, want 1", len(results))
	}
	if results[0].Status != 200 {
		t.Errorf("status = %d, want 200", results[0].Status)
	}
}

func TestCheckInBody(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "toast")
	}))
	defer srv.Close()

	fm := &fakeMetrics{}
	check := NewCheck("test", TestSpec{Path: "/", Verify: boolPtr(true), InBody: "test"}, fm, nil, testLogger())
	results := check.TestList([]interface{}{hostOf(srv)})
	if len(results) != 1 {
		t.Fatalf("got %d results, want 1", len(results))
	}
	if results[0].Status != 600 {
		t.Errorf("status = %d, want 600", results[0].Status)
	}
	mn := sanitizeMetricName(hostOf(srv))
	if got, _ := fm.get(fmt.Sprintf("test.%s.failure.count", mn)); got != 1 {
		t.Errorf("failure.count = %v, want 1", got)
	}
}

func TestCheckExpected(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "not found", http.StatusNotFound)
	}))
	defer srv.Close()

	expected := 404
	fm := &fakeMetrics{}
	check := NewCheck("test", TestSpec{Path: "/", Verify: boolPtr(true), Expected: &expected}, fm, nil, testLogger())
	results := check.TestList([]interface{}{hostOf(srv)})
	if results[0].Status != 404 {
		t.Errorf("status = %d, want 404", results[0].Status)
	}
	mn := sanitizeMetricName(hostOf(srv))
	if got, _ := fm.get(fmt.Sprintf("test.%s.success.count", mn)); got != 1 {
		t.Errorf("success.count = %v, want 1", got)
	}
}

func TestCheckRedirectNotFollowed(t *testing.T) {
	var requests int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		http.Redirect(w, r, "/elsewhere", http.StatusFound)
	}))
	defer srv.Close()

	check := NewCheck("test", TestSpec{Path: "/"}, nil, nil, testLogger())
	results := check.TestList([]interface{}{hostOf(srv)})
	if results[0].Status != 302 {
		t.Errorf("status = %d, want 302", results[0].Status)
	}
	if requests != 1 {
		t.Errorf("requests = %d, want 1 (redirects must not be followed)", requests)
	}
}

func TestCheckUserAgent(t *testing.T) {
	var userAgent string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		userAgent = r.Header.Get("User-Agent")
	}))
	defer srv.Close()

	Version = "test-version"
	defer func() { Version = "dev" }()
	check := NewCheck("test", TestSpec{Path: "/"}, nil, nil, testLogger())
	check.TestList([]interface{}{hostOf(srv)})
	// The Python implementation sends "Hem {}"+version with the
	// placeholder never substituted - replicated here.
	if want := "Hem {}" + Version; userAgent != want {
		t.Errorf("User-Agent = %q, want %q", userAgent, want)
	}
}

func TestCheckHeaders(t *testing.T) {
	var gotHost, gotTest string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotHost = r.Host
		gotTest = r.Header.Get("X-Test")
	}))
	defer srv.Close()

	check := NewCheck("test", TestSpec{Path: "/", Headers: map[string]interface{}{
		"host":   "example.com",
		"X-Test": "yes",
	}}, nil, nil, testLogger())
	results := check.TestList([]interface{}{hostOf(srv)})
	if results[0].Status != 200 {
		t.Errorf("status = %d, want 200", results[0].Status)
	}
	if gotHost != "example.com" {
		t.Errorf("Host = %q, want example.com", gotHost)
	}
	if gotTest != "yes" {
		t.Errorf("X-Test = %q, want yes", gotTest)
	}
}

func TestCheckNilHostSkipped(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer srv.Close()

	check := NewCheck("test", TestSpec{Path: "/"}, nil, nil, testLogger())
	results := check.TestList([]interface{}{nil, "", hostOf(srv)})
	if len(results) != 1 {
		t.Fatalf("got %d results, want 1", len(results))
	}
}

func TestCheckEnvSubstitution(t *testing.T) {
	var requests int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
	}))
	defer srv.Close()

	t.Setenv("HEM_TEST_HOST", hostOf(srv))
	check := NewCheck("test", TestSpec{Path: "/"}, nil, nil, testLogger())
	results := check.TestList([]interface{}{"{HEM_TEST_HOST}"})
	if len(results) != 1 || results[0].Status != 200 {
		t.Fatalf("results = %v, want one 200", results)
	}
	if requests != 1 {
		t.Errorf("requests = %d, want 1", requests)
	}
}

func TestCheckTimeout(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(500 * time.Millisecond)
	}))
	defer srv.Close()

	check := NewCheck("test", TestSpec{Path: "/", Timeout: 0.1}, nil, nil, testLogger())
	results := check.TestList([]interface{}{hostOf(srv)})
	if len(results) != 1 {
		t.Fatalf("got %d results, want 1", len(results))
	}
	if results[0].Status != 522 {
		t.Errorf("status = %d, want 522", results[0].Status)
	}
	if results[0].Elapsed != check.Timeout {
		t.Errorf("elapsed = %v, want %v", results[0].Elapsed, check.Timeout)
	}
}

func TestCheckConnectionError(t *testing.T) {
	// Find a port that nothing is listening on.
	ln, err := netListenLocal()
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	addr := ln.Addr().String()
	ln.Close()

	check := NewCheck("test", TestSpec{Path: "/"}, nil, nil, testLogger())
	results := check.TestList([]interface{}{addr})
	if len(results) != 1 {
		t.Fatalf("got %d results, want 1", len(results))
	}
	if results[0].Status != 444 {
		t.Errorf("status = %d, want 444", results[0].Status)
	}
}

func TestCheckSSLError(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer srv.Close()

	host := strings.TrimPrefix(srv.URL, "https://")
	check := NewCheck("test", TestSpec{Path: "/", Secure: true, Verify: boolPtr(true)}, nil, nil, testLogger())
	results := check.TestList([]interface{}{host})
	if len(results) != 1 {
		t.Fatalf("got %d results, want 1", len(results))
	}
	if results[0].Status != 526 {
		t.Errorf("status = %d, want 526", results[0].Status)
	}
}

func TestCheckMTLS(t *testing.T) {
	certFile := generateTestCertificate(t)
	test := TestSpec{Path: "/", Secure: true, Verify: boolPtr(true), Certificate: certFile}
	check := NewCheck("test", test, nil, nil, testLogger())
	transport, ok := check.client.Transport.(*http.Transport)
	if !ok {
		t.Fatalf("transport type = %T", check.client.Transport)
	}
	if len(transport.TLSClientConfig.Certificates) != 1 {
		t.Errorf("client certificates loaded = %d, want 1", len(transport.TLSClientConfig.Certificates))
	}
}

func makeJWT(exp int64) string {
	header := base64RawURL(`{"alg":"none"}`)
	payload := base64RawURL(fmt.Sprintf(`{"exp":%d}`, exp))
	return header + "." + payload + ".sig"
}

func TestCheckJWT(t *testing.T) {
	token := makeJWT(time.Now().Add(time.Hour).Unix())
	var jwtCalls, pageCalls int
	var gotAuth string

	mux := http.NewServeMux()
	mux.HandleFunc("/jwt", func(w http.ResponseWriter, r *http.Request) {
		jwtCalls++
		if r.Method != http.MethodPost {
			t.Errorf("jwt request method = %s, want POST", r.Method)
		}
		fmt.Fprintf(w, `{"jwt":%q}`, token)
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		pageCalls++
		gotAuth = r.Header.Get("Authorization")
		fmt.Fprint(w, "")
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	storage := NewHemStore()
	test := TestSpec{
		Path: "/",
		Auth: map[string]interface{}{
			"type":  "jwt",
			"url":   srv.URL + "/jwt",
			"field": "jwt",
		},
	}
	check := NewCheck("test", test, nil, storage, testLogger())
	results := check.TestList([]interface{}{hostOf(srv)})
	if len(results) != 1 {
		t.Fatalf("got %d results, want 1", len(results))
	}
	if results[0].Status != 200 {
		t.Errorf("status = %d, want 200", results[0].Status)
	}
	if jwtCalls != 1 {
		t.Errorf("jwt calls = %d, want 1", jwtCalls)
	}
	if pageCalls != 1 {
		t.Errorf("page calls = %d, want 1", pageCalls)
	}
	if want := "Bearer " + token; gotAuth != want {
		t.Errorf("Authorization = %q, want %q", gotAuth, want)
	}
	if got, _ := storage.Get("jwt").(string); got != token {
		t.Errorf("stored token = %q, want %q", got, token)
	}

	// A second run should reuse the still-valid token.
	results = check.TestList([]interface{}{hostOf(srv)})
	if results[0].Status != 200 {
		t.Errorf("status = %d, want 200", results[0].Status)
	}
	if jwtCalls != 1 {
		t.Errorf("jwt calls = %d, want 1 (token should be reused)", jwtCalls)
	}
}

func TestCheckJWTExpired(t *testing.T) {
	expired := makeJWT(time.Now().Add(-time.Hour).Unix())
	fresh := makeJWT(time.Now().Add(time.Hour).Unix())
	var jwtCalls int

	mux := http.NewServeMux()
	mux.HandleFunc("/jwt", func(w http.ResponseWriter, r *http.Request) {
		jwtCalls++
		fmt.Fprintf(w, `{"jwt":%q}`, fresh)
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	storage := NewHemStore()
	storage.Set("jwt", expired)
	test := TestSpec{
		Path: "/",
		Auth: map[string]interface{}{
			"type":  "jwt",
			"url":   srv.URL + "/jwt",
			"field": "jwt",
		},
	}
	check := NewCheck("test", test, nil, storage, testLogger())
	results := check.TestList([]interface{}{hostOf(srv)})
	if results[0].Status != 200 {
		t.Errorf("status = %d, want 200", results[0].Status)
	}
	if jwtCalls != 1 {
		t.Errorf("jwt calls = %d, want 1 (expired token must be refreshed)", jwtCalls)
	}
}

func TestCheckJWTNoToken(t *testing.T) {
	// With no token stored, a first run must fetch one.
	token := makeJWT(time.Now().Add(time.Hour).Unix())
	mux := http.NewServeMux()
	mux.HandleFunc("/jwt", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, `{"jwt":%q}`, token)
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	storage := NewHemStore()
	test := TestSpec{
		Path: "/",
		Auth: map[string]interface{}{
			"type":  "jwt",
			"url":   srv.URL + "/jwt",
			"field": "jwt",
		},
	}
	check := NewCheck("test", test, nil, storage, testLogger())
	if check.jwtValid(test.Auth) {
		t.Error("jwtValid with no token = true, want false")
	}
	results := check.TestList([]interface{}{hostOf(srv)})
	if results[0].Status != 200 {
		t.Errorf("status = %d, want 200", results[0].Status)
	}
}
