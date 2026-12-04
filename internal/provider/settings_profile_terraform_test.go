package provider

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
)

func TestSettingsProfileTerraformLifecycle(t *testing.T) {
	write, run := newTerraformCLI(t, map[string]string{"AUTOHAND_ACCOUNT_ID": "acct", "AUTOHAND_API_KEY": "fixture"})
	const base = "/v1/coding-agent/settings-profiles"
	catalog, err := os.ReadFile("settings_catalog.json")
	if err != nil {
		t.Fatal(err)
	}
	var lock sync.Mutex
	user := "user1"
	var remote map[string]any
	var malformed, deleteRefused bool
	writes := 0
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		lock.Lock()
		defer lock.Unlock()
		if r.Header.Get("X-API-Key") != "fixture" || r.Header.Get("X-Autohand-Account-Id") != "acct" {
			http.Error(w, "missing account pin or auth", http.StatusUnauthorized)
			return
		}
		reply := map[string]any{"success": true}
		switch r.Method + " " + r.URL.Path {
		case "GET /v1/accounts":
			reply["activeAccountId"] = "acct"
		case "GET /v1/profile":
			reply["profile"] = map[string]string{"id": user}
		case "GET " + base:
			reply["catalog"] = json.RawMessage(catalog)
			if !malformed {
				profiles := []map[string]any{}
				if remote != nil {
					profiles = append(profiles, remote)
				}
				reply["profiles"] = profiles
			}
		case "POST " + base, "PATCH " + base + "/p":
			if r.Method == http.MethodPost && remote != nil {
				http.Error(w, "duplicate", http.StatusConflict)
				return
			}
			var input map[string]any
			if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
				t.Error(err)
				http.Error(w, "bad request", 400)
				return
			}
			input["id"] = "p"
			remote = input
			reply["profile"] = remote
			writes++
			if r.Method == http.MethodPost {
				w.WriteHeader(http.StatusCreated)
			}
		case "DELETE " + base + "/p":
			if deleteRefused {
				http.NotFound(w, r)
				return
			}
			remote = nil
			writes++
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			http.NotFound(w, r)
			return
		}
		if err := json.NewEncoder(w).Encode(reply); err != nil {
			t.Error(err)
		}
	}))
	defer api.Close()

	config := func(limit int) {
		write("main.tf", fmt.Sprintf(`
terraform {
  required_providers {
    autohand = { source = "autohandai/autohand", version = "0.1.0" }
  }
}
provider "autohand" {
  endpoint = %q
}
resource "autohand_coding_agent_settings_profile" "review" {
  name = "Review"
  settings_json = jsonencode({ "agent.maxIterations" = %d, "ui.theme" = "dark", "ui.showThinking" = true })
  is_default = true
}
`, api.URL, limit))
	}
	typedConfig := func(settings string) {
		write("main.tf", fmt.Sprintf(`terraform {
 required_providers {
 autohand = { source = "autohandai/autohand" }
 }
 }
 provider "autohand" { endpoint = %q }
 data "autohand_coding_agent_settings_catalog" "current" {}
 resource "autohand_coding_agent_settings_profile" "review" {
 name = "Review"
 settings = %s
 is_default = true
 }
 output "catalog" {value = data.autohand_coding_agent_settings_catalog.current.entries}
 `, api.URL, settings))
	}
	const address = "autohand_coding_agent_settings_profile.review"
	config(10)
	run(0, "init", "-no-color")
	run(0, "validate", "-no-color")
	run(0, "apply", "-no-color", "-auto-approve")
	run(0, "plan", "-no-color", "-detailed-exitcode")
	run(0, "state", "rm", address)
	run(1, "import", "-no-color", address, "acct/other/p")
	run(1, "import", "-no-color", address, "other/user1/p")
	run(0, "import", "-no-color", address, "acct/user1/p")
	run(0, "plan", "-no-color", "-detailed-exitcode")
	lock.Lock()
	user = "other"
	lock.Unlock()
	if msg := run(1, "plan", "-no-color"); !strings.Contains(msg, "user") {
		t.Fatal(msg)
	}
	lock.Lock()
	user = "user1"
	malformed = true
	lock.Unlock()
	if msg := run(1, "plan", "-no-color"); !strings.Contains(msg, "profiles") {
		t.Fatal(msg)
	}
	lock.Lock()
	malformed = false
	lock.Unlock()
	typedConfig(`{ui={theme="dark",show_thinking=true}, agent={max_iterations=10}}`)
	// Changing HCL representation or importing the same remote profile needs no mutation.
	run(0, "apply", "-no-color", "-auto-approve")
	run(0, "state", "rm", address)
	run(0, "import", "-no-color", address, "acct/user1/p")
	run(0, "plan", "-no-color", "-detailed-exitcode")
	var entries map[string]struct {
		Type          string
		TerraformPath string `json:"terraform_path"`
		DefaultJSON   string `json:"default_json"`
		Options       []string
		OptionLabels  map[string]string `json:"option_labels"`
	}
	if err := json.Unmarshal([]byte(run(0, "output", "-json", "catalog")), &entries); err != nil {
		t.Fatal(err)
	}
	if len(entries) != 38 || entries["agent.maxIterations"].TerraformPath != "settings.agent.max_iterations" || entries["ui.theme"].Type != "enum" || entries["ui.locale"].OptionLabels["es"] != "Español (Spanish)" || entries["ui.showThinking"].DefaultJSON != "true" {
		t.Fatalf("catalog has %d entries, theme type %q, Spanish label %q, default %q", len(entries), entries["ui.theme"].Type, entries["ui.locale"].OptionLabels["es"], entries["ui.showThinking"].DefaultJSON)
	}
	typedConfig(`{ui={locale="invalid-language"}}`)
	run(1, "validate", "-no-color")
	typedConfig(`{}`)
	run(1, "validate", "-no-color")
	typedConfig(`{ui={theme="Konsole Midnight",show_thinking=false},agent={max_iterations=30},automode={max_cost=1.25}}`)
	run(0, "plan", "-no-color", "-out=stale.plan")
	lock.Lock()
	remote["name"] = "New remote name"
	lock.Unlock()
	if msg := run(1, "apply", "-no-color", "stale.plan"); !strings.Contains(msg, "changed") {
		t.Fatal(msg)
	}
	run(0, "apply", "-no-color", "-auto-approve")
	run(0, "plan", "-no-color", "-detailed-exitcode")
	lock.Lock()
	remote = nil
	lock.Unlock()
	run(2, "plan", "-no-color", "-detailed-exitcode")
	run(0, "apply", "-no-color", "-auto-approve")
	// Execute the published full-profile example as HCL, then check the actual
	// request against every dotted key in the API's catalog.
	example, err := os.ReadFile("../../examples/profile-settings/profile.tf")
	if err != nil {
		t.Fatal(err)
	}
	write("main.tf", fmt.Sprintf(`terraform {
 required_providers { autohand = { source = "autohandai/autohand" } }
 }
 provider "autohand" { endpoint = %q }
 `, api.URL))
	write("profile.tf", string(example))
	run(0, "apply", "-no-color", "-auto-approve")
	run(0, "plan", "-no-color", "-detailed-exitcode")
	lock.Lock()
	sent := remote["settings"].(map[string]any)
	for key := range entries {
		if _, ok := sent[key]; !ok {
			t.Errorf("example omitted %s", key)
		}
	}
	if len(sent) != len(entries) {
		t.Errorf("wire contains %d settings, catalog has %d", len(sent), len(entries))
	}
	lock.Unlock()
	lock.Lock()
	deleteRefused = true
	lock.Unlock()
	if msg := run(1, "destroy", "-no-color", "-auto-approve"); !strings.Contains(msg, "404") {
		t.Fatal(msg)
	}
	lock.Lock()
	deleteRefused = false
	lock.Unlock()
	run(0, "destroy", "-no-color", "-auto-approve")
	lock.Lock()
	defer lock.Unlock()
	if remote != nil || writes != 5 {
		t.Errorf("unexpected lifecycle: remote=%v, writes=%d", remote, writes)
	}
}
