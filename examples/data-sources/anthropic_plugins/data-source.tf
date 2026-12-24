data "anthropic_plugins" "all" {}

output "member_owned" {
  value = [for p in data.anthropic_plugins.all.plugins : p.name if p.owner_type == "user"]
}
