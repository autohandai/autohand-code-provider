package provider

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
)

// Exercise the executable Terraform actually launches, including mirror discovery and import.
// The only network destination is the loopback API fixture.
func TestTerraformLifecycle(t *testing.T) {
	write, run := newTerraformCLI(t, map[string]string{"AUTOHAND_ACCOUNT_ID": "acct", "AUTOHAND_API_KEY": "fixture"})
	var mu sync.Mutex
	revision := 0
	var skill map[string]any
	var writes, creates int
	conflict := false
	deleteRefused := false
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		if r.Header.Get("X-API-Key") != "fixture" || r.Header.Get("X-Autohand-Account-Id") != "acct" {
			http.Error(w, "unauthorized", 401)
			return
		}
		reply := map[string]any{"success": true}
		switch r.Method + " " + r.URL.Path {
		case "GET /v1/accounts":
			reply["activeAccountId"] = "acct"
		case "GET /v1/skill-library/registry/review":
			reply["skill"] = map[string]any{"id": "review", "name": "review", "description": "Review changes", "instructions": "Inspect the diff."}
		case "GET /v1/skill-library":
			skills := []map[string]any{}
			if skill != nil {
				skills = append(skills, skill)
			}
			reply["skills"] = skills
			reply["accountId"] = "acct"
			reply["revision"] = revision
		case "POST /v1/skill-library":
			if skill != nil {
				http.Error(w, "duplicate", 409)
				return
			}
			if err := json.NewDecoder(r.Body).Decode(&skill); err != nil {
				t.Error(err)
				return
			}
			creates++
			writes++
			revision++
			skill["id"] = "id1"
			reply["skill"] = skill
			w.WriteHeader(201)
		case "PATCH /v1/skill-library/id1", "DELETE /v1/skill-library/id1":
			var input map[string]any
			if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
				t.Error(err)
				return
			}
			if deleteRefused && r.Method == http.MethodDelete {
				http.NotFound(w, r)
				return
			}
			if conflict || input["expectedRevision"] != float64(revision) {
				http.Error(w, "conflict", 409)
				return
			}
			writes++
			revision++
			if r.Method == "PATCH" {
				delete(input, "expectedRevision")
				input["id"] = "id1"
				skill = input
				reply["skill"] = skill
			} else {
				skill = nil
			}
		default:
			t.Errorf("unexpected endpoint %s %s", r.Method, r.URL.Path)
			http.NotFound(w, r)
			return
		}
		if err := json.NewEncoder(w).Encode(reply); err != nil {
			t.Error(err)
		}
	}))
	defer api.Close()
	config := func(description string) {
		write("main.tf", fmt.Sprintf(`
terraform {
 required_providers {
   autohand = { source = "autohandai/autohand", version = "0.1.0" }
 }
}
provider "autohand" {
 endpoint = %q
}
data "autohand_registry_skill" "review" {
 id = "review"
}
resource "autohand_account_skill" "review" {
 name = data.autohand_registry_skill.review.name
 description = %q
 instructions = data.autohand_registry_skill.review.instructions
}
output "skill_id" {value = autohand_account_skill.review.id}
`, api.URL, description))
	}
	config("First")
	run(0, "init", "-no-color")
	run(0, "validate", "-no-color")
	run(0, "apply", "-no-color", "-auto-approve")
	run(0, "plan", "-no-color", "-detailed-exitcode")
	run(0, "state", "rm", "autohand_account_skill.review")
	run(0, "import", "-no-color", "autohand_account_skill.review", "acct/id1")
	run(0, "plan", "-no-color", "-detailed-exitcode")
	config("Changed")
	run(0, "plan", "-no-color", "-out=stale.plan")
	mu.Lock()
	skill["description"] = "Edited since plan"
	revision++
	mu.Unlock()
	msg := run(1, "apply", "-no-color", "stale.plan")
	if !strings.Contains(msg, "changed") {
		t.Fatalf("missing drift diagnostic: %s", msg)
	}
	run(2, "plan", "-no-color", "-detailed-exitcode")
	mu.Lock()
	conflict = true
	mu.Unlock()
	msg = run(1, "apply", "-no-color", "-auto-approve")
	if !strings.Contains(msg, "409") {
		t.Fatalf("missing conflict: %s", msg)
	}
	mu.Lock()
	conflict = false
	mu.Unlock()
	run(0, "apply", "-no-color", "-auto-approve")
	mu.Lock()
	skill = nil
	revision++
	mu.Unlock()
	run(2, "plan", "-no-color", "-detailed-exitcode")
	run(0, "apply", "-no-color", "-auto-approve")
	mu.Lock()
	deleteRefused = true
	mu.Unlock()
	if msg := run(1, "destroy", "-no-color", "-auto-approve"); !strings.Contains(msg, "404") {
		t.Fatal(msg)
	}
	mu.Lock()
	deleteRefused = false
	mu.Unlock()
	run(0, "destroy", "-no-color", "-auto-approve")
	mu.Lock()
	defer mu.Unlock()
	if skill != nil || creates != 2 || writes != 4 {
		t.Fatalf("skill remains=%t, creates=%d writes=%d", skill != nil, creates, writes)
	}
}

func newTerraformCLI(t *testing.T, vars map[string]string) (func(string, string), func(int, ...string) string) {
	t.Helper()
	terraform, err := exec.LookPath("terraform")
	if err != nil {
		t.Fatal("install Terraform 1.5+ to run acceptance tests")
	}
	dir := t.TempDir()
	mirror := filepath.Join(dir, "mirror")
	binDir := filepath.Join(mirror, "registry.terraform.io", "autohandai", "autohand", "0.1.0", runtime.GOOS+"_"+runtime.GOARCH)
	if err := os.MkdirAll(binDir, 0700); err != nil {
		t.Fatal(err)
	}
	exe := "terraform-provider-autohand_v0.1.0"
	if runtime.GOOS == "windows" {
		exe += ".exe"
	}
	build := exec.Command("go", "build", "-o", filepath.Join(binDir, exe), ".")
	build.Dir = filepath.Join("..", "..")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build: %v %s", err, out)
	}
	write := func(name, body string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("terraform.rc", fmt.Sprintf("provider_installation {\n  filesystem_mirror {\n    path = %q\n  }\n}\n", filepath.ToSlash(mirror)))
	run := func(code int, args ...string) string {
		t.Helper()
		cmd := exec.Command(terraform, args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "TF_CLI_CONFIG_FILE="+filepath.Join(dir, "terraform.rc"), "TF_IN_AUTOMATION=1", "TF_INPUT=0", "CHECKPOINT_DISABLE=1")
		for k, v := range vars {
			cmd.Env = append(cmd.Env, k+"="+v)
		}
		out, err := cmd.CombinedOutput()
		exit := 0
		if err != nil {
			if e, ok := err.(*exec.ExitError); ok {
				exit = e.ExitCode()
			} else {
				t.Fatal(err)
			}
		}
		if exit != code {
			t.Fatalf("%v exit %d want %d:\n%s", args, exit, code, out)
		}
		return string(out)
	}
	return write, run
}
