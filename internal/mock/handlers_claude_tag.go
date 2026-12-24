package mock

import (
	"net/http"
	"slices"
	"strings"

	"github.com/uttej-badwane/terraform-provider-anthropic-enterprise/internal/client"
)

// MockSlackWorkspace is Slack's id for the seeded Claude Tag workspace.
const MockSlackWorkspace = "T0123ABCD"

func (s *Server) seedClaudeTag() {
	s.store.tagWorkspaces = append(s.store.tagWorkspaces, &client.ClaudeTagSlackWorkspace{ID: s.nextID("slws"), CreatedAt: now(),
		UpdatedAt: now(), Slack: client.ClaudeTagSlackIDs{WorkspaceID: MockSlackWorkspace}, Sources: []byte("{}"), Type: "slack_workspace"})
	s.store.tagBundles = append(s.store.tagBundles, &client.ClaudeTagBundle{ID: s.nextID("capp"), CreatedAt: now(), UpdatedAt: now(),
		DisplayName: "Engineering", Type: "bundle"})
}

func (s *Server) claudeTagRoutes() {
	p := base + "/claude_tag"
	s.handle("GET "+p+"/slack_workspaces", s.listTagWorkspaces)
	s.handle("GET "+p+"/slack_workspaces/{id}", s.getTagWorkspace)
	s.handle("POST "+p+"/slack_workspaces/{id}", s.updateTagWorkspace)
	s.handle("GET "+p+"/slack_channels", s.listTagChannels)
	s.handle("POST "+p+"/slack_channels", s.setUpTagChannel)
	s.handle("GET "+p+"/slack_channels/{id}", s.getTagChannel)
	s.handle("POST "+p+"/slack_channels/{id}", s.updateTagChannel)
	s.handle("DELETE "+p+"/slack_channels/{id}", s.removeTagChannel)
	s.handle("GET "+p+"/bundles", s.listTagBundles)
	s.handle("GET "+p+"/bundles/{id}/targets", s.listTagTargets)
	s.handle("POST "+p+"/bundles/{id}/targets", s.attachTagBundle)
	s.handle("GET "+p+"/bundles/{id}/targets/{tid}", s.getTagTarget)
	s.handle("DELETE "+p+"/bundles/{id}/targets/{tid}", s.detachTagBundle)
}

func (s *Server) requireClaudeTag(w http.ResponseWriter, r *http.Request) bool {
	return s.requireEnterprise(w, r) && requireBetaHeader(w, r, client.BetaClaudeTag)
}

var (
	guestPolicies = []string{"allow", "restrict", "channel_only"}
	replyModes    = []string{"automatic", "mention_only", "always_awake", "thread"}
)

// applyTagSettings applies a partial update. channel says whether the
// settings level takes a reply mode.
func applyTagSettings(w http.ResponseWriter, st *client.ClaudeTagSettings, in client.ClaudeTagSettingsUpdate, channel bool) bool {
	if in.GuestPolicy.Set && !in.GuestPolicy.Null && !slices.Contains(guestPolicies, in.GuestPolicy.Value.Type) {
		writeError(w, 400, "invalid_request_error", "guest_policy.type must be allow, restrict or channel_only")
		return false
	}
	if in.ReplyMode != nil {
		if !channel {
			writeError(w, 400, "invalid_request_error", "only a channel takes a reply_mode")
			return false
		}
		if !slices.Contains(replyModes, in.ReplyMode.Type) {
			writeError(w, 400, "invalid_request_error", "reply_mode.type is not valid")
			return false
		}
	}
	if in.Instructions.Set && !in.Instructions.Null && len(strings.TrimSpace(in.Instructions.Value)) > 8192 {
		writeError(w, 400, "invalid_request_error", "instructions are longer than 8,192 characters")
		return false
	}
	setOpt(&st.Enabled, in.Enabled)
	setOpt(&st.EnvironmentID, in.EnvironmentID)
	setOpt(&st.GuestPolicy, in.GuestPolicy)
	setOpt(&st.Model, in.Model)
	if in.Instructions.Set && !in.Instructions.Null && strings.TrimSpace(in.Instructions.Value) == "" {
		in.Instructions = client.Null[string]() // blank text clears them
	}
	setOpt(&st.Instructions, in.Instructions)
	if in.ReplyMode != nil {
		st.ReplyMode = in.ReplyMode
	}
	return true
}

func setOpt[T any](dst **T, o client.Opt[T]) {
	if !o.Set {
		return
	}
	if o.Null {
		*dst = nil
		return
	}
	v := o.Value
	*dst = &v
}

func (s *Server) findTagWorkspace(id string) *client.ClaudeTagSlackWorkspace {
	for _, ws := range s.store.tagWorkspaces {
		if ws.ID == id || ws.Slack.WorkspaceID == id {
			return ws
		}
	}
	return nil
}

