# autohand_sandbox_policy

Configure sandbox admission and concurrency for the selected account. The account owner or an admin needs full access to an active account and `limits:write`. The service applies entitlement, billing and account restrictions to every new admission.

```hcl
resource "autohand_sandbox_policy" "team" {
  enabled                 = true
  concurrent_limit        = 4
  member_concurrent_limit = 2
}
```

| Attribute | Type | Behavior |
| --- | --- | --- |
| `enabled` | bool | Required. Account-wide sandbox admission switch. |
| `concurrent_limit` | number | Optional integer, 1–10, bounded by the current plan. Omitting it selects plan inheritance. |
| `member_concurrent_limit` | number | Optional team-only default, 1–10, bounded by the account limit. Omit it to clear an existing default. |
| `account_id` | string | Computed. Account owning the policy. |

First apply adopts and updates the account's existing policy. Destroy preserves its current values. To use the service default for a managed cap, remove that argument and apply before destroying. Disabling the admission switch keeps the configured caps.

Import with the account ID. Refresh reads the limits visible in Console. The service reports an inherited account cap and an explicitly configured cap equal to the plan limit as the same value. On import the provider represents that value as inherited. The API also clips caps to current plan or account limits. A hidden larger cap can reappear if the plan or account cap later increases. Read the next plan before applying a subsequent change.

```sh
terraform import autohand_sandbox_policy.team "$AUTOHAND_ACCOUNT_ID"
```

Manage each member's override with [autohand_sandbox_member_policy](sandbox_member_policy.md). Use a single writer for each policy. The API accepts unconditional patches. Terraform checks for interim changes before a write, and a concurrent edit can still occur during that request.
