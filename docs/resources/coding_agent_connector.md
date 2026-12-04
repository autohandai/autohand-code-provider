# autohand_coding_agent_connector

Manage an MCP connector that Autohand Code clients can synchronize from one account. An HTTP connector identifies a server URL. A stdio connector identifies an executable and its ordered arguments on each client device. Terraform updates account configuration. The device must have the executable and synchronize the change before it can use the connector.

```hcl
resource "autohand_coding_agent_connector" "search" {
  name               = "Internal search"
  transport          = "http"
  url                = "https://search.example.com/mcp"
  credential_env     = "SEARCH_MCP_HEADERS"
  credential_version = 1
}
```

Inject `SEARCH_MCP_HEADERS` into the Terraform process using your CI secret store. Its value is a JSON object such as `{"Authorization":"Bearer <token>"}`. Code clients receive these credentials when they synchronize. The provider uses the redacted management endpoint and never reads stored credential values.

| Field | Type | Meaning |
| --- | --- | --- |
| `name` | string | Required. Unique within this account, ignoring case, with a limit of 80 UTF-16 code units. |
| `transport` | string | Required. Choose `http` or `stdio`. |
| `url` | string | Required for HTTP. Use HTTPS or loopback HTTP. Keep tokens out of URLs, including path and query strings. |
| `command` | string | Required for stdio. Devices must be able to launch this executable. |
| `args` | list of string | Optional for stdio, up to 64 arguments. Each argument is public metadata. Use credential variables for sensitive values. |
| `enabled` | bool | Defaults to true. Set false to disable the connector while retaining its configuration. |
| `credential_env` | string | Environment variable **name**. The Terraform process reads its nonempty JSON object when setting credentials. Keys name HTTP headers for HTTP connectors or environment variables for stdio connectors. |
| `credential_version` | number | Supply a positive integer with `credential_env`. Change it when the secret value changes. Terraform cannot detect a rotation by inspecting the remote value. |
| `clear_credentials` | bool | Defaults to false. Set true and omit both credential inputs to remove every stored key. |
| `id`, `account_id` | string | Computed connector and account identifiers. |
| `revision` | number | Computed revision at which this connector last changed. |
| `has_credentials` | bool | Computed indication that the service holds credentials. |

Creating, updating, and deleting connectors requires `account:update`. Reading the inventory requires `account:read`.

## Rotate or clear credentials

The server merges supplied keys. Updating one key preserves every omitted key. Leave the credential inputs unset to preserve existing credentials on ordinary updates, including updates to imported connectors. Set `credential_env` and `credential_version` to supply credentials, then increment the version to rotate them. If all credentials disappear while these options are configured, Terraform proposes restoring them from the named environment variable. The provider can observe presence but cannot detect changes to individual keys, so rotate the version when your secret store changes.

To remove an individual key, clear the whole credential map in one apply, then supply only the remaining keys in the next apply. The connector has no credentials between those operations. Use `enabled = false` during the change if your clients require uninterrupted authenticated requests.

## Change the destination

Treat the transport, URL, command, and ordered arguments as a single destination. For a connector with stored credentials:

1. Keep its original destination, remove `credential_env` and `credential_version`, and apply `clear_credentials = true`.
2. Change the destination with the credential inputs still omitted and apply. The provider clears credentials in the retarget request even if the preceding read reported none.
3. To attach credentials for the new destination, set `clear_credentials = false`, set the new credential environment variable and version, and apply.

The provider compares the last observed per-connector revision before updating or deleting. The API accepts unconditional writes. Use one writer per connector because concurrent Console or Terraform changes between the final read and the write can overwrite one another. For a create with an uncertain outcome, list the connectors and import the resulting ID before retrying.

## Import a connector

```shell
terraform import autohand_coding_agent_connector.search ACCOUNT_ID/CONNECTOR_ID
terraform plan
```

Import reads public configuration and credential presence. The operator supplies secret references only when they intend to rotate credentials. To find the connector ID and check client synchronization, read the [account connector inventory](../data-sources/coding_agent_connectors.md).
