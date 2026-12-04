# cli_config

Use `provider::autohand::cli_config(configuration)` to turn a Terraform object into a complete Autohand CLI user configuration. The function validates names, types, enumeration values, and cross-field rules, then returns indented JSON with a trailing newline. It requires Terraform 1.8 or later. A root that only calls these functions can omit the Autohand account ID, API key, and provider block.

```hcl
locals {
  user_config = provider::autohand::cli_config({
    provider   = "autohandai"
    autohandai = { plan = "cloud", authMode = "account", model = "fantail" }
    profiles   = { review = { autohandai = { model = "moa" } } }
    shell      = { env = { inherit = "essential" } }
    ui         = { autoConfirm = false }
  })
}

output "cli_config_json" {
  value     = local.user_config
  sensitive = true
}
```

The account login belongs to the person who runs the CLI. Rendering does not log in, contact a provider, execute hook commands, launch MCP servers, or write to the machine. A local function can configure a CLI on a different host from the Terraform runner. Choose an explicit file path on the host where the CLI will run. The [complete example](../../examples/cli-config/main.tf) renders all three file scopes.

## Choose the destination

| Function | CLI file | Settings honored by the CLI |
| --- | --- | --- |
| `cli_config` | `~/.autohand/config.json` or an explicit `--config` / `AUTOHAND_CONFIG` path | Full user configuration |
| [cli_workspace_config](cli_workspace_config.md) | `<workspace>/.autohand/config.json` | Shared hooks and MCP definitions |
| [cli_project_settings](cli_project_settings.md) | `<workspace>/.autohand/settings.local.json` | Personal workspace overrides, including the selected model and permission rules |

When a user also has a TOML or YAML configuration, the CLI checks for competing configuration files. Render into a fresh directory to test a migration. Review the resulting changes before adopting it as the active configuration. The global and workspace `config.json` files have different scopes even though they have the same filename.

## Supply settings

Use the CLI's camelCase spellings, ordinary HCL objects for sections and dictionaries, and lists for ordered values. Preserve array order for hooks, command arguments, and UI sections. A Terraform set has no caller-defined order. Leave absent fields out of the object to let the CLI supply runtime defaults. Null is a JSON value and must be supported by the target field. To compositionally override part of a nested object, merge that object explicitly because Terraform's built-in `merge` operates one level at a time.

The contract contains the 48 declared user fields and the additional persisted `pluginDir` read by the CLI tool registry. The checked JSON Schema lists their nested properties, enums, lists, and dynamic dictionaries. The CLI reference describes what the settings do. [Machine-readable schema](../../internal/cliconfig/config.schema.json) · [Pinned CLI reference](https://github.com/autohandai/code-cli/blob/40834c52e693471ff2db2304472fafa19c6598c7/docs/config-reference.md)

| Area | Top-level keys |
| --- | --- |
| Provider selection and endpoints | `provider`, `autohandai`, `anthropic`, `azure`, `bedrock`, `blueprintLocal`, `cerebras`, `customProviders`, `deepseek`, `extensionProviders`, `llamacpp`, `llmgateway`, `mlx`, `nvidia`, `ollama`, `openai`, `openrouter`, `sakana`, `vertexai`, `xai`, `zai` |
| Agent behavior | `agent`, `automode`, `externalAgents`, `features`, `permissions`, `profiles`, `sessions`, `teams`, `tools` |
| User and workspace | `api`, `auth`, `autohandaiSwitchPromptShown`, `chrome`, `communitySkills`, `hooks`, `mcp`, `network`, `pluginDir`, `search`, `shell`, `skills`, `ui`, `workspace` |
| Sharing and observability | `autoReport`, `share`, `sync`, `telemetry`, `traces` |

A named profile patches the base configuration by leaf. Values inherited from the base satisfy fields its profile omits. A profile cannot define another profile or change authentication. Trusted extension providers can retain their own extra JSON fields. Custom providers must declare an ID matching their map key. The renderer also accepts the CLI's old flat OpenRouter file identified by `api_key` and the older event-keyed hook syntax. It preserves the input shape, including old flat keys left in a file alongside modern provider sections. The CLI gives a recognized modern provider section precedence over the historical key. The CLI owns any migration when it loads the file.

The schema is generated from the CLI source at `40834c52` and includes the options in release `v0.9.13`. That release supports `posix`, `cmd`, and `powershell` for `shell.dialect`. The subsequent CLI source also accepts `fish`. Supply `shell.executable` when setting a dialect. Environment flags, filesystem checks, account entitlements, workspace trust, and provider availability take effect when the CLI runs. [CLI source](https://github.com/autohandai/code-cli/blob/40834c52e693471ff2db2304472fafa19c6598c7/src/config.ts) · [v0.9.13 release source](https://github.com/autohandai/code-cli/blob/v0.9.13/src/config.ts)

## Bring an existing file under management

For JSON, pass `jsondecode(file(var.config_path))` as the argument. For YAML in Terraform's supported YAML subset, use `yamldecode(file(var.config_path))`. Convert TOML using your existing TOML tooling before passing the resulting object to Terraform. Review the first plan, including any credentials already present in the file.

To deliver a file through Terraform, pass the rendered string to the local provider's `local_sensitive_file.content`, with an explicit managed filename and `file_permission = "0600"`. That resource owns the file lifecycle, including deletion on destroy. An output by itself records a value in Terraform state. For a one-time installation into a new directory, apply the example and run the following commands on the CLI host.

```sh
umask 077
config_dir=$(mktemp -d)
terraform output -raw cli_config_json > "$config_dir/config.json"
export AUTOHAND_CONFIG="$config_dir/config.json"
```

A config can include provider tokens, auth data, MCP headers, environment values, or shell commands. Prefer CLI-supported environment variables or the user's normal account login. A sensitive Terraform output hides values in routine CLI display, but state, saved plans, generated files, and `terraform output -raw` can contain the full document. Protect those destinations and commit only configurations designed for sharing. Terraform can echo an offending HCL expression in diagnostics, even when the function reports only a field path. The function never resolves secret references or substitutes environment variables.

## Troubleshooting

- An unknown-field error identifies a spelling, a field from a different CLI scope, or a version mismatch. Compare against the pinned schema.
- An MCP server using `stdio` needs a command. An `http` or `sse` server needs a URL. Rendering validates the configuration without opening a connection.
- Unknown Terraform inputs defer the result until the inputs become known. Once Terraform has them, an unchanged configuration renders the same JSON.
- A hosted Coding Agent settings profile synchronizes a catalog-backed subset of account settings. A local configuration file can include machine-specific paths, plugins, credentials and process settings. Create a hosted profile only for values its API exposes.

## Verify the contract from source

The provider embeds the schema. End users need only Terraform and the installed provider. To regenerate the schema, use a checkout of the pinned CLI revision with its dependencies installed by Bun. Run these commands from the provider repository.

```sh
node scripts/generate-cli-schema.mjs "$CLI_CHECKOUT" > candidate.schema.json
cmp candidate.schema.json internal/cliconfig/config.schema.json
sh scripts/test-cli-config.sh "$CLI_CHECKOUT"
```

The smoke test builds the local provider, initializes a private Terraform mirror and renders all three documents. It loads them with the real CLI and verifies that a personal model override wins while an untrusted repository's MCP server remains inactive. It requires Go, Terraform, and Bun. It uses a temporary config directory and does not need Autohand credentials.
