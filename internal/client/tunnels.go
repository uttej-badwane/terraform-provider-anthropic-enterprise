package client

import (
	"context"
	"net/url"
)

// BetaTunnels is the beta header for /v1/tunnels.
const BetaTunnels = "mcp-tunnels-2026-06-22"

var betaTunnels = withBeta(BetaTunnels)

// Tunnel is an MCP tunnel.
type Tunnel struct {
	ID          string  `json:"id"`
	ArchivedAt  *string `json:"archived_at"`
	CreatedAt   string  `json:"created_at"`
	DisplayName *string `json:"display_name"`
	Domain      string  `json:"domain"`
	Type        string  `json:"type"`
}

// TunnelCertificate is a CA certificate registered on a tunnel.
type TunnelCertificate struct {
	ID          string  `json:"id"`
	ArchivedAt  *string `json:"archived_at"`
	CreatedAt   string  `json:"created_at"`
	ExpiresAt   *string `json:"expires_at"`
	Fingerprint string  `json:"fingerprint"`
	TunnelID    string  `json:"tunnel_id"`
	Type        string  `json:"type"`
}

// TunnelToken is a tunnel's connector token.
type TunnelToken struct {
	ID          string `json:"id"`
	TunnelToken string `json:"tunnel_token"`
	Type        string `json:"type"`
}

func tunnelPath(id string) string { return "/v1/tunnels/" + url.PathEscape(id) }

// ListTunnels lists tunnels, archived ones only when asked.
func (c *Client) ListTunnels(ctx context.Context, includeArchived bool) ([]Tunnel, error) {
	return listToken[Tunnel](ctx, c, CredOAuth, "/v1/tunnels", archivedQuery(includeArchived), betaTunnels)
}

// CreateTunnel provisions a tunnel with a fresh hostname. Not idempotent.
func (c *Client) CreateTunnel(ctx context.Context, displayName *string) (*Tunnel, error) {
	var out Tunnel
	body := map[string]*string{"display_name": displayName}
	if err := c.create(ctx, CredOAuth, "/v1/tunnels", body, &out, betaTunnels); err != nil {
		return nil, err
	}
	return &out, nil
}

// GetTunnel returns one tunnel.
func (c *Client) GetTunnel(ctx context.Context, id string) (*Tunnel, error) {
	var out Tunnel
	if err := c.get(ctx, CredOAuth, tunnelPath(id), nil, &out, betaTunnels); err != nil {
		return nil, err
	}
	return &out, nil
}

// ArchiveTunnel archives a tunnel and its certificates. Irreversible.
func (c *Client) ArchiveTunnel(ctx context.Context, id string) (*Tunnel, error) {
	var out Tunnel
	if err := c.post(ctx, CredOAuth, tunnelPath(id)+"/archive", nil, &out, betaTunnels); err != nil {
		return nil, err
	}
	return &out, nil
}

// RevealTunnelToken returns the tunnel's current connector token.
func (c *Client) RevealTunnelToken(ctx context.Context, id string) (*TunnelToken, error) {
	var out TunnelToken
	if err := c.post(ctx, CredOAuth, tunnelPath(id)+"/reveal_token", nil, &out, betaTunnels); err != nil {
		return nil, err
	}
	return &out, nil
}

// ListTunnelCertificates lists a tunnel's certificates.
func (c *Client) ListTunnelCertificates(ctx context.Context, tunnelID string, includeArchived bool) ([]TunnelCertificate, error) {
	return listToken[TunnelCertificate](ctx, c, CredOAuth, tunnelPath(tunnelID)+"/certificates", archivedQuery(includeArchived), betaTunnels)
}

// CreateTunnelCertificate registers a CA certificate on a tunnel.
func (c *Client) CreateTunnelCertificate(ctx context.Context, tunnelID, pem string) (*TunnelCertificate, error) {
	var out TunnelCertificate
	body := map[string]string{"ca_certificate_pem": pem}
	if err := c.create(ctx, CredOAuth, tunnelPath(tunnelID)+"/certificates", body, &out, betaTunnels); err != nil {
		return nil, err
	}
	return &out, nil
}

// GetTunnelCertificate returns one certificate.
func (c *Client) GetTunnelCertificate(ctx context.Context, tunnelID, certID string) (*TunnelCertificate, error) {
	var out TunnelCertificate
	if err := c.get(ctx, CredOAuth, tunnelPath(tunnelID)+"/certificates/"+url.PathEscape(certID), nil, &out, betaTunnels); err != nil {
		return nil, err
	}
	return &out, nil
}

// ArchiveTunnelCertificate removes a certificate from the trusted set.
func (c *Client) ArchiveTunnelCertificate(ctx context.Context, tunnelID, certID string) (*TunnelCertificate, error) {
	var out TunnelCertificate
	if err := c.post(ctx, CredOAuth, tunnelPath(tunnelID)+"/certificates/"+url.PathEscape(certID)+"/archive", nil, &out, betaTunnels); err != nil {
		return nil, err
	}
	return &out, nil
}
