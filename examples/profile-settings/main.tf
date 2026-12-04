terraform {
  required_version = ">= 1.5"

  required_providers {
    autohand = {
      source  = "autohandai/autohand"
      version = "= 0.2.0"
    }
  }
}

provider "autohand" {}

data "autohand_coding_agent_settings_catalog" "current" {}

output "supported_locales" {
  value = data.autohand_coding_agent_settings_catalog.current.entries["ui.locale"].options
}

output "profile_id" {
  value = autohand_coding_agent_settings_profile.review.id
}
