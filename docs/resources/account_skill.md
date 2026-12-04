# autohand_account_skill

An account skill gives Autohand clients a named set of instructions. Terraform manages the account library entry. Clients pick up library changes through their normal sync cycle.

| Attribute | Type | Behavior |
| --- | --- | --- |
| `name` | string | Required. Start with a lowercase letter or digit. Use up to 100 lowercase letters, digits, periods, underscores, or hyphens. Names must be unique within the account. |
| `description` | string | Required. A nonempty summary of up to 1,024 UTF-16 code units. |
| `instructions` | string | Required. A nonempty body of up to 100,000 UTF-16 code units. Use `trimspace(file(...))` with Markdown files because the API trims surrounding whitespace. |
| `enabled` | bool | Defaults to `true`. Set to `false` to keep the entry and disable it for synced clients. |
| `source` | string | Defaults to `custom`. Use `registry` and a `registry_id` to record the entry's origin. |
| `registry_id` | string | Required with `source = "registry"`. Uses the same syntax as `name`. |
| `id` | string | Computed server ID. Renaming the skill retains this ID. |
| `account_id` | string | Computed account that owns the entry. |

## Import a skill

List the account library with the same account and API key that Terraform will use. This example prints identifiers and names.

```sh
curl -fsS https://api.autohand.ai/v1/skill-library \
  -H "X-API-Key: $AUTOHAND_API_KEY" \
  -H "X-Autohand-Account-Id: $AUTOHAND_ACCOUNT_ID" |
  jq -r '.skills[] | [.id, .name] | @tsv'
```

Declare the resource in your configuration, substitute the matching ID, and review the resulting plan.

```sh
terraform import autohand_account_skill.review "$AUTOHAND_ACCOUNT_ID/$SKILL_ID"
terraform plan
```

## Reconciliation

A refresh reads an atomic library snapshot and looks up the entry by ID. If an external editor changed a field before the plan, the plan shows the difference. Before an update or destroy, the provider reads the current target again and compares it with the reviewed state. It sends the snapshot revision with the mutation. A conflicting write returns HTTP 409. Run a fresh plan before applying again.

A successful snapshot that omits the ID lets Terraform remove a missing entry from state. If a create loses its acknowledgement, list the library, match the entry, and import it. Creating the same name twice returns a conflict.

The API permits up to 500 skills per account and a combined instruction limit. Terraform stores instruction text in plans and state. Restrict access to both artifacts and keep credentials out of skill content.
