# Tunnels take a token with the workspace:manage_tunnels scope, so they get
# their own provider alias.
provider "anthropic" {
  alias       = "tunnels"
  oauth_token = var.tunnels_token
}

variable "tunnels_token" {
  type      = string
  sensitive = true
}

resource "anthropic_tunnel" "internal" {
  provider     = anthropic.tunnels
  display_name = "Internal MCP servers"
}

output "tunnel_domain" {
  value = anthropic_tunnel.internal.domain
}