func (s *Server) listTagWorkspaces(w http.ResponseWriter, r *http.Request) {
	if !s.requireClaudeTag(w, r) {
		return
	}
	out := []*client.ClaudeTagSlackWorkspace{}
	tokenList(w, r, append(out, s.store.tagWorkspaces...))
}

func (s *Server) getTagWorkspace(w http.ResponseWriter, r *http.Request) {
	if !s.requireClaudeTag(w, r) {
		return
	}
	ws := s.findTagWorkspace(r.PathValue("id"))
	if ws == nil || !strings.HasPrefix(r.PathValue("id"), "slws_") {
		notFound(w, "slack_workspace")
		return
	}
	writeJSON(w, ws)
}

func (s *Server) updateTagWorkspace(w http.ResponseWriter, r *http.Request) {
	if !s.requireClaudeTag(w, r) {
		return
	}
	ws := s.findTagWorkspace(r.PathValue("id"))
	if ws == nil || !strings.HasPrefix(r.PathValue("id"), "slws_") {
		notFound(w, "slack_workspace")
		return
	}
	var in struct {
		Settings client.ClaudeTagSettingsUpdate `json:"settings"`
	}
	if !decode(w, r, &in) || !applyTagSettings(w, &ws.Settings, in.Settings, false) {
		return
	}
	ws.UpdatedAt = now()
	writeJSON(w, ws)
}

func (s *Server) findTagChannel(id string) *client.ClaudeTagSlackChannel {
	for _, c := range s.store.tagChannels {
		if c.ID == id {
			return c
		}
	}
	return nil
}

func (s *Server) listTagChannels(w http.ResponseWriter, r *http.Request) {
	if !s.requireClaudeTag(w, r) {
		return
	}
	wsID := r.URL.Query().Get("slack_workspace_id")
	if wsID == "" {
		writeError(w, 400, "invalid_request_error", "slack_workspace_id is required")
		return
	}
	out := []*client.ClaudeTagSlackChannel{}
	for _, c := range s.store.tagChannels {
		if c.Slack.WorkspaceID == wsID {
			out = append(out, c)
		}
	}
	tokenList(w, r, out)
}

func (s *Server) setUpTagChannel(w http.ResponseWriter, r *http.Request) {
	if !s.requireClaudeTag(w, r) {
		return
	}
	var in struct {
		Slack    client.ClaudeTagSlackIDs        `json:"slack"`
		Settings *client.ClaudeTagSettingsUpdate `json:"settings"`
	}
	if !decode(w, r, &in) {
		return
	}
	if s.findTagWorkspace(in.Slack.WorkspaceID) == nil || !strings.HasPrefix(in.Slack.ChannelID, "C") && !strings.HasPrefix(in.Slack.ChannelID, "G") {
		notFound(w, "slack channel")
		return
	}
	var c *client.ClaudeTagSlackChannel
	for _, existing := range s.store.tagChannels {
		if existing.Slack == in.Slack {
			c = existing
		}
	}
	if c == nil {
		c = &client.ClaudeTagSlackChannel{ID: s.nextID("slch"), CreatedAt: now(), UpdatedAt: now(), Slack: in.Slack,
			Sources: []byte("{}"), Type: "slack_channel"}
		s.store.tagChannels = append(s.store.tagChannels, c)
	}
	if in.Settings != nil && !applyTagSettings(w, &c.Settings, *in.Settings, true) {
		return
	}
	writeJSON(w, c)
}

func (s *Server) getTagChannel(w http.ResponseWriter, r *http.Request) {
	if !s.requireClaudeTag(w, r) {
		return
	}
	if c := s.findTagChannel(r.PathValue("id")); c != nil {
		writeJSON(w, c)
		return
	}
	notFound(w, "slack_channel")
}

func (s *Server) updateTagChannel(w http.ResponseWriter, r *http.Request) {
	if !s.requireClaudeTag(w, r) {
		return
	}
	c := s.findTagChannel(r.PathValue("id"))
	if c == nil {
		notFound(w, "slack_channel")
		return
	}
	var in struct {
		Settings client.ClaudeTagSettingsUpdate `json:"settings"`
	}
	if !decode(w, r, &in) || !applyTagSettings(w, &c.Settings, in.Settings, true) {
		return
	}
	c.UpdatedAt = now()
	writeJSON(w, c)
}

// tagChannelEnabled resolves enabled as include_inherited would: the
// channel, then its workspace, then the built-in default, which is on.
func (s *Server) tagChannelEnabled(c *client.ClaudeTagSlackChannel) bool {
	if c.Settings.Enabled != nil {
		return *c.Settings.Enabled
	}
	if ws := s.findTagWorkspace(c.Slack.WorkspaceID); ws != nil && ws.Settings.Enabled != nil {
		return *ws.Settings.Enabled
	}
	return true
}

