resource "autohand_coding_agent_connector" "search" {
  name               = "Internal search"
  transport          = "http"
  url                = "https://search.example.com/mcp"
  credential_env     = "SEARCH_MCP_HEADERS"
  credential_version = 1
}

resource "autohand_coding_agent_connector" "local_index" {
  name      = "Local index"
  transport = "stdio"
  command   = "local-index-mcp"
  args      = ["serve"]
}

data "autohand_coding_agent_connectors" "account" {
  depends_on = [autohand_coding_agent_connector.search, autohand_coding_agent_connector.local_index]
}

output "connector_revision" {
  value = data.autohand_coding_agent_connectors.account.revision
}
