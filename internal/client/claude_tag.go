package client

import (
	"context"
	"encoding/json"
	"net/url"
)

// BetaClaudeTag is the beta header for the Claude Tag API.
const BetaClaudeTag = "experimental-claude-tag-2026-10-21"

var betaClaudeTag = withBeta(BetaClaudeTag)

const claudeTagPath = orgPath + "/claude_tag"

// ClaudeTagSettings is what a Slack workspace or channel stores. A null
// setting is not set there and is inherited.
type ClaudeTagSettings struct {
	Enabled       *bool      `json:"enabled"`
	EnvironmentID *string    `json:"environment_id"`
	GuestPolicy   *TypedOnly `json:"guest_policy"`
	Instructions  *string    `json:"instructions"`
	Model         *string    `json:"model"`
	ReplyMode     *TypedOnly `json:"reply_mode"`
}

// ClaudeTagSettingsUpdate is a partial update: an unset Opt is left out, a
// null one clears the setting. ReplyMode is never sent as null, because a
// stored reply mode cannot be cleared.
type ClaudeTagSettingsUpdate struct {
	Enabled       Opt[bool]      `json:"enabled,omitzero"`
	EnvironmentID Opt[string]    `json:"environment_id,omitzero"`
	GuestPolicy   Opt[TypedOnly] `json:"guest_policy,omitzero"`
	Instructions  Opt[string]    `json:"instructions,omitzero"`
	Model         Opt[string]    `json:"model,omitzero"`
	ReplyMode     *TypedOnly     `json:"reply_mode,omitempty"`
}

// ClaudeTagSlackWorkspace is a Slack workspace connected to Claude Tag.
type ClaudeTagSlackWorkspace struct {
	ID        string            `json:"id"`
	CreatedAt string            `json:"created_at"`
	Settings  ClaudeTagSettings `json:"settings"`
	Slack     ClaudeTagSlackIDs `json:"slack"`
	Sources   json.RawMessage   `json:"sources"`
	Type      string            `json:"type"`
	UpdatedAt string            `json:"updated_at"`
}

// ClaudeTagSlackIDs are Slack's own identifiers.
type ClaudeTagSlackIDs struct {
	WorkspaceID string `json:"workspace_id"`
	ChannelID   string `json:"channel_id,omitempty"`
}

// ClaudeTagSlackChannel is a Slack channel set up for Claude Tag.
type ClaudeTagSlackChannel struct {
	ID        string            `json:"id"`
	CreatedAt string            `json:"created_at"`
	Settings  ClaudeTagSettings `json:"settings"`
	Slack     ClaudeTagSlackIDs `json:"slack"`
	Sources   json.RawMessage   `json:"sources"`
	Type      string            `json:"type"`
	UpdatedAt string            `json:"updated_at"`
}

// ClaudeTagBundle is a set of plugins, repositories and credentials.
type ClaudeTagBundle struct {
	ID           string  `json:"id"`
	CreatedAt    string  `json:"created_at"`
	Description  *string `json:"description"`
	DisplayName  string  `json:"display_name"`
	Instructions *string `json:"instructions"`
	Type         string  `json:"type"`
	UpdatedAt    string  `json:"updated_at"`
}

// ClaudeTagBundleTarget is one bundle attached to a channel or workspace.
type ClaudeTagBundleTarget struct {
	ID               string  `json:"id"`
	CreatedAt        string  `json:"created_at"`
	Type             string  `json:"type"`
	SlackChannelID   *string `json:"slack_channel_id,omitempty"`
	SlackWorkspaceID *string `json:"slack_workspace_id,omitempty"`
}

// ListClaudeTagSlackWorkspaces lists the organization's Slack workspaces.
func (c *Client) ListClaudeTagSlackWorkspaces(ctx context.Context) ([]ClaudeTagSlackWorkspace, error) {
	return listToken[ClaudeTagSlackWorkspace](ctx, c, CredEnterprise, claudeTagPath+"/slack_workspaces", nil, betaClaudeTag)
}

// GetClaudeTagSlackWorkspace returns one workspace with what it stores.
func (c *Client) GetClaudeTagSlackWorkspace(ctx context.Context, id string) (*ClaudeTagSlackWorkspace, error) {
	var out ClaudeTagSlackWorkspace
	if err := c.get(ctx, CredEnterprise, claudeTagPath+"/slack_workspaces/"+url.PathEscape(id), nil, &out, betaClaudeTag); err != nil {
		return nil, err
	}
	return &out, nil
}

// UpdateClaudeTagSlackWorkspace changes the settings a workspace stores.
func (c *Client) UpdateClaudeTagSlackWorkspace(ctx context.Context, id string, in ClaudeTagSettingsUpdate) (*ClaudeTagSlackWorkspace, error) {
	var out ClaudeTagSlackWorkspace
	body := map[string]any{"settings": in}
	if err := c.post(ctx, CredEnterprise, claudeTagPath+"/slack_workspaces/"+url.PathEscape(id), body, &out, betaClaudeTag); err != nil {
		return nil, err
	}
	return &out, nil
}

