data "anthropic_telemetry_destinations" "all" {}

output "disabled_destinations" {
  value = [for d in data.anthropic_telemetry_destinations.all.destinations : d.id if !d.enabled]
}
