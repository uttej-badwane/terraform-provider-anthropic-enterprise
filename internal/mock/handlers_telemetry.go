package mock

import (
	"maps"
	"net/http"
	"slices"
	"strings"

	"github.com/uttej-badwane/terraform-provider-anthropic-enterprise/internal/client"
)

// mockTelemetry keeps what reads never return: header values and the
// workspace list.
type mockTelemetry struct {
	client.TelemetryDestination
	headers    map[string]string
	workspaces []string
}

const maxTelemetryDestinations = 10

func (s *Server) telemetryRoutes() {
	p := base + "/telemetry_destinations"
	s.handle("GET "+p, s.listTelemetry)
	s.handle("POST "+p, s.createTelemetry)
	s.handle("GET "+p+"/{id}", s.getTelemetry)
	s.handle("POST "+p+"/{id}", s.updateTelemetry)
	s.handle("DELETE "+p+"/{id}", s.deleteTelemetry)
	s.handle("GET "+p+"/{id}/workspaces", s.listTelemetryWorkspaces)
}

func (s *Server) findTelemetry(id string) *mockTelemetry {
	for _, t := range s.store.telemetry {
		if t.ID == id {
			return t
		}
	}
	return nil
}

func (t *mockTelemetry) view() client.TelemetryDestination {
	out := t.TelemetryDestination
	names := make([]string, 0, len(t.headers))
	for n := range t.headers {
		names = append(names, n)
	}
	slices.Sort(names)
	out.HeaderNames = names
	return out
}

func validTelemetryURL(w http.ResponseWriter, u string) bool {
	if !strings.HasPrefix(u, "https://") || strings.ContainsAny(u, "?#") {
		writeError(w, 400, "invalid_request_error", "endpoint_url must be an https URL with no query string or fragment")
		return false
	}
	return true
}

func endpointHost(u string) string {
	rest := strings.TrimPrefix(u, "https://")
	if i := strings.Index(rest, "/"); i >= 0 {
		rest = rest[:i]
	}
	return rest
}

func (s *Server) validTelemetryWorkspaces(w http.ResponseWriter, ws client.TelemetryDestinationWorkspace) bool {
	switch ws.Type {
	case "all":
		if len(ws.WorkspaceIDs) > 0 {
			writeError(w, 400, "invalid_request_error", "workspaces of type all take no workspace_ids")
			return false
		}
	case "include", "exclude":
	default:
		writeError(w, 400, "invalid_request_error", "workspaces.type must be all, include or exclude")
		return false
	}
	for _, id := range ws.WorkspaceIDs {
		if s.findWorkspace(id) == nil {
			writeError(w, 400, "invalid_request_error", "workspace not found: "+id)
			return false
		}
	}
	return true
}

func validTraces(w http.ResponseWriter, t *client.TelemetryDestinationTraces) bool {
	if t == nil {
		return true
	}
	if t.ContentMode != nil && *t.ContentMode != "metadata_only" && *t.ContentMode != "content" {
		writeError(w, 400, "invalid_request_error", "traces.content_mode must be metadata_only or content")
		return false
	}
	if t.MaxContentBytes.Set && !t.MaxContentBytes.Null && t.MaxContentBytes.Value < 1 {
		writeError(w, 400, "invalid_request_error", "traces.max_content_bytes must be at least 1")
		return false
	}
	return true
}

// applyTraces merges request traces into stored ones.
func applyTraces(dst *client.TelemetryDestinationTraces, in *client.TelemetryDestinationTraces) {
	if in.ContentMode != nil {
		dst.ContentMode = in.ContentMode
	}
	if in.Enabled != nil {
		dst.Enabled = in.Enabled
	}
	if in.EndpointURL.Set {
		dst.EndpointURL = in.EndpointURL
	}
	if in.MaxContentBytes.Set {
		dst.MaxContentBytes = in.MaxContentBytes
	}
}

func defaultTraces() client.TelemetryDestinationTraces {
	return client.TelemetryDestinationTraces{ContentMode: ptr("metadata_only"), Enabled: ptr(true),
		EndpointURL: client.Null[string](), MaxContentBytes: client.Null[int64]()}
}

func (s *Server) listTelemetry(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	out := make([]client.TelemetryDestination, 0, len(s.store.telemetry))
	for _, t := range s.store.telemetry {
		out = append(out, t.view())
	}
	tokenList(w, r, out)
}

