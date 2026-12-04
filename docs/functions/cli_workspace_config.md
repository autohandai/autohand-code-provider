# cli_workspace_config

`provider::autohand::cli_workspace_config(configuration)` renders the shared `<workspace>/.autohand/config.json` as JSON. Use this file to distribute hooks or MCP servers to the people opening a repository. Supported top-level fields are `hooks` and `mcp`. Both accept the same nested options as the [user configuration](cli_config.md). Terraform reports an error for settings the shared workspace loader would ignore.

```hcl
locals {
  workspace_config = provider::autohand::cli_workspace_config({
    mcp = {
      servers = [{
        name      = "handbook"
        transport = "http"
        url       = "https://handbook.example.com/mcp"
      }]
    }
  })
}
```

Rendering does not grant trust to a workspace. The CLI checks the workspace fingerprint before it uses executable integrations. Keep credentials on the user's machine and review hook commands and server definitions before promoting them into shared configuration. See the [three-scope example](../../examples/cli-config/main.tf) and [CLI loader](https://github.com/autohandai/code-cli/blob/40834c52e693471ff2db2304472fafa19c6598c7/src/config.ts).
