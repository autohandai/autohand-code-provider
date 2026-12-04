terraform {
  required_version = ">= 1.8.0"
  required_providers {
    autohand = {
      source  = "autohandai/autohand"
      version = "0.2.0"
    }
  }
}

locals {
  defaults = {
    provider   = "autohandai"
    autohandai = { plan = "cloud", model = "fantail", authMode = "account" }
    ui         = { autoConfirm = false, renderMarkdown = true }
    shell      = { env = { inherit = "essential" } }
  }
  project = {
    profiles = { review = { autohandai = { model = "moa" } } }
    mcp = {
      servers = [{
        name      = "handbook"
        transport = "http"
        url       = "https://handbook.example.com/mcp"
      }]
    }
  }
}

output "cli_config_json" {
  description = "User configuration for an Autohand CLI installation."
  value       = provider::autohand::cli_config(merge(local.defaults, local.project))
  sensitive   = true
}

output "workspace_config_json" {
  description = "Shared workspace overlay for .autohand/config.json."
  value = provider::autohand::cli_workspace_config({
    mcp = {
      enabled = true
      servers = [{
        name      = "project-docs"
        transport = "http"
        url       = "https://project-docs.example.com/mcp"
      }]
    }
  })
}

output "project_settings_json" {
  description = "Personal overrides for .autohand/settings.local.json."
  value = provider::autohand::cli_project_settings({
    version     = 1
    model       = "moa"
    permissions = { mode = "interactive" }
  })
}
