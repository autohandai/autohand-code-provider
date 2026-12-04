# autohand_coding_agent_settings_catalog

Read the portable settings that the Autohand account API accepts for a Coding Agent profile. Terraform requests the catalog from the selected account's settings-profiles endpoint. The data source takes no arguments.

```hcl
data "autohand_coding_agent_settings_catalog" "current" {}

locals {
  locales = data.autohand_coding_agent_settings_catalog.current.entries["ui.locale"]
  retries = data.autohand_coding_agent_settings_catalog.current.entries["network.maxRetries"]
}

output "supported_locales" {
  value = local.locales.options
}

output "default_network_retries" {
  value = jsondecode(local.retries.default_json)
}
```

The `entries` map uses the dotted API key, such as `agent.maxIterations`. Its values expose the following attributes.

| Attribute | Meaning |
| --- | --- |
| `type` | API type, currently `boolean`, `number`, `string`, or `enum`. |
| `label`, `description`, `category` | Human-readable metadata returned by the service. |
| `options` | Ordered enum choices. Other settings return an empty list. |
| `option_labels` | Available display labels keyed by enum value. Other entries return an empty map. |
| `allow_custom_value` | Whether this setting accepts custom enum strings. For example, the theme can refer to a local device theme. |
| `default_json` | The service default encoded as JSON. The attribute is null when the API publishes no default. Use `jsondecode` to retain booleans and numbers. |
| `terraform_path` | Path in this provider's typed profile schema, such as `settings.agent.max_iterations`. A null path means that the running provider has no typed attribute for that API setting. |

The provider ships a static typed schema so editors and `terraform validate` can inspect a profile before making an API call. This data source reports the live API catalog. Use a profile's `settings_json` argument for a catalog addition until you upgrade to a provider that exposes its typed attribute. [Profile resource](../resources/coding_agent_settings_profile.md)
