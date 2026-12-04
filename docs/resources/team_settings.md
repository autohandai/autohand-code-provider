# autohand_team_settings

Manage the public-profile policy for an existing team account. All team members can read the setting. Updating it requires the team's owner and an account with full access.

```hcl
resource "autohand_team_settings" "privacy" {
  public_profiles_allowed = false
}
```

The required boolean `public_profiles_allowed` enables or disables public profiles for team members. The computed `account_id` identifies the team. First apply sets the requested value on the existing account. Destroy relinquishes ownership and preserves the policy.

```sh
terraform import autohand_team_settings.privacy "$AUTOHAND_ACCOUNT_ID"
```

Account settings writes have no server-side revision precondition. The provider checks the last observed value immediately before updating. Coordinate owners across Terraform state files and Console to avoid simultaneous edits.
