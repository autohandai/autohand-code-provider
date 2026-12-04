package provider

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"
)

// Exercises plugin discovery, dynamic nested HCL, deferred values, sensitive
// outputs, and rejection of an invalid local config without Autohand credentials.
func TestTerraformLocalCLIConfiguration(t *testing.T) {
	write, run := newTerraformCLI(t, map[string]string{"AUTOHAND_ACCOUNT_ID": "", "AUTOHAND_API_KEY": ""})
	example, err := os.ReadFile("../../examples/cli-config/main.tf")
	if err != nil {
		t.Fatal(err)
	}
	source := strings.Replace(string(example), `version = "0.2.0"`, `version = "0.1.0"`, 1)
	write("main.tf", source)
	write("late.tf", `
resource "terraform_data" "id" {}
output "late" {
  value = provider::autohand::cli_config({ api = { accountId = terraform_data.id.id } })
}
`)
	var info struct {
		Version string `json:"terraform_version"`
	}
	if err := json.Unmarshal([]byte(run(0, "version", "-json")), &info); err != nil {
		t.Fatal(err)
	}
	var major, minor int
	if _, err := fmt.Sscanf(info.Version, "%d.%d", &major, &minor); err != nil {
		t.Fatal(err)
	}
	if major == 1 && minor < 8 {
		if out := run(1, "init", "-no-color"); !strings.Contains(out, "Unsupported Terraform Core version") {
			t.Fatalf("expected the example to explain its Terraform version requirement: %s", out)
		}
		return
	}
	run(0, "init", "-no-color")
	run(0, "plan", "-out=saved.tfplan", "-no-color")
	run(0, "apply", "-no-color", "saved.tfplan")
	var got struct {
		Provider string
		Profiles map[string]any
	}
	if err := json.Unmarshal([]byte(run(0, "output", "-raw", "cli_config_json")), &got); err != nil || got.Provider != "autohandai" || got.Profiles["review"] == nil {
		t.Fatalf("unexpected rendered example: %v", err)
	}
	if late := run(0, "output", "-raw", "late"); !strings.Contains(late, "accountId") {
		t.Fatal("unknown value did not resolve")
	}
	run(0, "plan", "-detailed-exitcode", "-no-color")
	write("invalid.tf", `output "invalid" {value = provider::autohand::cli_config({agent={subagentMaxIterations=1001}})}`)
	if out := run(1, "validate", "-no-color"); !strings.Contains(out, "subagentMaxIterations") {
		t.Fatal("missing invalid field path")
	}
}
