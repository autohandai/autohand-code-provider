package provider

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
)

func TestAccountConfigurationTerraform(t *testing.T) {
	write, run := newTerraformCLI(t, map[string]string{"AUTOHAND_ACCOUNT_ID": "ac-1", "AUTOHAND_API_KEY": "fixture"})
	var mu sync.Mutex
	name, slug, allowed := "Old name", any("old-slug"), false
	enabled, cap, defaultCap := true, 8, any(nil)
	memberEnabled, memberCap := true, any(nil)
	writes := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		if r.Header.Get("X-Autohand-Account-Id") != "ac-1" || r.Header.Get("X-API-Key") != "fixture" {
			http.Error(w, "scope", 403)
			return
		}
		out := map[string]any{"success": true}
		body := map[string]any{}
		if r.Method == "PATCH" {
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Error(err)
				http.Error(w, "json", 400)
				return
			}
			writes++
		}
		switch r.URL.Path {
		case "/v1/accounts":
			out["activeAccountId"] = "ac-1"
			out["accounts"] = []any{map[string]any{"account": map[string]any{"id": "ac-1", "name": name, "slug": slug}}}
		case "/v1/accounts/ac-1":
			if r.Method != "PATCH" {
				http.NotFound(w, r)
				return
			}
			name = body["name"].(string)
			slug = body["slug"]
		case "/v1/accounts/ac-1/settings":
			if r.Method == "PATCH" {
				allowed = body["publicProfilesAllowed"].(bool)
			}
			out["settings"] = map[string]any{"publicProfilesAllowed": allowed}
		case "/v1/accounts/ac-1/sandboxes/policy":
			if r.Method == "PATCH" {
				if v, ok := body["enabled"]; ok {
					enabled = v.(bool)
				}
				if v, ok := body["concurrentLimit"]; ok {
					cap = 8
					if v != nil {
						cap = int(v.(float64))
					}
				}
				if v, ok := body["memberConcurrentLimit"]; ok {
					defaultCap = v
				}
				if v, ok := body["members"]; ok {
					item := v.([]any)[0].(map[string]any)
					if item["userId"] != "u1" {
						http.Error(w, "user", 400)
						return
					}
					memberEnabled = item["enabled"].(bool)
					memberCap = item["concurrentLimit"]
				}
			}
			out["policy"] = map[string]any{"accountId": "ac-1", "eligible": true, "plan": "team", "canManage": true, "enabled": enabled, "planConcurrentLimit": 8, "concurrentLimit": cap, "memberConcurrentLimit": defaultCap, "maxSessionMinutes": 60, "members": []any{map[string]any{"userId": "u1", "enabled": memberEnabled, "concurrentLimit": memberCap}}}
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
			http.NotFound(w, r)
			return
		}
		if err := json.NewEncoder(w).Encode(out); err != nil {
			t.Error(err)
		}
	}))
	defer srv.Close()
	config := func(accountName string) {
		write("main.tf", fmt.Sprintf(`
terraform {
  required_providers { autohand = { source = "autohandai/autohand", version = "0.1.0" } }
}
provider "autohand" { endpoint = %q }
resource "autohand_account_details" "demo" {
 name = %q
 slug = "infra-team"
}
resource "autohand_team_settings" "demo" { public_profiles_allowed = true }
resource "autohand_sandbox_policy" "demo" {
 enabled = false
 concurrent_limit = 5
 member_concurrent_limit = 3
}
resource "autohand_sandbox_member_policy" "demo" {
 user_id = "u1"
 enabled = false
 concurrent_limit = 2
 depends_on = [autohand_sandbox_policy.demo]
}
data "autohand_sandbox_policy" "demo" {}
output "allowed" { value = data.autohand_sandbox_policy.demo.plan_concurrent_limit }
`, srv.URL, accountName))
	}
	config("New name")
	run(0, "init")
	run(0, "apply", "-auto-approve")
	run(0, "plan", "-detailed-exitcode")
	for _, x := range []struct{ typ, id string }{
		{"account_details", "ac-1"}, {"team_settings", "ac-1"}, {"sandbox_policy", "ac-1"}, {"sandbox_member_policy", "ac-1/u1"},
	} {
		address := "autohand_" + x.typ + ".demo"
		run(0, "state", "rm", address)
		run(1, "import", address, "wrong/scope")
		run(0, "import", address, x.id)
	}
	run(0, "plan", "-detailed-exitcode")
	config("Rename")
	run(0, "plan", "-out=reviewed")
	mu.Lock()
	name = "Independent edit"
	mu.Unlock()
	run(1, "apply", "reviewed")
	run(0, "apply", "-auto-approve")
	run(0, "destroy", "-auto-approve")
	mu.Lock()
	defer mu.Unlock()
	if writes != 5 || name != "Rename" || slug != "infra-team" || !allowed || enabled || cap != 5 || defaultCap != float64(3) || memberEnabled || memberCap != float64(2) {
		t.Fatalf("unexpected final remote state %#v, %d writes", name, writes)
	}
}
