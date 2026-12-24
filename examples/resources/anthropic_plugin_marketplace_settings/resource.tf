data "anthropic_plugin_marketplaces" "all" {}

locals {
  library = one([for m in data.anthropic_plugin_marketplaces.all.marketplaces : m.id if m.source == "manual" && m.owner_type == "organization"])
}

resource "anthropic_plugin_marketplace_settings" "library" {
  marketplace_id                  = local.library
  default_installation_preference = "not_available"
}
