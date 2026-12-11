package hem

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// authType returns the configured auth type ("" if unset).
func (c *Check) authType() string {
	if c.Auth == nil {
		return ""
	}
	t, _ := c.Auth["type"].(string)
	return t
}

// authKey returns the storage key for the auth token ("jwt" by default).
func (c *Check) authKey() string {
	if c.Auth == nil {
		return "jwt"
	}
	if k, ok := c.Auth["key"].(string); ok && k != "" {
		return k
	}
	return "jwt"
}

// getJWT fetches a JWT from the auth url and stores it.
func (c *Check) getJWT(auth map[string]interface{}) {
	authURL, _ := auth["url"].(string)
	var body io.Reader
	switch b := auth["body"].(type) {
	case string:
		body = strings.NewReader(b)
	case map[string]interface{}:
		form := url.Values{}
		for k, v := range b {
			form.Set(k, fmt.Sprintf("%v", v))
		}
		body = strings.NewReader(form.Encode())
	}
	req, err := http.NewRequest(http.MethodPost, authURL, body)
	if err != nil {
		c.logger.Error("JWT auth request failed: %v", err)
		return
	}
	if headers, ok := auth["headers"].(map[string]interface{}); ok {
		for k, v := range headers {
			req.Header.Set(k, fmt.Sprintf("%v", v))
		}
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		c.logger.Error("JWT auth request failed: %v", err)
		return
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	c.logger.Debug("%d", resp.StatusCode)
	c.logger.Debug("%s", string(data))
	var parsed map[string]interface{}
	if err := json.Unmarshal(data, &parsed); err != nil {
		c.logger.Error("JWT auth response was not valid JSON: %v", err)
		return
	}
	field, _ := auth["field"].(string)
	var token interface{}
	if parsed != nil {
		token = parsed[field]
	}
	c.Storage.Set(c.authKey(), token)
	if s, ok := token.(string); ok {
		c.logger.Debug("storing token: %s", s)
	}
}

// jwtValid reports whether the stored token is still valid. Like the
// Python implementation, the token signature is not verified - only the
// expiry time is checked.
func (c *Check) jwtValid(auth map[string]interface{}) bool {
	token, _ := c.Storage.Get(c.authKey()).(string)
	if token == "" {
		c.logger.Debug("No token - therefore not valid")
		return false
	}
	exp, ok := jwtExp(token)
	if !ok {
		return false
	}
	if time.Now().Unix() < exp {
		c.logger.Debug("token still valid")
		return true
	}
	c.logger.Debug("token has expired")
	return false
}

// jwtExp extracts the "exp" claim from a JWT without verifying it.
func jwtExp(token string) (int64, bool) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return 0, false
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		payload, err = base64.URLEncoding.DecodeString(parts[1])
		if err != nil {
			return 0, false
		}
	}
	var claims map[string]interface{}
	if err := json.Unmarshal(payload, &claims); err != nil {
		return 0, false
	}
	switch v := claims["exp"].(type) {
	case float64:
		return int64(v), true
	case string:
		f, err := strconv.ParseFloat(v, 64)
		if err != nil {
			return 0, false
		}
		return int64(f), true
	}
	return 0, false
}
