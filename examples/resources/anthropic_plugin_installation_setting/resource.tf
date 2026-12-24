resource "anthropic_plugin_installation_setting" "everyone" {
  plugin_id               = anthropic_plugin.release_notes.id
  target                  = "organization"
  installation_preference = "available"
}

resource "anthropic_plugin_installation_setting" "engineering" {
  plugin_id               = anthropic_plugin.release_notes.id
  target                  = "rbac_group_01ExampleGroup000000000"
  installation_preference = "required"
}
