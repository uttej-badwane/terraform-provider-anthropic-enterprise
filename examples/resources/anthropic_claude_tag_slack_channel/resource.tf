resource "anthropic_claude_tag_slack_channel" "support" {
  slack_workspace_id = "T0123ABCD"
  slack_channel_id   = "C0123ABCD"
  reply_mode         = "thread"
  instructions       = "Triage support questions. Escalate billing issues."
}
