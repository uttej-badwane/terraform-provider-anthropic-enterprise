package mock

import (
	"encoding/json"
	"io"
	"mime"
	"net/http"
	"regexp"
	"slices"
	"strings"

	"github.com/uttej-badwane/terraform-provider-anthropic-enterprise/internal/client"
)

type mockPlugin struct {
	client.Plugin
	versions []string
	settings []*client.PluginInstallationSetting
}

var pluginNameRe = regexp.MustCompile(`^[\p{Ll}\p{Lo}0-9-]{1,64}$`)

var installPreferences = []string{"required", "auto_install", "available", "not_available"}

func (s *Server) seedMarketplaces() {
	s.store.marketplaces = append(s.store.marketplaces, &client.PluginMarketplace{
		ID: "marketplace_" + s.nextID("gh"), CreatedAt: now(), Name: "engineering-tools", Owner: client.PluginOwner{Type: "organization"},
		Source: "github", SyncStatus: ptr("success"), LastSyncEndedAt: ptr(now()), LastSyncReadSHA: ptr("9fceb02d0ae598e95dc970b74767f19372d61af8"),
		Type: "plugin_marketplace",
	})
}

func (s *Server) pluginRoutes() {
	p := base + "/plugins"
	s.handle("GET "+p, s.listPlugins)
	s.handle("POST "+p, s.createPlugin)
	s.handle("GET "+p+"/{id}", s.getPlugin)
	s.handle("DELETE "+p+"/{id}", s.deletePlugin)
	s.handle("POST "+p+"/{id}/versions", s.createPluginVersion)
	s.handle("GET "+p+"/{id}/installation_settings", s.listInstallSettings)
	s.handle("POST "+p+"/{id}/installation_settings/{target}", s.setInstallSetting)
	s.handle("DELETE "+p+"/{id}/installation_settings/{target}", s.removeInstallSetting)
	m := base + "/plugin_marketplaces"
	s.handle("GET "+m, s.listMarketplaces)
	s.handle("GET "+m+"/{id}", s.getMarketplace)
	s.handle("POST "+m+"/{id}", s.updateMarketplace)
}

// parsePluginUpload reads the manifest from a plugin upload and returns its
// name, display name and description.
func parsePluginUpload(w http.ResponseWriter, r *http.Request) (map[string]string, bool) {
	if err := r.ParseMultipartForm(32 << 20); err != nil {
		writeError(w, 400, "invalid_request_error", "expected multipart/form-data: "+err.Error())
		return nil, false
	}
	files := r.MultipartForm.File["files[]"]
	if len(files) == 0 {
		writeError(w, 400, "invalid_request_error", "files[]: Field required")
		return nil, false
	}
	for _, fh := range files {
		name := fh.Filename
		if _, params, err := mime.ParseMediaType(fh.Header.Get("Content-Disposition")); err == nil && params["filename"] != "" {
			name = params["filename"]
		}
		if name != ".claude-plugin/plugin.json" {
			continue
		}
		f, err := fh.Open()
		if err != nil {
			break
		}
		raw, _ := io.ReadAll(f)
		_ = f.Close()
		var man map[string]any
		if json.Unmarshal(raw, &man) != nil {
			writeError(w, 400, "invalid_request_error", ".claude-plugin/plugin.json is not valid JSON")
			return nil, false
		}
		out := map[string]string{}
		for _, k := range []string{"name", "displayName", "description", "version"} {
			if v, ok := man[k].(string); ok {
				out[k] = v
			}
		}
		if !pluginNameRe.MatchString(out["name"]) {
			writeError(w, 400, "invalid_request_error", "the manifest name must be lowercase letters, digits and hyphens")
			return nil, false
		}
		return out, true
	}
	writeError(w, 400, "invalid_request_error", "the files must include .claude-plugin/plugin.json")
	return nil, false
}

// libraryMarketplace returns the organization's manual library marketplace,
// creating it on first use as the API does.
func (s *Server) libraryMarketplace() *client.PluginMarketplace {
	for _, m := range s.store.marketplaces {
		if m.Source == "manual" && m.Owner.Type == "organization" {
			return m
		}
	}
	m := &client.PluginMarketplace{ID: "marketplace_" + s.nextID("lib"), CreatedAt: now(), Name: "library",
		Owner: client.PluginOwner{Type: "organization"}, Source: "manual", Type: "plugin_marketplace"}
	s.store.marketplaces = append(s.store.marketplaces, m)
	return m
}

func (s *Server) findMarketplace(id string) *client.PluginMarketplace {
	for _, m := range s.store.marketplaces {
		if m.ID == id {
			return m
		}
	}
	return nil
}

func (s *Server) findPlugin(w http.ResponseWriter, r *http.Request) *mockPlugin {
	for _, p := range s.store.plugins {
		if p.ID == r.PathValue("id") {
			return p
		}
	}
	notFound(w, "plugin")
	return nil
}

