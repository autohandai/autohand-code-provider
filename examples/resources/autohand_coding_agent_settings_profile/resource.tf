resource "autohand_coding_agent_settings_profile" "review" {
  name = "Code review"
  settings_json = jsonencode({
    "ui.theme"            = "dark"
    "ui.showThinking"     = true
    "agent.maxIterations" = 30
  })
  is_default = true
}
