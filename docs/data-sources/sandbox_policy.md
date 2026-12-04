# autohand_sandbox_policy

Read sandbox eligibility and the effective configured limits for the provider's account.

```hcl
data "autohand_sandbox_policy" "current" {}

output "plan_allowance" {
  value = data.autohand_sandbox_policy.current.plan_concurrent_limit
}
```

All attributes are computed. `account_id` identifies the selected account. `plan` is the sandbox entitlement tier, or null when the account has none. `eligible` describes the current account and billing eligibility. `can_manage` indicates whether this user can edit the policy. `enabled` is the configured account switch. `plan_concurrent_limit` is the plan allowance, `concurrent_limit` is the account ceiling capped to the plan, and `member_concurrent_limit` is the optional default per team member. `max_session_minutes` gives the maximum duration of one session. Data source reads leave the policy unchanged.