func (s *Server) listPlugins(w http.ResponseWriter, r *http.Request) {
	if !s.requireEnterprise(w, r) {
		return
	}
	mid := r.URL.Query().Get("marketplace_id")
	out := []client.Plugin{}
	for _, p := range s.store.plugins {
		if mid == "" || p.MarketplaceID == mid {
			out = append(out, p.Plugin)
		}
	}
	tokenList(w, r, out)
}

func (s *Server) createPlugin(w http.ResponseWriter, r *http.Request) {
	if !s.requireEnterprise(w, r) {
		return
	}
	man, ok := parsePluginUpload(w, r)
	if !ok {
		return
	}
	var m *client.PluginMarketplace
	if mid := r.FormValue("marketplace_id"); mid != "" {
		if m = s.findMarketplace(mid); m == nil {
			notFound(w, "plugin_marketplace")
			return
		}
		if m.Source != "manual" {
			writeError(w, 400, "invalid_request_error", "only a manual marketplace takes uploads")
			return
		}
	} else {
		m = s.libraryMarketplace()
	}
	for _, p := range s.store.plugins {
		if p.MarketplaceID == m.ID && p.Name == man["name"] {
			writeError(w, 409, "invalid_request_error", "plugin_name_taken")
			return
		}
	}
	vid := s.nextID("pluginver")
	p := &mockPlugin{versions: []string{vid}}
	p.Plugin = client.Plugin{ID: s.nextID("plugin"), CreatedAt: now(), UpdatedAt: now(), Name: man["name"], MarketplaceID: m.ID,
		LatestVersionID: vid, ServedVersionID: vid, Owner: client.PluginOwner{Type: "organization"}, Type: "plugin",
		OrganizationInstallationPreferenceInherited: ptr(true), OrganizationInstallationPreference: m.DefaultInstallationPreference}
	if v := man["displayName"]; v != "" {
		p.DisplayName = ptr(v)
	}
	if v := man["description"]; v != "" {
		p.Description = ptr(v)
	}
	if v := man["version"]; v != "" {
		p.ManifestVersion = ptr(v)
	}
	s.store.plugins = append(s.store.plugins, p)
	writeJSON(w, p.Plugin)
}

func (s *Server) getPlugin(w http.ResponseWriter, r *http.Request) {
	if !s.requireEnterprise(w, r) {
		return
	}
	if p := s.findPlugin(w, r); p != nil {
		writeJSON(w, p.Plugin)
	}
}

func (s *Server) deletePlugin(w http.ResponseWriter, r *http.Request) {
	if !s.requireEnterprise(w, r) {
		return
	}
	for i, p := range s.store.plugins {
		if p.ID == r.PathValue("id") {
			s.store.plugins = slices.Delete(s.store.plugins, i, i+1)
			writeJSON(w, map[string]string{"plugin_id": p.ID, "type": "plugin_deleted"})
			return
		}
	}
	notFound(w, "plugin")
}

func (s *Server) createPluginVersion(w http.ResponseWriter, r *http.Request) {
	if !s.requireEnterprise(w, r) {
		return
	}
	p := s.findPlugin(w, r)
	if p == nil {
		return
	}
	man, ok := parsePluginUpload(w, r)
	if !ok {
		return
	}
	if man["name"] != p.Name {
		writeError(w, 400, "invalid_request_error", "the manifest name must equal the plugin's name")
		return
	}
	vid := s.nextID("pluginver")
	p.versions = append(p.versions, vid)
	p.LatestVersionID, p.UpdatedAt = vid, now()
	if !p.ServedVersionPinned {
		p.ServedVersionID = vid
	}
	writeJSON(w, client.PluginVersion{ID: vid})
}

func (s *Server) validTarget(w http.ResponseWriter, target string) (client.PluginInstallationTarget, bool) {
	if target == "organization" {
		return client.PluginInstallationTarget{Type: "organization"}, true
	}
	for _, g := range s.store.groups {
		if g.ID == target {
			return client.PluginInstallationTarget{Type: "rbac_group", RBACGroupID: ptr(target)}, true
		}
	}
	writeError(w, 400, "invalid_request_error", "target must be organization or an rbac_group_ id")
	return client.PluginInstallationTarget{}, false
}

func (s *Server) listInstallSettings(w http.ResponseWriter, r *http.Request) {
	if !s.requireEnterprise(w, r) {
		return
	}
	if p := s.findPlugin(w, r); p != nil {
		out := []*client.PluginInstallationSetting{}
		tokenList(w, r, append(out, p.settings...))
	}
}

