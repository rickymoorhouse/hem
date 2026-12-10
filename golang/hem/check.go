package hem

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"sync"
	"time"
)

// Result holds the outcome of a single check invocation, mirroring the
// (status, elapsed) tuples produced by the Python implementation.
type Result struct {
	Status  int
	Elapsed time.Duration
}

// Check is a single named endpoint test.
type Check struct {
	Name        string
	URLTemplate string // e.g. "https://{}" + path
	Method      string
	Headers     map[string]string
	Expected    *int
	InBody      string
	Timeout     time.Duration
	Metrics     Metrics
	Storage     *HemStore
	Auth        map[string]interface{}
	Certificate string
	Verify      bool

	logger *Logger
	client *http.Client
}

// NewCheck builds a Check from a test config entry.
func NewCheck(name string, test TestSpec, metrics Metrics, storage *HemStore, logger *Logger) *Check {
	if logger == nil {
		logger = NewLogger(LevelWarn)
	}
	verify := true
	if test.Verify != nil {
		verify = *test.Verify
	}
	method := "get"
	if test.Method != "" {
		method = strings.ToLower(test.Method)
	}
	timeout := 10 * time.Second
	if test.Timeout > 0 {
		timeout = time.Duration(test.Timeout * float64(time.Second))
	}

	// Note: the Python implementation sends "Hem {}" + version as the
	// User-Agent (the {} placeholder is never substituted, since the
	// template is only applied to the URL). This is replicated here for
	// bug-compatibility.
	headers := map[string]string{"User-Agent": "Hem {}" + Version}
	for k, v := range test.Headers {
		headers[k] = fmt.Sprintf("%v", v)
	}

	scheme := "http"
	if test.Secure {
		scheme = "https"
	}

	c := &Check{
		Name:        name,
		URLTemplate: scheme + "://{}" + test.Path,
		Method:      method,
		Headers:     headers,
		Expected:    test.Expected,
		InBody:      test.InBody,
		Timeout:     timeout,
		Metrics:     metrics,
		Storage:     storage,
		Auth:        test.Auth,
		Verify:      verify,
		logger:      logger,
	}

	tlsConfig := &tls.Config{
		InsecureSkipVerify: !verify, //nolint:gosec // configurable via the "verify" test option
	}
	if test.Certificate != "" {
		logger.Info("Setting certificate to %s", test.Certificate)
		c.Certificate = test.Certificate
		// A single file containing both certificate and (unencrypted)
		// key, as accepted by the Python "requests" cert option.
		cert, err := tls.LoadX509KeyPair(test.Certificate, test.Certificate)
		if err != nil {
			logger.Error("Failed to load certificate %s: %v", test.Certificate, err)
		} else {
			tlsConfig.Certificates = []tls.Certificate{cert}
		}
	}

	c.client = &http.Client{
		Timeout: timeout,
		Transport: &http.Transport{
			TLSClientConfig: tlsConfig,
			Proxy:           http.ProxyFromEnvironment,
		},
		// allow_redirects=False in the Python implementation.
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	return c
}

// TestList runs the check against a list of host parameters, one
// goroutine per parameter, and returns the results.
func (c *Check) TestList(params []interface{}) []Result {
	var wg sync.WaitGroup
	var mu sync.Mutex
	results := make([]Result, 0, len(params))
	for _, raw := range params {
		param := raw
		if s, ok := param.(string); ok && strings.Contains(s, "{") {
			// Expand {VAR} references from the environment, like
			// Python's param.format(**os.environ).
			param = expandEnv(s)
		}
		if !paramTruthy(param) {
			continue
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			r := c.Test(param)
			mu.Lock()
			results = append(results, r)
			mu.Unlock()
		}()
	}
	wg.Wait()
	c.logger.Debug("%v", results)
	return results
}

var envVarRe = regexp.MustCompile(`\{([A-Za-z_][A-Za-z0-9_]*)\}`)

// expandEnv substitutes {VAR} placeholders with environment variables.
func expandEnv(s string) string {
	return envVarRe.ReplaceAllStringFunc(s, func(m string) string {
		return os.Getenv(m[1 : len(m)-1])
	})
}

// Test performs the core testing: it takes a parameter to test the check
// with and returns the status and elapsed time.
func (c *Check) Test(param interface{}) Result {
	var elapsed time.Duration
	var roundtrip time.Duration
	status := 0
	size := 0
	success := 0
	var body string

	headers := c.Headers
	if c.authType() == "jwt" {
		c.logger.Info("Using JWT, checking token")
		// If we're using JWT, then we need a token
		if !c.jwtValid(c.Auth) {
			c.logger.Info("JWT: token invalid")
			// If there is no token or it's expired, then get one
			c.getJWT(c.Auth)
		}
		token, _ := c.Storage.Get(c.authKey()).(string)
		// Note: as in the Python implementation, using JWT replaces
		// all headers with the Authorization header.
		headers = map[string]string{"Authorization": "Bearer " + token}
		c.logger.Info("%v", headers)
	}

	target := strings.Replace(c.URLTemplate, "{}", paramHost(param), 1)

	start := time.Now()
	req, err := http.NewRequest(strings.ToUpper(c.Method), target, nil)
	if err == nil {
		for k, v := range headers {
			// Python's requests library applies a "host" header to
			// the request host rather than the header block.
			if strings.EqualFold(k, "Host") {
				req.Host = v
				continue
			}
			req.Header.Set(k, v)
		}
		var resp *http.Response
		resp, err = c.client.Do(req)
		if err == nil {
			// Time to response headers, like requests' elapsed.
			elapsed = time.Since(start)
			bodyBytes, readErr := io.ReadAll(resp.Body)
			resp.Body.Close()
			body = string(bodyBytes)
			size = len(bodyBytes)
			roundtrip = time.Since(start)
			status = resp.StatusCode
			c.logger.Debug("Response text: %s", body)
			if readErr != nil {
				c.logger.Debug("%v", readErr)
			}
			if resp.StatusCode >= 400 {
				c.reportFailure(param, body)
			}
		}
	}
	if err != nil {
		roundtrip = time.Since(start)
		c.logger.Debug("%v", err)
		c.reportFailure(param, err.Error())
		switch classifyError(err) {
		case 526: // SSL error
			status = 526
		case 522: // connect/read timeout
			status = 522
			elapsed = c.Timeout
		default: // connection error
			status = 444
		}
	}

	if c.Expected != nil {
		c.logger.Debug("Testing status of %d against %d", status, *c.Expected)
		if status == *c.Expected {
			success = 1
		}
	} else if status == http.StatusOK {
		success = 1
	}

	if success == 1 && c.InBody != "" {
		c.logger.Debug("Entering if in body")
		c.logger.Debug("Testing body for %s in %s", c.InBody, body)
		if strings.Contains(body, c.InBody) {
			success = 1
		} else {
			success = 0
			status = 600
		}
	}

	if c.Metrics != nil {
		mn := sanitizeMetricName(paramMetric(param))
		c.Metrics.Stage(fmt.Sprintf("%s.%s.result", c.Name, mn), float64(status))
		c.Metrics.Stage(fmt.Sprintf("%s.%s.success.count", c.Name, mn), float64(success))
		failure := 1.0
		if success == 1 {
			failure = 0
		}
		c.Metrics.Stage(fmt.Sprintf("%s.%s.failure.count", c.Name, mn), failure)
		c.Metrics.Stage(fmt.Sprintf("%s.%s.time", c.Name, mn), elapsed.Seconds())
		c.Metrics.Stage(fmt.Sprintf("%s.%s.roundtrip", c.Name, mn), roundtrip.Seconds())
		c.Metrics.Stage(fmt.Sprintf("%s.%s.size", c.Name, mn), float64(size))
	}

	return Result{Status: status, Elapsed: elapsed}
}

// reportFailure displays errors, in red like click.style(fg='red').
func (c *Check) reportFailure(param interface{}, message string) {
	firstLine := message
	if i := strings.IndexByte(message, '\n'); i >= 0 {
		firstLine = message[:i]
	}
	fmt.Printf("\x1b[31m%v Failed with %s\x1b[0m\n", param, firstLine)
}

// classifyError maps a transport error to the synthetic status codes used
// by hem: 526 for SSL errors, 522 for timeouts and 444 for other
// connection errors.
func classifyError(err error) int {
	if isTimeoutErr(err) {
		return 522
	}
	if isTLSErr(err) {
		return 526
	}
	return 444
}

func isTimeoutErr(err error) bool {
	if errors.Is(err, context.DeadlineExceeded) {
		return true
	}
	var ne net.Error
	if errors.As(err, &ne) && ne.Timeout() {
		return true
	}
	return false
}

func isTLSErr(err error) bool {
	var certErr *tls.CertificateVerificationError
	if errors.As(err, &certErr) {
		return true
	}
	var unknownAuthorityErr x509.UnknownAuthorityError
	if errors.As(err, &unknownAuthorityErr) {
		return true
	}
	var hostnameErr x509.HostnameError
	if errors.As(err, &hostnameErr) {
		return true
	}
	var recordErr tls.RecordHeaderError
	if errors.As(err, &recordErr) {
		return true
	}
	var alertErr tls.AlertError
	if errors.As(err, &alertErr) {
		return true
	}
	if ue, ok := err.(*url.Error); ok {
		s := ue.Err.Error()
		if strings.Contains(s, "tls:") || strings.Contains(s, "x509:") {
			return true
		}
	}
	return false
}
