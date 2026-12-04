# autohand_registry_skill

Look up an entry in the Skilled catalog through the authenticated Autohand API. The input `id` is the catalog identifier. The data source returns `name`, `description`, and `instructions`. The API removes the skill's front matter from the instructions. Reading the catalog requires the account's `account:read` permission.

```hcl
variable "registry_skill_id" {
  type = string
}

data "autohand_registry_skill" "selected" {
  id = var.registry_skill_id
}

resource "autohand_account_skill" "selected" {
  name         = data.autohand_registry_skill.selected.name
  description  = trimspace(data.autohand_registry_skill.selected.description)
  instructions = trimspace(data.autohand_registry_skill.selected.instructions)
  source       = "registry"
  registry_id  = data.autohand_registry_skill.selected.id
}
```

Choose an ID published in Skilled. Run `terraform plan` to review the actual content before installing it. A catalog update can change the planned instructions on a later run. Keep reviewed Markdown in version control and supply it with `file` when you want to control the revision yourself.
