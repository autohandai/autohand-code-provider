# Autohand Code Terraform Provider

Define account skills and personal Autohand Code CLI settings profiles in Terraform. A plan shows which instructions or preferences will change. Apply uses the Autohand account API, and a later plan refreshes the same objects by their server IDs.

| Terraform type | Use |
| --- | --- |
| [`autohand_account_skill`](docs/resources/account_skill.md) | Create, update, import, disable, or delete an account skill. |
| [`autohand_coding_agent_settings_profile`](docs/resources/coding_agent_settings_profile.md) | Manage a user's named CLI preferences in a selected account. |
| [`autohand_registry_skill`](docs/data-sources/registry_skill.md) | Read a Skilled registry entry to use its name, description, and instructions in a configuration. |

## Install version 0.1.0

Use Terraform 1.5 or later. GitHub Releases distributes binaries for macOS, Linux, and Windows on AMD64 and ARM64. The Terraform source address is `autohandai/autohand`. Install its archive in a filesystem mirror before running `terraform init`.

On macOS or Linux, clone the release and run the installer. It downloads the matching archive and checks its SHA-256 against the release manifest.

```sh
git clone --branch v0.1.0 https://github.com/autohandai/autohand-code-provider.git
cd autohand-code-provider
sh scripts/install-provider.sh 0.1.0
```

The default mirror is `~/.terraform.d/plugins`, which Terraform discovers on macOS and Linux when using its default installation settings. For an explicit mirror, pass its directory as the second argument to the installer and include it in your Terraform CLI configuration. Use an absolute path.

```hcl
provider_installation {
  filesystem_mirror {
    path    = "/absolute/path/to/mirror"
    include = ["registry.terraform.io/autohandai/autohand"]
  }
  direct {
    exclude = ["registry.terraform.io/autohandai/autohand"]
  }
}
```

On Windows, download the ZIP and SHA256SUMS from the same release. Compare the ZIP's `Get-FileHash -Algorithm SHA256` result with the manifest and place the ZIP in `<mirror>/registry.terraform.io/autohandai/autohand/`. Set the mirror path in the CLI configuration as shown above. [Release assets](https://github.com/autohandai/autohand-code-provider/releases/tag/v0.1.0)

## Apply a first skill

1. Sign in to Autohand Console and use the account switcher at the top right to select the personal or team account you want Terraform to manage. Open **Configure → API Keys**. [Open API Keys in Autohand Console](https://console.autohand.ai/api-keys)
2. Choose **Create API Key**, give it a name such as `terraform-dev`, then choose **Create Key**. Select **Copy key** before closing the dialog. The full value is shown once. Your account role needs `account:read` to plan and `resources:operate` to manage skills. [Console walkthrough with screenshots](https://docs.autohand.ai/console/api-keys)
3. Store the copied value as the secret `AUTOHAND_API_KEY` in your CI environment or secret manager. For a local run, paste it at this hidden prompt in Bash. The key stays out of the command history.

```bash
read -rs -p 'Autohand API key: ' AUTOHAND_API_KEY
printf '\n'
export AUTOHAND_API_KEY
```

4. List the accounts available to that key. Copy the ID in the first column next to the intended account name, then set `AUTOHAND_ACCOUNT_ID` in the same shell.

```sh
curl -fsS https://api.autohand.ai/v1/accounts \
  -H "X-API-Key: $AUTOHAND_API_KEY" |
  jq -r '.accounts[] | [.account.id, .account.name] | @tsv'

export AUTOHAND_ACCOUNT_ID="paste-the-account-id-here"
```

The working example declares a review checklist and reads the instructions from a Markdown file. Run these commands from the repository root with both environment variables set.

```sh
cd examples/skill-library
terraform init
terraform plan -out=skill.tfplan
terraform apply skill.tfplan
terraform output skill_id
terraform plan
```

The second plan should report no changes. Edit `review.md` to see an in-place update, or set `enabled = false` to keep the skill in the library while disabling it. To remove this example, review `terraform plan -destroy` and run `terraform destroy`. Keep your project's dependency lock file in version control.

## Provider configuration

| Argument | Environment | Meaning |
| --- | --- | --- |
| `account_id` | `AUTOHAND_ACCOUNT_ID` | Required through HCL or environment. Every request carries this ID. During configuration the provider verifies the API resolves the same active account. |
| `api_key` | `AUTOHAND_API_KEY` | Required through HCL or environment. Explicit HCL takes precedence. A sensitive Terraform variable can supply it when environment injection is unavailable. |
| `endpoint` | | Optional HTTPS origin. Defaults to `https://api.autohand.ai`. Loopback HTTP is accepted for testing. |

Skill reads need `account:read` and skill writes need `resources:operate`. Profile writes use the authenticated user's personal collection within the selected account. Credentials travel to the configured endpoint. The provider declines redirects. Use a trusted endpoint and protect Terraform state and saved plans, which contain the managed configuration.

## Import and recovery

Import an existing object into a matching resource block before managing it. The account skill import ID is `ACCOUNT_ID/SKILL_ID`. A settings profile uses `ACCOUNT_ID/USER_ID/PROFILE_ID`. Each resource reference above explains how to find those values.

After an interrupted create, inspect the account for the object before trying again. If the API created it, import it and run a fresh plan. On a conflict, compare the current remote value with your configuration. A failed read preserves state. Correct the credentials, permissions, or network issue and repeat the plan.

## Develop and verify

Install a supported Go toolchain (Go 1.25 or later) and Terraform. Run the checks from the repository root.

```sh
go vet ./...
go test -race ./...
terraform fmt -check -recursive examples
sh scripts/test-install.sh
```

The tests build the executable, install it in an isolated filesystem mirror, and run Terraform against a loopback HTTP fixture. They cover create, stable plans, import, update, drift, stale-plan rejection, out-of-band deletion, and destroy. Design rationale and the executable concurrency model are available in the [architecture decision](docs/adr/0001-resource-identity-and-concurrency.md) and [TLA+ specification](spec/README.md).

Released under the [MIT License](LICENSE).
