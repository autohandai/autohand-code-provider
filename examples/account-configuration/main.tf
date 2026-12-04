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

variable "member_user_id" {
  type        = string
  description = "An existing active member of the selected team account."
}

data "autohand_sandbox_policy" "current" {}

resource "autohand_team_settings" "privacy" {
  public_profiles_allowed = false
}

resource "autohand_sandbox_policy" "team" {
  enabled                 = true
  concurrent_limit        = 4
  member_concurrent_limit = 2
}

resource "autohand_sandbox_member_policy" "reviewer" {
  user_id          = var.member_user_id
  enabled          = true
  concurrent_limit = 1
  depends_on       = [autohand_sandbox_policy.team]
}

output "plan_concurrent_limit" {
  value = data.autohand_sandbox_policy.current.plan_concurrent_limit
}
