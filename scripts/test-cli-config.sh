#!/bin/sh
# Verify Terraform's three rendered documents with the actual CLI loaders, offline.
set -eu
cli=$(cd "${1:?pass an Autohand Code CLI checkout with bun install completed}" && pwd)
repo=$(cd "$(dirname "$0")/.." && pwd)
scratch=$(mktemp -d)
trap 'rm -rf "$scratch"' EXIT
scratch=$(cd "$scratch" && pwd)
platform="$(go env GOOS)_$(go env GOARCH)"
bin="$scratch/mirror/registry.terraform.io/autohandai/autohand/0.2.0/$platform"
mkdir -p "$bin" "$scratch/terraform" "$scratch/user" "$scratch/project/.autohand"
(cd "$repo" && go build -o "$bin/terraform-provider-autohand_v0.2.0" .)
cp "$repo/examples/cli-config/main.tf" "$scratch/terraform/main.tf"
cat > "$scratch/terraform.tfrc" <<EOF
provider_installation {
  filesystem_mirror { path = "$scratch/mirror" }
}
EOF
export TF_CLI_CONFIG_FILE="$scratch/terraform.tfrc" TF_IN_AUTOMATION=1 TF_INPUT=0 CHECKPOINT_DISABLE=1
unset AUTOHAND_API_KEY AUTOHAND_ACCOUNT_ID
cd "$scratch/terraform"
terraform init -no-color >/dev/null
terraform apply -auto-approve -no-color >/dev/null
terraform output -raw cli_config_json > "$scratch/user/config.json"
terraform output -raw workspace_config_json > "$scratch/project/.autohand/config.json"
terraform output -raw project_settings_json > "$scratch/project/.autohand/settings.local.json"
cd "$cli"
env -i PATH="$PATH" AUTOHAND_HOME="$scratch/user" FIXTURE_ROOT="$scratch" bun -e '
  import assert from "node:assert/strict";
  import {loadConfig} from "./src/config.ts";
  import {loadLocalProjectSettings} from "./src/permissions/localProjectPermissions.ts";
  const root=process.env.FIXTURE_ROOT;
  const opts={createIfMissing:false,initializeTheme:false,applyRunConfigOverlay:false};
  const base=await loadConfig(root+"/user/config.json",undefined,opts);
  assert.equal(base.autohandai.model,"fantail");
  assert.equal(base.profiles.review.autohandai.model,"moa");
  assert.equal(base.mcp.servers[0].name,"handbook");
  const project=await loadLocalProjectSettings(root+"/project");
  assert.equal(project.version,1);
  assert.equal(project.model,"moa");
  const merged=await loadConfig(root+"/user/config.json",root+"/project",opts);
  assert.equal(merged.autohandai.model,"moa");
  assert.equal(merged.permissions.mode,"interactive");
  assert.equal(merged.workspaceTrust.trusted,false);
  assert(merged.workspaceTrust.mcpServers.some(server=>server.name==="project-docs"));
  assert(!merged.mcp.servers.some(server=>server.name==="project-docs"));
  console.log("Autohand CLI loaded all three Terraform documents and respected workspace trust.");
'
