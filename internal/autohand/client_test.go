package autohand

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSnapshotRejectsIncompleteOrWrongAccount(t *testing.T) {
	for _, snapshot := range []string{
		`{"success":true,"accountId":"other","revision":1,"skills":[]}`,
		`{"success":true,"accountId":"account","skills":[]}`,
		`{"success":true,"accountId":"account","revision":1}`,
		`{"success":true,"accountId":"account","revision":1,"skills":[{}]}`,
		`{"success":false}`,
		`{}`,
	} {
		s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, snapshot) }))
		c, err := NewClient(s.URL, "test-key", "account")
		if err != nil {
			t.Fatal(err)
		}
		_, err = c.Snapshot(context.Background())
		s.Close()
		if err == nil {
			t.Errorf("unexpectedly accepted %s", snapshot)
		}
	}
}

func TestCredentialsAndSafeErrors(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-API-Key") != "test-key" || r.Header.Get("X-Autohand-Account-Id") != "account" {
			t.Error("missing credentials or account pin")
		}
		http.Error(w, "sensitive account content", http.StatusConflict)
	}))
	defer s.Close()
	c, err := NewClient(s.URL, "test-key", "account")
	if err != nil {
		t.Fatal(err)
	}
	err = c.Do(context.Background(), http.MethodPatch, "/v1/skill-library/id", map[string]string{"instructions": "private"}, nil)
	if !IsStatus(err, 409) || strings.Contains(err.Error(), "sensitive") || strings.Contains(err.Error(), "test-key") {
		t.Fatalf("wrong diagnostic: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := c.Do(ctx, http.MethodGet, "/v1/accounts", nil, nil); !errors.Is(err, context.Canceled) {
		t.Errorf("cancel: %v", err)
	}
}

func TestEndpointAndRedirect(t *testing.T) {
	for _, endpoint := range []string{"http://example.org", "https://name:pass@example.org", "https://example.org/path", "https://example.org?param=x", "https://example.org/#test", "//example.org"} {
		if _, err := NewClient(endpoint, "key", "account"); err == nil {
			t.Errorf("accepted %s", endpoint)
		}
	}
	var leaked bool
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { leaked = true }))
	defer target.Close()
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL, http.StatusTemporaryRedirect)
	}))
	defer s.Close()
	c, err := NewClient(s.URL, "key", "account")
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Do(context.Background(), http.MethodGet, "/v1/accounts", nil, nil); err == nil || leaked {
		t.Errorf("redirect followed: %v", err)
	}
}
