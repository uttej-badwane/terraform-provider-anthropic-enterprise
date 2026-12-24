resource "anthropic_organization_webhook" "key_alerts" {
  url  = "https://hooks.example.com/anthropic"
  name = "Key and storage alerts"
  enabled_events = [
    "external_key.failed",
    "external_key.recovered",
    "external_storage.failed",
    "external_storage.recovered",
  ]
}
