data "anthropic_organization_webhooks" "all" {}

output "disabled_webhooks" {
  value = [for w in data.anthropic_organization_webhooks.all.webhooks : w.name if !w.enabled]
}
