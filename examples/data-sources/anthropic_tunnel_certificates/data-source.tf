data "anthropic_tunnel_certificates" "internal" {
  provider  = anthropic.tunnels
  tunnel_id = "tnl_01ExampleTunnel00000000000"
}

output "certificate_expiry" {
  value = { for c in data.anthropic_tunnel_certificates.internal.certificates : c.id => c.expires_at }
}
