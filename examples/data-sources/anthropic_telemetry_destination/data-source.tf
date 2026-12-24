data "anthropic_telemetry_destination" "example" {
  id = "01ExampleTelemetryDestination0"
}

output "last_delivery_error" {
  value = data.anthropic_telemetry_destination.example.last_error
}
