# autohand_sandbox_member_policy

Set a cloud sandbox override for one existing active team member. Updating the override requires the same full-access administrator or owner privileges as the [account policy](sandbox_policy.md).

```hcl
resource "autohand_sandbox_member_policy" "reviewer" {
  user_id          = var.member_user_id
  enabled          = true
  concurrent_limit = 1
  depends_on       = [autohand_sandbox_policy.team]
}
```

| Attribute | Type | Behavior |
| --- | --- | --- |
| `user_id` | string | Required active user ID, taken from the team roster. Changing it replaces the Terraform binding. The previous member keeps their last policy. |
| `enabled` | bool | Required member admission switch, subject to account policy and entitlement. |
| `concurrent_limit` | number | Optional integer from 1 to the configured account ceiling (maximum 10). Omit to inherit the team default. |
| `account_id` | string | Computed. Team account owning the override. |

The example explicitly orders the override after the account policy so the provider can verify the requested limit against the updated account cap. To reset the override, apply `enabled = true` with the limit omitted. Destroy releases Terraform ownership and preserves the current override. If an administrator removes the member, refresh removes the binding from state. Reapplying requires an active member.

```sh
terraform import autohand_sandbox_member_policy.reviewer "$AUTOHAND_ACCOUNT_ID/$MEMBER_USER_ID"
```

As with the account policy, Console reports a member limit clipped to the current account ceiling. Changes to the account cap can surface a previously hidden, higher limit.
