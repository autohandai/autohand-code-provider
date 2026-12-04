# autohand_coding_agent_settings_profiles

List the authenticated user's saved CLI settings profiles in the pinned account. The data source returns `account_id`, `user_id`, the server's profile `limit`, and a `profiles` list. Each entry contains `id`, `name`, `is_default`, and `settings_json`. Use `jsondecode(profile.settings_json)` to inspect its typed preferences.

```hcl
data "autohand_coding_agent_settings_profiles" "mine" {}

output "import_ids" {
  value = {
    for p in data.autohand_coding_agent_settings_profiles.mine.profiles :
    p.name => join("/", [
      data.autohand_coding_agent_settings_profiles.mine.account_id,
      data.autohand_coding_agent_settings_profiles.mine.user_id,
      p.id
    ])
  }
}
```

Use the output to import an existing [settings profile](../resources/coding_agent_settings_profile.md). A teammate in the same account will see their own list when they supply their API key.
