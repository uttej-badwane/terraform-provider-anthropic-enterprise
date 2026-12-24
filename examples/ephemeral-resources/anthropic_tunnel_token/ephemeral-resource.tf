ephemeral "anthropic_tunnel_token" "internal" {
  provider  = anthropic.tunnels
  tunnel_id = anthropic_tunnel.internal.id
}

# Pass the token to a write-only attribute, so it never reaches state.
resource "aws_secretsmanager_secret_version" "tunnel_token" {
  secret_id                = "example-tunnel-token"
  secret_string_wo         = ephemeral.anthropic_tunnel_token.internal.token
  secret_string_wo_version = 1
}
