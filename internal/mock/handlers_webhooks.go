package mock

import (
	"net/http"
	"slices"
	"strings"

	"github.com/uttej-badwane/terraform-provider-anthropic-enterprise/internal/client"
)

// The API caps an organization at 32 endpoints, enabled or disabled.
const maxOrganizationWebhooks = 32

var webhookEvents = []string{
	"external_key.failed",
	"external_key.recovered",
	"external_storage.failed",
	"external_storage.recovered",
	"user_profile.enforcement_action_opened",
	"user_profile.enforcement_action_resolved",
	"user_profile.program_status_updated",
}

func (s *Server) webhookRoutes() {
	s.handle("GET "+base+"/webhooks", s.listWebhooks)
	s.handle("POST "+base+"/webhooks", s.createWebhook)
	s.handle("GET "+base+"/webhooks/{id}", s.getWebhook)
	s.handle("POST "+base+"/webhooks/{id}", s.updateWebhook)
	s.handle("DELETE "+base+"/webhooks/{id}", s.deleteWebhook)
}

// requireWebhooks mirrors the real API: without the beta header it answers
// 404 as if the endpoints did not exist.
func (s *Server) requireWebhooks(w http.ResponseWriter, r *http.Request) bool {
	if !s.requireAdmin(w, r) {
		return false
	}
	if !strings.Contains(strings.Join(r.Header.Values("Anthropic-Beta"), ","), client.BetaWebhooks) {
		notFound(w, "webhook endpoint")
		return false
	}
	return true
}

func validWebhook(w http.ResponseWriter, url *string, events []string, required bool) bool {
	if url != nil && !strings.HasPrefix(*url, "https://") {
		writeError(w, 400, "invalid_request_error", "url must be an HTTPS URL")
		return false
	}
	if required && len(events) == 0 {
		writeError(w, 400, "invalid_request_error", "enabled_events must list at least one event type")
		return false
	}
	for _, e := range events {
		if !slices.Contains(webhookEvents, e) {
			writeError(w, 400, "invalid_request_error", "unknown event type: "+e)
			return false
		}
	}
	return true
}

func (s *Server) findWebhook(id string) *client.NewOrganizationWebhookEndpoint {
	for _, wh := range s.store.webhooks {
		if wh.ID == id {
			return wh
		}
	}
	return nil
}

func (s *Server) listWebhooks(w http.ResponseWriter, r *http.Request) {
	if !s.requireWebhooks(w, r) {
		return
	}
	out := make([]client.OrganizationWebhookEndpoint, 0, len(s.store.webhooks))
	for _, wh := range s.store.webhooks {
		out = append(out, wh.OrganizationWebhookEndpoint)
	}
	cursorList(w, r, out, func(e client.OrganizationWebhookEndpoint) string { return e.ID })
}

func (s *Server) createWebhook(w http.ResponseWriter, r *http.Request) {
	if !s.requireWebhooks(w, r) {
		return
	}
	var in client.OrganizationWebhookEndpointCreate
	if !decode(w, r, &in) {
		return
	}
	if !validWebhook(w, &in.URL, in.EnabledEvents, true) {
		return
	}
	if len(s.store.webhooks) >= maxOrganizationWebhooks {
		writeError(w, 400, "invalid_request_error", "an organization can have at most 32 webhook endpoints")
		return
	}
	deref := func(p *string) string {
		if p == nil {
			return ""
		}
		return *p
	}
	wh := &client.NewOrganizationWebhookEndpoint{
		OrganizationWebhookEndpoint: client.OrganizationWebhookEndpoint{
			ID: s.nextID("whep"), CreatedAt: now(), UpdatedAt: now(), URL: in.URL, State: "enabled",
			EnabledEvents: slices.Clone(in.EnabledEvents), Name: deref(in.Name), Description: deref(in.Description),
		},
		SigningSecret: s.nextID("whsec"),
	}
	s.store.webhooks = append(s.store.webhooks, wh)
	writeJSON(w, wh)
}

func (s *Server) getWebhook(w http.ResponseWriter, r *http.Request) {
	if !s.requireWebhooks(w, r) {
		return
	}
	wh := s.findWebhook(r.PathValue("id"))
	if wh == nil {
		notFound(w, "webhook endpoint")
		return
	}
	writeJSON(w, wh.OrganizationWebhookEndpoint)
}

func (s *Server) updateWebhook(w http.ResponseWriter, r *http.Request) {
	if !s.requireWebhooks(w, r) {
		return
	}
	wh := s.findWebhook(r.PathValue("id"))
	if wh == nil {
		notFound(w, "webhook endpoint")
		return
	}
	var in client.OrganizationWebhookEndpointUpdate
	if !decode(w, r, &in) {
		return
	}
	if !validWebhook(w, in.URL, in.EnabledEvents, false) {
		return
	}
	if in.State != nil && *in.State != "enabled" && *in.State != "disabled" {
		writeError(w, 400, "invalid_request_error", "state must be enabled or disabled")
		return
	}
	if in.URL != nil {
		wh.URL = *in.URL
	}
	if len(in.EnabledEvents) > 0 {
		wh.EnabledEvents = slices.Clone(in.EnabledEvents)
	}
	if in.Name != nil {
		wh.Name = *in.Name
	}
	if in.Description != nil {
		wh.Description = *in.Description
	}
	if in.State != nil {
		wh.State = *in.State
		// Enabling clears the reason Anthropic disabled it, as the API does.
		wh.DisabledReason = ""
	}
	wh.UpdatedAt = now()
	writeJSON(w, wh.OrganizationWebhookEndpoint)
}

func (s *Server) deleteWebhook(w http.ResponseWriter, r *http.Request) {
	if !s.requireWebhooks(w, r) {
		return
	}
	id := r.PathValue("id")
	for i, wh := range s.store.webhooks {
		if wh.ID == id {
			s.store.webhooks = slices.Delete(s.store.webhooks, i, i+1)
			writeJSON(w, map[string]string{"id": id, "type": "webhook_endpoint_deleted", "webhook_endpoint_id": id})
			return
		}
	}
	notFound(w, "webhook endpoint")
}

// AutoDisableWebhook simulates Anthropic disabling an endpoint after failed
// deliveries. Tests use it to check that Terraform leaves the state alone
// unless enabled is set.
func (s *Server) AutoDisableWebhook(id, reason string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	wh := s.findWebhook(id)
	if wh == nil {
		return false
	}
	wh.State, wh.DisabledReason = "disabled", reason
	return true
}
