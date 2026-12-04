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

resource "autohand_account_skill" "review" {
  name         = "review-checklist"
  description  = "Review changes to a public SDK."
  instructions = trimspace(file("${path.module}/review.md"))
}

output "skill_id" {
  value = autohand_account_skill.review.id
}