// ListClaudeTagSlackChannels lists the channels set up in one Slack
// workspace, named by Slack's own workspace id (T...).
func (c *Client) ListClaudeTagSlackChannels(ctx context.Context, slackWorkspaceID string) ([]ClaudeTagSlackChannel, error) {
	q := url.Values{"slack_workspace_id": {slackWorkspaceID}}
	return listToken[ClaudeTagSlackChannel](ctx, c, CredEnterprise, claudeTagPath+"/slack_channels", q, betaClaudeTag)
}

// SetUpClaudeTagSlackChannel sets a channel up, or returns it if it already
// is. Settings are applied as an update applies them.
func (c *Client) SetUpClaudeTagSlackChannel(ctx context.Context, slack ClaudeTagSlackIDs, settings *ClaudeTagSettingsUpdate) (*ClaudeTagSlackChannel, error) {
	var out ClaudeTagSlackChannel
	body := map[string]any{"slack": slack}
	if settings != nil {
		body["settings"] = settings
	}
	if err := c.create(ctx, CredEnterprise, claudeTagPath+"/slack_channels", body, &out, betaClaudeTag); err != nil {
		return nil, err
	}
	return &out, nil
}

// GetClaudeTagSlackChannel returns one channel with what it stores.
func (c *Client) GetClaudeTagSlackChannel(ctx context.Context, id string) (*ClaudeTagSlackChannel, error) {
	var out ClaudeTagSlackChannel
	if err := c.get(ctx, CredEnterprise, claudeTagPath+"/slack_channels/"+url.PathEscape(id), nil, &out, betaClaudeTag); err != nil {
		return nil, err
	}
	return &out, nil
}

// UpdateClaudeTagSlackChannel changes the settings a channel stores.
func (c *Client) UpdateClaudeTagSlackChannel(ctx context.Context, id string, in ClaudeTagSettingsUpdate) (*ClaudeTagSlackChannel, error) {
	var out ClaudeTagSlackChannel
	body := map[string]any{"settings": in}
	if err := c.post(ctx, CredEnterprise, claudeTagPath+"/slack_channels/"+url.PathEscape(id), body, &out, betaClaudeTag); err != nil {
		return nil, err
	}
	return &out, nil
}

// RemoveClaudeTagSlackChannel removes a channel and, in the background,
// deletes its sessions, transcripts, memory and routines. Irreversible.
func (c *Client) RemoveClaudeTagSlackChannel(ctx context.Context, id string) error {
	return c.delete(ctx, CredEnterprise, claudeTagPath+"/slack_channels/"+url.PathEscape(id), betaClaudeTag)
}

// ListClaudeTagBundles lists the organization's bundles.
func (c *Client) ListClaudeTagBundles(ctx context.Context) ([]ClaudeTagBundle, error) {
	return listToken[ClaudeTagBundle](ctx, c, CredEnterprise, claudeTagPath+"/bundles", nil, betaClaudeTag)
}

func bundleTargetsPath(bundleID string) string {
	return claudeTagPath + "/bundles/" + url.PathEscape(bundleID) + "/targets"
}

// ListClaudeTagBundleTargets lists where a bundle is attached.
func (c *Client) ListClaudeTagBundleTargets(ctx context.Context, bundleID string) ([]ClaudeTagBundleTarget, error) {
	return listToken[ClaudeTagBundleTarget](ctx, c, CredEnterprise, bundleTargetsPath(bundleID), nil, betaClaudeTag)
}

// AttachClaudeTagBundle attaches a bundle to a slack_channel (slch_) or a
// slack_workspace (slws_). Attaching twice returns the existing target.
func (c *Client) AttachClaudeTagBundle(ctx context.Context, bundleID, targetType, targetID string) (*ClaudeTagBundleTarget, error) {
	var out ClaudeTagBundleTarget
	body := map[string]any{"target": map[string]string{"type": targetType, targetType + "_id": targetID}}
	if err := c.create(ctx, CredEnterprise, bundleTargetsPath(bundleID), body, &out, betaClaudeTag); err != nil {
		return nil, err
	}
	return &out, nil
}

// GetClaudeTagBundleTarget returns one bundle target.
func (c *Client) GetClaudeTagBundleTarget(ctx context.Context, bundleID, targetID string) (*ClaudeTagBundleTarget, error) {
	var out ClaudeTagBundleTarget
	if err := c.get(ctx, CredEnterprise, bundleTargetsPath(bundleID)+"/"+url.PathEscape(targetID), nil, &out, betaClaudeTag); err != nil {
		return nil, err
	}
	return &out, nil
}

// DetachClaudeTagBundle detaches a bundle from its target.
func (c *Client) DetachClaudeTagBundle(ctx context.Context, bundleID, targetID string) error {
	return c.delete(ctx, CredEnterprise, bundleTargetsPath(bundleID)+"/"+url.PathEscape(targetID), betaClaudeTag)
}
