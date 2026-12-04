# autohand_coding_agent_settings_profile

Manage a named set of Autohand Code CLI preferences for one user in one account. The profile belongs to the user who owns the API key. A teammate using the same account has a separate collection of profiles.

```hcl
resource "autohand_coding_agent_settings_profile" "review" {
  name = "Code review"
  settings_json = jsonencode({
    "ui.theme"            = "dark"
    "ui.showThinking"     = true
    "agent.maxIterations" = 30
  })
  is_default = true
}

output "review_profile_id" {
  value = autohand_coding_agent_settings_profile.review.id
}
```

| Attribute | Type | Behavior |
| --- | --- | --- |
| `name` | string | Required. Use 1–80 characters. Names are unique per account and user, ignoring case. |
| `settings_json` | string | Required. Use `jsonencode` on a nonempty object. Keys come from the Coding Agent settings catalog. Values are booleans, numbers, or strings as specified by each key. |
| `is_default` | bool | Optional. Defaults to `false`. Setting it to `true` clears the previous default for the same user in the same account. |
| `id` | string | Computed. The server-assigned profile identifier. |
| `account_id` | string | Computed. The account selected in the provider configuration. |
| `user_id` | string | Computed. The authenticated user who owns the profile. |

The API accepts up to ten profiles per user and account. Use one default across all configurations that manage the same user's profiles. A profile contains portable CLI preferences. Keep tokens, connector credentials, and other secrets out of its settings. Terraform records the settings in state. Numeric values must survive the API's JSON number conversion without rounding. For example, `30` and `0.5` both round-trip.

## Import an existing profile

Use the account ID, user ID, and profile ID in that order. Configure the provider with a key belonging to the same user and account.

```shell
terraform import autohand_coding_agent_settings_profile.review ACCOUNT_ID/USER_ID/PROFILE_ID
terraform plan
```

The account API returns the saved profiles, their IDs, and the settings catalog from `GET /v1/coding-agent/settings-profiles`. Send your API key in the `X-API-Key` header and the same account ID in `X-Autohand-Account-Id`. The `profile.id` field from `GET /v1/profile` identifies the current user.

## Drift and recovery

Terraform refreshes the profile by its ID. A successful list that omits the ID removes it from state during refresh. If the user's identity changes, refresh returns an error so you can restore the original credentials. A change to the name, settings, or default status between plan and apply requires a new plan. The profile API uses last-writer-wins updates, so coordinate writes to the same profile across configurations and the Console.

After an interrupted create, list the profiles in that same account and user context. If the named profile exists, import its ID and refresh. A duplicate name or the ten-profile limit returns HTTP 409. Destroy removes the selected profile. Removing the default leaves the user without a default until they choose another.
