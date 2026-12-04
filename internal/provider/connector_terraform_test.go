package provider

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

func TestConnectorTerraformLifecycle(t *testing.T) {
	const base = "/v1/coding-agent/connectors"
	const secret = "fixture-credential-never-stored"
	original := `{"Authorization":"` + secret + `"}`
	t.Setenv("TEST_CONNECTOR_JSON", original)
	write, run := newTerraformCLI(t, map[string]string{"AUTOHAND_API_KEY": "fixture", "AUTOHAND_ACCOUNT_ID": "acct"})
	var mu sync.Mutex
	var row map[string]any
	var secrets map[string]string
	var rev int
	snapPresent := false
	injectSecretOnPatch := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		if r.Header.Get("X-Autohand-Account-Id") != "acct" || r.Header.Get("X-API-Key") != "fixture" {
			http.Error(w, "auth", 403)
			return
		}
		reply := map[string]any{"success": true}
		switch r.Method + " " + r.URL.Path {
		case "GET /v1/accounts":
			reply["activeAccountId"] = "acct"
		case "GET /v1/profile":
			reply["profile"] = map[string]string{"id": "user"}
		case "GET /v1/coding-agent/settings-profiles":
			reply["profiles"] = []any{map[string]any{"id": "profile", "name": "Shared", "settings": map[string]any{"ui.theme": "dark"}, "isDefault": true}}
			reply["limit"] = 10
		case "GET /v1/coding-agent/settings-snapshot":
			if snapPresent {
				reply["snapshot"] = map[string]any{"deviceId": "device", "schemaVersion": 1, "settings": []any{}, "config": map[string]any{"ui": map[string]string{"theme": "dark"}}, "updatedAt": "2026-12-04T00:00:00Z"}
			} else {
				reply["snapshot"] = nil
			}
		case "GET " + base:
			rows := []any{}
			if row != nil {
				rows = append(rows, row)
			}
			reply["connectors"] = rows
			reply["revision"] = rev
			reply["sync"] = map[string]any{"deviceCount": 0, "lastAppliedAt": nil}
		case "POST " + base, "PATCH " + base + "/c":
			var in map[string]any
			if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
				t.Error(err)
				return
			}
			if r.Method == "POST" && row != nil {
				http.Error(w, "duplicate", 409)
				return
			}
			if injectSecretOnPatch {
				secrets = map[string]string{"racing": "old-destination"}
				injectSecretOnPatch = false
			}
			if in["clearCredentials"] == true {
				secrets = nil
			}
			for _, attr := range []string{"headers", "env"} {
				if o, ok := in[attr].(map[string]any); ok {
					if secrets == nil {
						secrets = map[string]string{}
					}
					for k, v := range o {
						secrets[k] = v.(string)
					}
				}
				delete(in, attr)
			}
			delete(in, "clearCredentials")
			rev++
			row = in
			row["id"] = "c"
			row["revision"] = rev
			row["hasCredentials"] = len(secrets) > 0
			row["createdAt"] = "2026-12-04T00:00:00Z"
			row["updatedAt"] = "2026-12-04T00:00:00Z"
			reply["revision"] = rev
			reply["connector"] = row
			if r.Method == "POST" {
				w.WriteHeader(201)
			}
		case "DELETE " + base + "/c":
			row = nil
			secrets = nil
			rev++
			reply["revision"] = rev
		default:
			t.Errorf("unexpected access %s %s", r.Method, r.URL.Path)
			http.NotFound(w, r)
			return
		}
		if err := json.NewEncoder(w).Encode(reply); err != nil {
			t.Error(err)
		}
	}))
	defer server.Close()
	config := func(transport, destination, credentials string) {
		write("main.tf", fmt.Sprintf(`
terraform {
 required_providers { autohand = { source = "autohandai/autohand", version = "0.1.0" } }
}
provider "autohand" { endpoint = %q }
resource "autohand_coding_agent_connector" "build" {
 name = "Build"
 transport = %q
 %s
 %s
}
data "autohand_coding_agent_connectors" "all" { depends_on = [autohand_coding_agent_connector.build] }
data "autohand_coding_agent_settings_snapshot" "last" {}
data "autohand_coding_agent_settings_profiles" "all" {}
output "summary" { value = [data.autohand_coding_agent_connectors.all.connectors[0].name, data.autohand_coding_agent_settings_profiles.all.profiles[0].name, tostring(data.autohand_coding_agent_settings_snapshot.last.present)] }
`, server.URL, transport, destination, credentials))
	}
	const address = "autohand_coding_agent_connector.build"
	first := `url = "https://mcp.example.com/v1"`
	second := `url = "https://tools.example.com/v2"`
	withKey := `credential_env = "TEST_CONNECTOR_JSON"
 credential_version = 1`
	config("http", first, withKey)
	run(0, "init", "-no-color")
	run(0, "validate", "-no-color")
	run(0, "apply", "-auto-approve", "-no-color")
	run(0, "plan", "-detailed-exitcode", "-no-color")
	var firstSummary []string
	if err := json.Unmarshal([]byte(run(0, "output", "-json", "summary")), &firstSummary); err != nil || strings.Join(firstSummary, ",") != "Build,Shared,false" {
		t.Fatalf("missing snapshot incorrectly reported: %v", firstSummary)
	}
	if strings.Contains(run(0, "show", "-json"), secret) {
		t.Fatal("credential leaked into state")
	}
	mu.Lock()
	if secrets["Authorization"] != secret {
		t.Error("credential not set")
	}
	snapPresent = true
	secrets = nil
	rev++
	row["hasCredentials"] = false
	row["revision"] = rev
	mu.Unlock()
	run(2, "plan", "-no-color", "-detailed-exitcode")
	run(0, "apply", "-auto-approve", "-no-color")
	mu.Lock()
	if secrets["Authorization"] != secret {
		t.Error("missing credentials were not restored")
	}
	mu.Unlock()
	var summary []string
	if err := json.Unmarshal([]byte(run(0, "output", "-json", "summary")), &summary); err != nil || strings.Join(summary, ",") != "Build,Shared,true" {
		t.Fatalf("unexpected data-source combination: %v %v", summary, err)
	}

	rotated := strings.Replace(withKey, "= 1", "= 2", 1)
	config("http", first, rotated)
	t.Setenv("TEST_CONNECTOR_JSON", "invalid-"+secret)
	if msg := run(1, "apply", "-auto-approve", "-no-color"); strings.Contains(msg, secret) || !strings.Contains(msg, "credential_env") {
		t.Fatal("bad credential input leaked or lacked a diagnostic")
	}
	t.Setenv("TEST_CONNECTOR_JSON", `{"X-Token":"rotated-only"}`)
	run(0, "apply", "-auto-approve", "-no-color")
	mu.Lock()
	if secrets["Authorization"] != secret || secrets["X-Token"] != "rotated-only" {
		t.Error("versioned rotation lost a retained key")
	}
	mu.Unlock()
	// Public metadata updates must preserve credentials even if the secret
	// store is temporarily unavailable to the Terraform process.
	t.Setenv("TEST_CONNECTOR_JSON", "")
	config("http", first, rotated+"\n enabled = false")
	run(0, "apply", "-auto-approve", "-no-color")
	t.Setenv("TEST_CONNECTOR_JSON", original)
	config("http", second, withKey)
	if msg := run(1, "plan", "-no-color"); !strings.Contains(msg, "credential") {
		t.Fatal(msg)
	}
	config("http", second, `clear_credentials = true`)
	run(1, "apply", "-auto-approve", "-no-color")
	config("http", first, `clear_credentials = true`)
	run(0, "apply", "-auto-approve", "-no-color")
	mu.Lock()
	if len(secrets) != 0 {
		t.Error("credentials were not cleared")
	}
	injectSecretOnPatch = true
	mu.Unlock()
	config("stdio", `command = "example-mcp"
 args = ["serve"]`, "")
	run(0, "apply", "-auto-approve", "-no-color")
	mu.Lock()
	if len(secrets) != 0 {
		t.Error("retarget retained racing credential")
	}
	mu.Unlock()
	config("stdio", `command = "example-mcp"
 args = ["serve"]`, withKey)
	run(0, "apply", "-auto-approve", "-no-color")
	mu.Lock()
	if secrets["Authorization"] != secret || row["command"] != "example-mcp" {
		t.Error("stdio configuration missing")
	}
	mu.Unlock()
	config("stdio", `command = "example-mcp"
 args = ["serve"]`, "")
	run(0, "apply", "-auto-approve", "-no-color")
	run(0, "state", "rm", address)
	run(1, "import", "-no-color", address, "other/c")
	run(0, "import", "-no-color", address, "acct/c")
	run(0, "plan", "-detailed-exitcode", "-no-color")
	run(0, "plan", "-destroy", "-no-color", "-out=destroy.plan")
	mu.Lock()
	rev++
	row["revision"] = rev
	mu.Unlock()
	if msg := run(1, "apply", "-no-color", "destroy.plan"); !strings.Contains(msg, "changed") {
		t.Fatal(msg)
	}
	run(0, "destroy", "-auto-approve", "-no-color")
	mu.Lock()
	defer mu.Unlock()
	if row != nil {
		t.Fatal("connector still present")
	}
}
