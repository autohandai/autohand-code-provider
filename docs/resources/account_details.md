# autohand_account_details

Set the display name and slug of the account selected by the provider. The account already exists. Applying this resource adopts its settings. Destroying it releases Terraform ownership and leaves both values intact.

```hcl
resource "autohand_account_details" "team" {
  name = "Platform Engineering"
  slug = "platform-engineering"
}
```

| Attribute | Type | Behavior |
| --- | --- | --- |
| `name` | string | Required. Display name, 1–120 characters. |
| `slug` | string | Optional. Use 3–60 lowercase ASCII letters, digits and internal hyphens. Omitting the field explicitly clears the slug. |
| `account_id` | string | Computed. Concrete ID from the provider configuration. |

The account role needs `account:update`. To adopt an existing configuration, set both desired fields to the account's current values and import with its concrete ID. Run a plan and review any rename or slug removal.

```sh
terraform import autohand_account_details.team "$AUTOHAND_ACCOUNT_ID"
terraform plan
```

Provisioning a billable account, accepting invitations, and changing membership use separate Console workflows. Terraform destroy on these account configuration resources does not cancel a subscription or revoke a member's credentials.
