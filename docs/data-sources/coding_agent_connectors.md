# autohand_coding_agent_connectors

List the pinned account's MCP connectors and the latest aggregate synchronization report. This data source requires `account:read`.

```hcl
data "autohand_coding_agent_connectors" "team" {}

output "connector_ids" {
  value = { for c in data.autohand_coding_agent_connectors.team.connectors : c.name => c.id }
}
```

The data source returns `account_id`, the current collection `revision`, `synced_device_count`, `last_applied_at`, and a `connectors` list. The count includes devices that acknowledged **any** revision. The timestamp is null until the first application. These fields cannot establish that every device has applied the latest revision.

Each entry exposes `id`, `name`, `transport`, `url`, `command`, `args`, `enabled`, `revision`, and `has_credentials`. HTTP entries have null `command` and empty `args`; stdio entries have null `url`. Credential values stay on the service. Add `depends_on` pointing to a managed connector when an output must reflect changes applied in the same Terraform run.
