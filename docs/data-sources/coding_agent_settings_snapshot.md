# autohand_coding_agent_settings_snapshot

Read the latest configuration snapshot a Code device published for the API key's user in the configured account. The server retains one latest report per user and account. Terraform reads it without registering a client, publishing a report, or acknowledging device synchronization.

```hcl
data "autohand_coding_agent_settings_snapshot" "latest" {}

output "reporting_device" {
  value = data.autohand_coding_agent_settings_snapshot.latest.device_id
}
```

The data source returns `account_id`, `user_id`, and `present`. Before a device has reported, `present` is false and `device_id`, `schema_version`, `updated_at`, `settings_json`, and `config_json` are null. After a report, `settings_json` encodes the device's settings records and `config_json` encodes its configuration object. Decode either with `jsondecode` after checking `present`. Both fields are marked sensitive and stored in Terraform state. Restrict access to your state backend.
