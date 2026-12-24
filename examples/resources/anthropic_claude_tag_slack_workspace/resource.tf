resource "anthropic_claude_tag_slack_workspace" "main" {
  slack_workspace_id = "T0123ABCD"
  guest_policy       = "restrict"
  model              = "claude-opus-5-6"
  instructions       = "Answer in the thread, and link sources."
}