func (s *Server) removeTagChannel(w http.ResponseWriter, r *http.Request) {
	if !s.requireClaudeTag(w, r) {
		return
	}
	for i, c := range s.store.tagChannels {
		if c.ID != r.PathValue("id") {
			continue
		}
		if s.tagChannelEnabled(c) {
			writeError(w, 400, "invalid_request_error", "slack_channel_enabled: set enabled to false on the channel first")
			return
		}
		s.store.tagChannels = slices.Delete(s.store.tagChannels, i, i+1)
		for b, ts := range s.store.tagTargets {
			s.store.tagTargets[b] = slices.DeleteFunc(ts, func(t *client.ClaudeTagBundleTarget) bool {
				return t.SlackChannelID != nil && *t.SlackChannelID == c.ID
			})
		}
		writeJSON(w, map[string]string{"id": c.ID, "type": "slack_channel_deleted"})
		return
	}
	notFound(w, "slack_channel")
}

func (s *Server) listTagBundles(w http.ResponseWriter, r *http.Request) {
	if !s.requireClaudeTag(w, r) {
		return
	}
	out := []*client.ClaudeTagBundle{}
	tokenList(w, r, append(out, s.store.tagBundles...))
}

func (s *Server) tagBundleExists(w http.ResponseWriter, id string) bool {
	for _, b := range s.store.tagBundles {
		if b.ID == id {
			return true
		}
	}
	notFound(w, "bundle")
	return false
}

func (s *Server) listTagTargets(w http.ResponseWriter, r *http.Request) {
	if !s.requireClaudeTag(w, r) || !s.tagBundleExists(w, r.PathValue("id")) {
		return
	}
	out := []*client.ClaudeTagBundleTarget{}
	tokenList(w, r, append(out, s.store.tagTargets[r.PathValue("id")]...))
}

func (s *Server) attachTagBundle(w http.ResponseWriter, r *http.Request) {
	bid := r.PathValue("id")
	if !s.requireClaudeTag(w, r) || !s.tagBundleExists(w, bid) {
		return
	}
	var in struct {
		Target struct {
			Type             string `json:"type"`
			SlackChannelID   string `json:"slack_channel_id"`
			SlackWorkspaceID string `json:"slack_workspace_id"`
		} `json:"target"`
	}
	if !decode(w, r, &in) {
		return
	}
	t := &client.ClaudeTagBundleTarget{CreatedAt: now(), Type: in.Target.Type}
	switch in.Target.Type {
	case "slack_channel":
		if s.findTagChannel(in.Target.SlackChannelID) == nil {
			writeError(w, 400, "invalid_request_error", "the channel is not set up")
			return
		}
		t.SlackChannelID = ptr(in.Target.SlackChannelID)
	case "slack_workspace":
		if !strings.HasPrefix(in.Target.SlackWorkspaceID, "slws_") || s.findTagWorkspace(in.Target.SlackWorkspaceID) == nil {
			writeError(w, 400, "invalid_request_error", "the workspace is not connected")
			return
		}
		t.SlackWorkspaceID = ptr(in.Target.SlackWorkspaceID)
	default:
		writeError(w, 400, "invalid_request_error", "target.type must be slack_channel or slack_workspace")
		return
	}
	// The same bundle and target always give the same id.
	t.ID = "btgt_" + strings.TrimPrefix(bid, "capp_") + "_" + in.Target.SlackChannelID + in.Target.SlackWorkspaceID
	for _, existing := range s.store.tagTargets[bid] {
		if existing.ID == t.ID {
			writeJSON(w, existing)
			return
		}
	}
	s.store.tagTargets[bid] = append(s.store.tagTargets[bid], t)
	writeJSON(w, t)
}

func (s *Server) getTagTarget(w http.ResponseWriter, r *http.Request) {
	if !s.requireClaudeTag(w, r) || !s.tagBundleExists(w, r.PathValue("id")) {
		return
	}
	for _, t := range s.store.tagTargets[r.PathValue("id")] {
		if t.ID == r.PathValue("tid") {
			writeJSON(w, t)
			return
		}
	}
	notFound(w, "bundle_target")
}

func (s *Server) detachTagBundle(w http.ResponseWriter, r *http.Request) {
	bid := r.PathValue("id")
	if !s.requireClaudeTag(w, r) || !s.tagBundleExists(w, bid) {
		return
	}
	for i, t := range s.store.tagTargets[bid] {
		if t.ID == r.PathValue("tid") {
			s.store.tagTargets[bid] = slices.Delete(s.store.tagTargets[bid], i, i+1)
			writeJSON(w, map[string]string{"id": t.ID, "type": "bundle_target_deleted"})
			return
		}
	}
	notFound(w, "bundle_target")
}

// ClaudeTagIDs returns the seeded Slack workspace (slws_) and bundle ids.
func (s *Server) ClaudeTagIDs() (workspaceID, bundleID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.store.tagWorkspaces[0].ID, s.store.tagBundles[0].ID
}
