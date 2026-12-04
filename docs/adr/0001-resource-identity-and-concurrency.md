# ADR 0001 · Resource identity and concurrent updates

**Status** Accepted

## Decision

Bind provider operations to an explicit Autohand account and retain the server-assigned ID in Terraform state. Scope a coding-agent settings profile to its owning user as well. The account ID matters even when two operators use the same configuration. Their credentials can select different active accounts. A profile has a second ownership boundary because two users in the same account can have different CLI settings.

| Resource | Import ID | Write precondition |
| --- | --- | --- |
| `autohand_account_skill` | `account_id/skill_id` | Existing target still matches prior state, then the server atomically compares the account-library revision |
| `autohand_coding_agent_settings_profile` | `account_id/user_id/profile_id` | Verified account and user, then an existing target that matches prior state at the last read |

For an account skill, read the target fields and the library revision from the same snapshot. If the tracked fields changed since planning, stop before issuing the write. Otherwise send that snapshot's `expectedRevision` with PATCH or DELETE. A change to a different skill after the snapshot can legitimately cause HTTP 409. Return that conflict to Terraform so the operator can refresh, inspect the new plan, and decide what to apply.

For a settings profile, validate the caller's identity and compare the target fields with its last known state before updating or deleting it. This API exposes an unconditional write. Another caller can still change the profile between the comparison and the write. Operators who manage the same profiles from multiple places should arrange a single writer. Assign one default profile per user. Selecting a default can change another profile's `is_default` value, which the next refresh can detect.

## Recovery

A successful scoped read that omits the tracked ID establishes absence. If DELETE returns HTTP 404, take another scoped snapshot. A competing deletion can explain the response. If the ID still exists or the new read fails, report an error and keep the identity in state. A failed read leaves existence unknown. Keep the resource in state on an authentication, transport, or decoding error. Otherwise the next apply could try to recreate an existing remote object.

The server selects the ID on create. If a connection fails after the server commits but before the provider receives a usable response, verify the resource on the service. Import the existing identity before applying again. Both APIs reject duplicate names in their ownership scope. A name conflict by itself does not establish who created the object or which ID to record. After an uncertain update or delete, refresh and review the resulting plan.

## Alternatives considered

* A name-based import would make renames ambiguous and could select a different object after deletion and recreation.
* Retrying a skill conflict with a freshly fetched revision would authorize a write against state the operator never reviewed.
* A process-local lock can serialize calls inside one running provider. It cannot protect profile updates made by a separate Terraform process or the Console.

## Verification

The executable model distinguishes the skill's atomic revision check from the profile's read/write gap. It also checks scope, absence, and error handling. The Terraform CLI tests exercise actual provider processes against a loopback HTTP fixture. [Model and verification instructions](../../spec/README.md) · [Provider tests](../../internal/provider/)
