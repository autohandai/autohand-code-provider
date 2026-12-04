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

func TestSettingsProfileTerraformLifecycle(t *testing.T) {
	write, run := newTerraformCLI(t, map[string]string{"AUTOHAND_ACCOUNT_ID": "acct", "AUTOHAND_API_KEY": "fixture"})
	const base = "/v1/coding-agent/settings-profiles"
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
	config(30)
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
	if remote != nil || writes != 4 {
		t.Errorf("unexpected lifecycle: remote=%v, writes=%d", remote, writes)
	}
}
