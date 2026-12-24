# The directory holds .claude-plugin/plugin.json plus the plugin's skills,
# commands and agents. A change to any file uploads a new version.
resource "anthropic_plugin" "release_notes" {
  source_dir    = "${path.module}/plugins/release-notes"
  release_notes = "Groups changes by area."
}
