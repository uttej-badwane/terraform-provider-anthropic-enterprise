data "anthropic_claude_tag_bundles" "all" {}

resource "anthropic_claude_tag_bundle_target" "support" {
  bundle_id  = one([for b in data.anthropic_claude_tag_bundles.all.bundles : b.id if b.display_name == "Support"])
  channel_id = anthropic_claude_tag_slack_channel.support.id
}
