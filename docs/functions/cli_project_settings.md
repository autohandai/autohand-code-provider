# cli_project_settings

`provider::autohand::cli_project_settings(configuration)` renders `<workspace>/.autohand/settings.local.json` for a single user's checkout. This file takes precedence over the user's base configuration and shared workspace overlay for the settings the CLI allows it to override. Add the path to the project's ignore rules when it contains personal settings.

```hcl
locals {
  project_settings = provider::autohand::cli_project_settings({
    version   = 1
    provider  = "autohandai"
    model     = "moa"
    agent     = { subagentMaxIterations = 24 }
    telemetry = { enabled = false }
    permissions = {
      mode        = "interactive"
      denyPatterns = [{ kind = "delete_path" }]
    }
  })
}
```

The supported top-level keys are `version`, `provider`, `model`, `agent`, `network`, `telemetry`, `permissions`, `hooks`, and `mcp`. The CLI writes version 1 when saving local settings. A model override applies to the selected provider. Project permissions retain their scope when combined with user settings. A Terraform write does not grant workspace trust. Keep generated files, saved plans and state appropriately protected. [Local loader and interface](https://github.com/autohandai/code-cli/blob/40834c52e693471ff2db2304472fafa19c6598c7/src/permissions/localProjectPermissions.ts) · [Global and shared config options](cli_config.md)
