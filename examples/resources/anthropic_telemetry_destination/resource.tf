variable "otel_token" {
  type      = string
  sensitive = true
}

resource "anthropic_telemetry_destination" "honeycomb" {
  display_name = "Honeycomb"
  endpoint_url = "https://api.honeycomb.io"

  # Write-only: sent to the API, never stored in state. Change
  # headers_version after rotating the token to send it again.
  headers         = { "x-honeycomb-team" = var.otel_token }
  headers_version = "2026-12"

  workspaces_type = "include"
  workspace_ids   = ["wrkspc_01ExampleWorkspace000000"]
  content_mode    = "metadata_only"
}