func (s *Server) createTelemetry(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	var in client.TelemetryDestinationCreate
	if !decode(w, r, &in) {
		return
	}
	if !validTelemetryURL(w, in.EndpointURL) || !s.validTelemetryWorkspaces(w, in.Workspaces) || !validTraces(w, in.Traces) {
		return
	}
	if len(s.store.telemetry) >= maxTelemetryDestinations {
		writeError(w, 400, "invalid_request_error", "an organization can have at most 10 telemetry destinations")
		return
	}
	t := &mockTelemetry{headers: map[string]string{}, workspaces: slices.Clone(in.Workspaces.WorkspaceIDs)}
	for k, v := range in.Headers {
		t.headers[strings.ToLower(k)] = v
	}
	traces := defaultTraces()
	if in.Traces != nil {
		applyTraces(&traces, in.Traces)
	}
	t.TelemetryDestination = client.TelemetryDestination{
		ID: s.nextID("tdst"), CreatedAt: now(), UpdatedAt: now(), DisplayName: in.DisplayName, EndpointURL: in.EndpointURL,
		State: client.TelemetryDestinationState{Type: "enabled"}, Traces: traces, Type: "telemetry_destination",
		Workspaces: client.TelemetryDestinationWorkspace{Type: in.Workspaces.Type},
	}
	s.store.telemetry = append(s.store.telemetry, t)
	writeJSON(w, t.view())
}

func (s *Server) getTelemetry(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	t := s.findTelemetry(r.PathValue("id"))
	if t == nil {
		notFound(w, "telemetry_destination")
		return
	}
	writeJSON(w, t.view())
}

func (s *Server) updateTelemetry(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	t := s.findTelemetry(r.PathValue("id"))
	if t == nil {
		notFound(w, "telemetry_destination")
		return
	}
	var in client.TelemetryDestinationUpdate
	if !decode(w, r, &in) {
		return
	}
	if in.EndpointURL != nil && !validTelemetryURL(w, *in.EndpointURL) || !validTraces(w, in.Traces) {
		return
	}
	if in.Workspaces != nil && !s.validTelemetryWorkspaces(w, *in.Workspaces) {
		return
	}
	if in.State != nil && in.State.Type != "enabled" && in.State.Type != "disabled" {
		writeError(w, 400, "invalid_request_error", "state.type must be enabled or disabled")
		return
	}
	if in.EndpointURL != nil {
		// A new host or port drops every stored header, as the API does.
		if endpointHost(*in.EndpointURL) != endpointHost(t.EndpointURL) {
			t.headers = map[string]string{}
		}
		t.EndpointURL = *in.EndpointURL
	}
	for k, v := range in.Headers {
		if v == nil {
			delete(t.headers, strings.ToLower(k))
		} else {
			t.headers[strings.ToLower(k)] = *v
		}
	}
	if in.DisplayName.Set {
		if in.DisplayName.Null {
			t.DisplayName = nil
		} else {
			t.DisplayName = ptr(in.DisplayName.Value)
		}
	}
	if in.Traces != nil {
		applyTraces(&t.Traces, in.Traces)
	}
	if in.Workspaces != nil {
		if in.Workspaces.WorkspaceIDs != nil || in.Workspaces.Type != t.Workspaces.Type {
			t.workspaces = slices.Clone(in.Workspaces.WorkspaceIDs)
		}
		t.Workspaces.Type = in.Workspaces.Type
	}
	if in.State != nil {
		switch {
		case in.State.Type == "enabled":
			t.State = client.TelemetryDestinationState{Type: "enabled"}
		case t.State.Type != "disabled":
			t.State = client.TelemetryDestinationState{Type: "disabled", Reason: &client.TypedOnly{Type: "caller"}}
		}
	}
	t.UpdatedAt = now()
	writeJSON(w, t.view())
}

func (s *Server) deleteTelemetry(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	id := r.PathValue("id")
	for i, t := range s.store.telemetry {
		if t.ID == id {
			s.store.telemetry = slices.Delete(s.store.telemetry, i, i+1)
			writeJSON(w, map[string]string{"telemetry_destination_id": id, "type": "telemetry_destination_deleted"})
			return
		}
	}
	notFound(w, "telemetry_destination")
}

func (s *Server) listTelemetryWorkspaces(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	t := s.findTelemetry(r.PathValue("id"))
	if t == nil {
		notFound(w, "telemetry_destination")
		return
	}
	out := []client.TelemetryDestinationWorkspaceEntry{}
	if t.Workspaces.Type != "all" {
		for _, id := range t.workspaces {
			out = append(out, client.TelemetryDestinationWorkspaceEntry{CreatedAt: t.CreatedAt, TelemetryDestinationID: t.ID,
				Type: "telemetry_destination_workspace", WorkspaceID: id})
		}
	}
	tokenList(w, r, out)
}

// TelemetryHeaders returns a destination's stored header values, which no
// read returns. Tests use it to check write-only values reached the API.
func (s *Server) TelemetryHeaders(id string) map[string]string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if t := s.findTelemetry(id); t != nil {
		return maps.Clone(t.headers)
	}
	return nil
}

// AutoDisableTelemetry simulates the API disabling a destination.
func (s *Server) AutoDisableTelemetry(id, reason string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	t := s.findTelemetry(id)
	if t == nil {
		return false
	}
	t.State = client.TelemetryDestinationState{Type: "disabled", Reason: &client.TypedOnly{Type: reason}}
	return true
}
