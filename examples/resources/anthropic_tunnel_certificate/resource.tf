resource "anthropic_tunnel_certificate" "internal_ca" {
  provider           = anthropic.tunnels
  tunnel_id          = anthropic_tunnel.internal.id
  ca_certificate_pem = file("${path.module}/internal-ca.pem")
}
