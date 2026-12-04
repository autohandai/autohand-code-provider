package provider

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/autohandai/autohand-code-provider/internal/autohand"
)

func TestConnectorCredentialsAreValidatedWithoutLoggingValues(t *testing.T) {
	for _, raw := range []string{"", "{}", `[]`, `{"":"private-token"}`, `{"token":null}`, `{"token":7}`, `{"token":"private-token"}unparsed`, `{"token":"` + strings.Repeat("🙂", 4097) + `"}`} {
		t.Setenv("TEST_CREDENTIAL_INPUT", raw)
		_, err := connectorCredentials("TEST_CREDENTIAL_INPUT")
		if err == nil || strings.Contains(err.Error(), "private-token") {
			t.Fatalf("invalid credential handling: %v", err)
		}
	}
	t.Setenv("TEST_CREDENTIAL_INPUT", `{"Authorization":"Bearer private-token","Accept":"application/json"}`)
	got, err := connectorCredentials("TEST_CREDENTIAL_INPUT")
	if err != nil || got["Authorization"] != "Bearer private-token" || len(got) != 2 {
		t.Fatal("failed to read credential map")
	}
}
func TestConnectorURLMatchesAPILoopbackPolicy(t *testing.T) {
	for _, raw := range []string{"https://mcp.example/v1", "http://localhost:8000/mcp", "http://[::1]/mcp", "http://127.0.0.1/"} {
		if !connectorURL(raw) {
			t.Errorf("rejected %s", raw)
		}
	}
	for _, raw := range []string{"file:///mcp", "http://127.0.0.2", "http://localhost.example/mcp", "https://name:secret@mcp.example/", "/missing-host"} {
		if connectorURL(raw) {
			t.Error("accepted unsafe connector URL")
		}
	}
}
func TestConnectorInventoryRejectsMalformedEnvelope(t *testing.T) {
	for _, body := range []string{`{"success":true}`, `{"success":true,"revision":1,"sync":{"deviceCount":0}}`, `{"success":true,"connectors":[],"revision":1,"sync":{}}`, `{"success":true,"revision":1,"sync":{"deviceCount":0},"connectors":[{"id":"c"}]}`} {
		s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, body) }))
		c, err := autohand.NewClient(s.URL, "fixture", "account")
		if err != nil {
			t.Fatal(err)
		}
		_, err = readConnectorInventory(context.Background(), c)
		s.Close()
		if err == nil {
			t.Errorf("accepted malformed inventory %s", body)
		}
	}
}
