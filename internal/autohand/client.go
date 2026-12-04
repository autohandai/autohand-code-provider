// Package autohand implements the account-scoped HTTP API used by the provider.
package autohand

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// Client pins every request to a single account. SkillWrites serializes local
// snapshot-and-mutate operations because the library revision is account-wide.
type Client struct {
	AccountID   string
	SkillWrites sync.Mutex
	origin      string
	key         string
	http        *http.Client
}

// NewClient accepts an HTTPS origin or a loopback HTTP origin for local development.
func NewClient(endpoint, key, accountID string) (*Client, error) {
	u, err := url.Parse(endpoint)
	if err != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || (u.Path != "" && u.Path != "/") {
		return nil, errors.New("endpoint must be an absolute HTTP(S) origin without a path, credentials, query, or fragment")
	}
	ip := net.ParseIP(u.Hostname())
	loopback := strings.EqualFold(u.Hostname(), "localhost") || ip != nil && ip.IsLoopback()
	if u.Scheme != "https" && !(u.Scheme == "http" && loopback) {
		return nil, errors.New("endpoint requires HTTPS except on loopback")
	}
	if strings.TrimSpace(key) == "" || strings.TrimSpace(accountID) == "" || strings.ContainsAny(accountID, "/\r\n") || strings.HasPrefix(accountID, "personal:") {
		return nil, errors.New("supply an API key and a concrete account ID")
	}
	return &Client{AccountID: accountID, key: key, origin: strings.TrimSuffix(u.String(), "/"), http: &http.Client{
		Timeout:       30 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}, nil
}

type statusError struct {
	method string
	code   int
}

func (e *statusError) Error() string {
	var advice string
	switch e.code {
	case 401:
		advice = " Check the account API key."
	case 403:
		advice = " Check the account ID and the key owner's permissions."
	case 409:
		advice = " Refresh and review the plan. If a create already succeeded, import its ID."
	case 413:
		advice = " The account library or request exceeds the service limit."
	case 429:
		advice = " Wait before planning again."
	}
	return fmt.Sprintf("Autohand rejected %s with HTTP %d.%s", e.method, e.code, advice)
}

// IsStatus identifies an HTTP response without exposing its body.
func IsStatus(err error, code int) bool {
	var e *statusError
	return errors.As(err, &e) && e.code == code
}

// Do sends a request exactly once and requires a successful Autohand JSON envelope.
// Diagnostics exclude raw request and response bodies, which may contain private text.
func (c *Client) Do(ctx context.Context, method, path string, input, output any) error {
	var body io.Reader
	if input != nil {
		encoded, err := json.Marshal(input)
		if err != nil {
			return fmt.Errorf("encode %s request: %w", method, err)
		}
		body = bytes.NewReader(encoded)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.origin+path, body)
	if err != nil {
		return fmt.Errorf("build request: %w", err)
	}
	req.Header.Set("X-API-Key", c.key)
	req.Header.Set("X-Autohand-Account-Id", c.AccountID)
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("send %s request: %w", method, err)
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return &statusError{method: method, code: res.StatusCode}
	}
	// The library is capped at four million instruction characters. Allow for
	// escaped JSON and device acknowledgements without accepting unlimited input.
	const limit = 48 << 20
	data, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if err != nil {
		return fmt.Errorf("read %s response: %w", method, err)
	}
	if len(data) > limit {
		return errors.New("Autohand response exceeded the 48 MiB response limit")
	}
	var env struct {
		Success bool `json:"success"`
	}
	if json.Unmarshal(data, &env) != nil || !env.Success {
		return errors.New("Autohand returned an invalid success response")
	}
	if output != nil {
		if err := json.Unmarshal(data, output); err != nil {
			return errors.New("Autohand returned an unexpected response shape")
		}
	}
	return nil
}

// VerifyAccount ensures the credential resolves to the configured account.
func (c *Client) VerifyAccount(ctx context.Context) error {
	var out struct {
		Active string `json:"activeAccountId"`
	}
	if err := c.Do(ctx, http.MethodGet, "/v1/accounts", nil, &out); err != nil {
		return err
	}
	if out.Active != c.AccountID {
		return errors.New("Autohand resolved a different active account; check the API key and account ID")
	}
	return nil
}
