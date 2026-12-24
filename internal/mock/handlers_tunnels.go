package mock

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"strings"

	"github.com/uttej-badwane/terraform-provider-anthropic-enterprise/internal/client"
)

type mockTunnel struct {
	client.Tunnel
	certs []*client.TunnelCertificate
	token client.TunnelToken
}

func (s *Server) tunnelRoutes() {
	s.handle("GET /v1/tunnels", s.listTunnels)
	s.handle("POST /v1/tunnels", s.createTunnel)
	s.handle("GET /v1/tunnels/{id}", s.getTunnel)
	s.handle("POST /v1/tunnels/{id}/archive", s.archiveTunnel)
	s.handle("POST /v1/tunnels/{id}/reveal_token", s.revealTunnelToken)
	s.handle("GET /v1/tunnels/{id}/certificates", s.listTunnelCerts)
	s.handle("POST /v1/tunnels/{id}/certificates", s.createTunnelCert)
	s.handle("GET /v1/tunnels/{id}/certificates/{cid}", s.getTunnelCert)
	s.handle("POST /v1/tunnels/{id}/certificates/{cid}/archive", s.archiveTunnelCert)
}

// Tunnels take a WIF bearer token; Admin keys are refused.
func (s *Server) requireTunnels(w http.ResponseWriter, r *http.Request) bool {
	return s.requireOAuth(w, r) && requireBetaHeader(w, r, client.BetaTunnels)
}

func (s *Server) findTunnel(w http.ResponseWriter, r *http.Request) *mockTunnel {
	for _, t := range s.store.tunnels {
		if t.ID == r.PathValue("id") {
			return t
		}
	}
	notFound(w, "tunnel")
	return nil
}

func includeArchived(r *http.Request) bool { return r.URL.Query().Get("include_archived") == "true" }

func (s *Server) listTunnels(w http.ResponseWriter, r *http.Request) {
	if !s.requireTunnels(w, r) {
		return
	}
	out := []client.Tunnel{}
	for _, t := range s.store.tunnels {
		if t.ArchivedAt == nil || includeArchived(r) {
			out = append(out, t.Tunnel)
		}
	}
	tokenList(w, r, out)
}

func (s *Server) createTunnel(w http.ResponseWriter, r *http.Request) {
	if !s.requireTunnels(w, r) {
		return
	}
	var in struct {
		DisplayName *string `json:"display_name"`
	}
	if !decode(w, r, &in) {
		return
	}
	id := s.nextID("tnl")
	t := &mockTunnel{
		Tunnel: client.Tunnel{ID: id, CreatedAt: now(), DisplayName: in.DisplayName, Type: "tunnel",
			Domain: strings.ReplaceAll(id, "_", "-") + ".tunnel.example.com"},
		token: client.TunnelToken{ID: s.nextID("ttok"), TunnelToken: s.nextID("tunnel_secret"), Type: "tunnel_token"},
	}
	s.store.tunnels = append(s.store.tunnels, t)
	writeJSON(w, t.Tunnel)
}

func (s *Server) getTunnel(w http.ResponseWriter, r *http.Request) {
	if !s.requireTunnels(w, r) {
		return
	}
	if t := s.findTunnel(w, r); t != nil {
		writeJSON(w, t.Tunnel)
	}
}

func (s *Server) archiveTunnel(w http.ResponseWriter, r *http.Request) {
	if !s.requireTunnels(w, r) {
		return
	}
	t := s.findTunnel(w, r)
	if t == nil {
		return
	}
	if t.ArchivedAt == nil {
		t.ArchivedAt = ptr(now())
		for _, c := range t.certs {
			if c.ArchivedAt == nil {
				c.ArchivedAt = t.ArchivedAt
			}
		}
	}
	writeJSON(w, t.Tunnel)
}

func (s *Server) revealTunnelToken(w http.ResponseWriter, r *http.Request) {
	if !s.requireTunnels(w, r) {
		return
	}
	t := s.findTunnel(w, r)
	if t == nil {
		return
	}
	if t.ArchivedAt != nil {
		writeError(w, 400, "invalid_request_error", "the tunnel is archived")
		return
	}
	writeJSON(w, t.token)
}

func (s *Server) listTunnelCerts(w http.ResponseWriter, r *http.Request) {
	if !s.requireTunnels(w, r) {
		return
	}
	t := s.findTunnel(w, r)
	if t == nil {
		return
	}
	out := []*client.TunnelCertificate{}
	for _, c := range t.certs {
		if c.ArchivedAt == nil || includeArchived(r) {
			out = append(out, c)
		}
	}
	tokenList(w, r, out)
}

func (s *Server) createTunnelCert(w http.ResponseWriter, r *http.Request) {
	if !s.requireTunnels(w, r) {
		return
	}
	t := s.findTunnel(w, r)
	if t == nil {
		return
	}
	var in struct {
		PEM string `json:"ca_certificate_pem"`
	}
	if !decode(w, r, &in) {
		return
	}
	if !strings.HasPrefix(strings.TrimSpace(in.PEM), "-----BEGIN CERTIFICATE-----") || strings.Contains(in.PEM, "PRIVATE KEY") || len(in.PEM) > 8192 {
		writeError(w, 400, "invalid_request_error", "ca_certificate_pem must hold exactly one PEM certificate and no private key")
		return
	}
	active := 0
	for _, c := range t.certs {
		if c.ArchivedAt == nil {
			active++
		}
	}
	if t.ArchivedAt != nil || active >= 2 {
		writeError(w, 400, "invalid_request_error", "a tunnel holds at most two non-archived certificates")
		return
	}
	sum := sha256.Sum256([]byte(in.PEM))
	c := &client.TunnelCertificate{ID: s.nextID("tcrt"), CreatedAt: now(), Fingerprint: hex.EncodeToString(sum[:]),
		TunnelID: t.ID, Type: "tunnel_certificate", ExpiresAt: ptr("2031-01-01T00:00:00Z")}
	t.certs = append(t.certs, c)
	writeJSON(w, c)
}

func (s *Server) findTunnelCert(w http.ResponseWriter, r *http.Request) *client.TunnelCertificate {
	t := s.findTunnel(w, r)
	if t == nil {
		return nil
	}
	for _, c := range t.certs {
		if c.ID == r.PathValue("cid") {
			return c
		}
	}
	notFound(w, "tunnel_certificate")
	return nil
}

func (s *Server) getTunnelCert(w http.ResponseWriter, r *http.Request) {
	if !s.requireTunnels(w, r) {
		return
	}
	if c := s.findTunnelCert(w, r); c != nil {
		writeJSON(w, c)
	}
}

func (s *Server) archiveTunnelCert(w http.ResponseWriter, r *http.Request) {
	if !s.requireTunnels(w, r) {
		return
	}
	c := s.findTunnelCert(w, r)
	if c == nil {
		return
	}
	if c.ArchivedAt == nil {
		c.ArchivedAt = ptr(now())
	}
	writeJSON(w, c)
}
