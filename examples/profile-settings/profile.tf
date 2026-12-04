resource "autohand_coding_agent_settings_profile" "review" {
  name       = "Team review preferences"
  is_default = false
  settings = {
    ui = {
      theme                        = "dark"
      locale                       = "en"
      auto_confirm                 = false
      silent_tool_output           = false
      show_thinking                = true
      terminal_bell                = true
      check_for_updates            = true
      show_completion_notification = true
      completion_report_enabled    = true
      prompt_suggestions           = true
      mouse_composer_cursor        = true
      activity_verbs_enabled       = true
      activity_symbol              = "✳"
      status_line                  = "Ready"
      update_check_interval        = 24
    }
    agent = {
      max_iterations       = 100
      enable_request_queue = true
      idle_logout_enabled  = true
      session_retry_limit  = 3
      session_retry_delay  = 1000
      debug                = false
    }
    sessions = {
      awareness = "warn"
    }
    permissions = {
      mode             = "interactive"
      remember_session = true
    }
    network = {
      max_retries = 3
      timeout     = 30000
      retry_delay = 1000
    }
    telemetry = {
      enabled = false
    }
    auto_report = {
      enabled = true
    }
    automode = {
      max_iterations      = 50
      max_runtime         = 120
      max_cost            = 10
      checkpoint_interval = 5
      use_worktree        = true
    }
    teams = {
      enabled       = true
      teammate_mode = "auto"
      max_teammates = 5
    }
    search = {
      provider = "google"
    }
  }
}