func (s *Server) setInstallSetting(w http.ResponseWriter, r *http.Request) {
	if !s.requireEnterprise(w, r) {
		return
	}
	p := s.findPlugin(w, r)
	if p == nil {
		return
	}
	target, ok := s.validTarget(w, r.PathValue("target"))
	if !ok {
		return
	}
	var in struct {
		InstallationPreference string `json:"installation_preference"`
	}
	if !decode(w, r, &in) {
		return
	}
	if !slices.Contains(installPreferences, in.InstallationPreference) {
		writeError(w, 400, "invalid_request_error", "installation_preference must be one of "+strings.Join(installPreferences, ", "))
		return
	}
	for _, st := range p.settings {
		if st.Target == target || (st.Target.Type == target.Type && st.Target.RBACGroupID != nil && target.RBACGroupID != nil && *st.Target.RBACGroupID == *target.RBACGroupID) {
			st.InstallationPreference, st.UpdatedAt = in.InstallationPreference, now()
			s.syncOrgPreference(p)
			writeJSON(w, st)
			return
		}
	}
	st := &client.PluginInstallationSetting{CreatedAt: now(), UpdatedAt: now(), InstallationPreference: in.InstallationPreference,
		PluginID: p.ID, Target: target, Type: "plugin_installation_setting"}
	p.settings = append(p.settings, st)
	s.syncOrgPreference(p)
	writeJSON(w, st)
}

// syncOrgPreference keeps the plugin's organization-wide fields in step with
// its organization setting, or its marketplace default when it has none.
func (s *Server) syncOrgPreference(p *mockPlugin) {
	for _, st := range p.settings {
		if st.Target.Type == "organization" {
			p.OrganizationInstallationPreference = ptr(st.InstallationPreference)
			p.OrganizationInstallationPreferenceInherited = ptr(false)
			return
		}
	}
	p.OrganizationInstallationPreferenceInherited = ptr(true)
	p.OrganizationInstallationPreference = nil
	if m := s.findMarketplace(p.MarketplaceID); m != nil {
		p.OrganizationInstallationPreference = m.DefaultInstallationPreference
	}
}

func (s *Server) removeInstallSetting(w http.ResponseWriter, r *http.Request) {
	if !s.requireEnterprise(w, r) {
		return
	}
	p := s.findPlugin(w, r)
	if p == nil {
		return
	}
	target, ok := s.validTarget(w, r.PathValue("target"))
	if !ok {
		return
	}
	for i, st := range p.settings {
		if st.Target.Type == target.Type && (target.Type == "organization" || *st.Target.RBACGroupID == *target.RBACGroupID) {
			p.settings = slices.Delete(p.settings, i, i+1)
			s.syncOrgPreference(p)
			writeJSON(w, map[string]any{"plugin_id": p.ID, "target": target, "type": "plugin_installation_setting_deleted"})
			return
		}
	}
	notFound(w, "plugin_installation_setting")
}

func (s *Server) listMarketplaces(w http.ResponseWriter, r *http.Request) {
	if !s.requireEnterprise(w, r) {
		return
	}
	out := []*client.PluginMarketplace{}
	tokenList(w, r, append(out, s.store.marketplaces...))
}

func (s *Server) getMarketplace(w http.ResponseWriter, r *http.Request) {
	if !s.requireEnterprise(w, r) {
		return
	}
	if m := s.findMarketplace(r.PathValue("id")); m != nil {
		writeJSON(w, m)
		return
	}
	notFound(w, "plugin_marketplace")
}

func (s *Server) updateMarketplace(w http.ResponseWriter, r *http.Request) {
	if !s.requireEnterprise(w, r) {
		return
	}
	m := s.findMarketplace(r.PathValue("id"))
	if m == nil {
		notFound(w, "plugin_marketplace")
		return
	}
	if m.Owner.Type != "organization" {
		writeError(w, 403, "permission_error", "a member's personal marketplace cannot be updated")
		return
	}
	var in struct {
		DefaultInstallationPreference string `json:"default_installation_preference"`
	}
	if !decode(w, r, &in) {
		return
	}
	if !slices.Contains(installPreferences, in.DefaultInstallationPreference) {
		writeError(w, 400, "invalid_request_error", "default_installation_preference must be one of "+strings.Join(installPreferences, ", "))
		return
	}
	m.DefaultInstallationPreference = ptr(in.DefaultInstallationPreference)
	for _, p := range s.store.plugins {
		if p.MarketplaceID == m.ID {
			s.syncOrgPreference(p)
		}
	}
	writeJSON(w, m)
}

// PluginMarketplaceID returns the seeded GitHub marketplace's id.
func (s *Server) PluginMarketplaceID() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.store.marketplaces[0].ID
}

// PluginServedVersion returns the version a plugin serves, for tests.
func (s *Server) PluginServedVersion(id string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, p := range s.store.plugins {
		if p.ID == id {
			return p.ServedVersionID
		}
	}
	return ""
}
