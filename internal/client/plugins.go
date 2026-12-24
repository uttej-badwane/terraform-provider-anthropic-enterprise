package client

import (
	"context"
	"encoding/json"
	"net/url"
)

// Plugin is a Claude Enterprise plugin.
type Plugin struct {
	ID                                          string          `json:"id"`
	Components                                  json.RawMessage `json:"components"`
	ContentScan                                 json.RawMessage `json:"content_scan"`
	CreatedAt                                   string          `json:"created_at"`
	CreatedBy                                   json.RawMessage `json:"created_by"`
	Description                                 *string         `json:"description"`
	DisplayName                                 *string         `json:"display_name"`
	LatestVersionID                             string          `json:"latest_version_id"`
	ManifestVersion                             *string         `json:"manifest_version"`
	MarketplaceID                               string          `json:"marketplace_id"`
	Name                                        string          `json:"name"`
	OrganizationInstallationPreference          *string         `json:"organization_installation_preference"`
	OrganizationInstallationPreferenceInherited *bool           `json:"organization_installation_preference_inherited"`
	Owner                                       PluginOwner     `json:"owner"`
	Reach                                       json.RawMessage `json:"reach"`
	ServedVersionID                             string          `json:"served_version_id"`
	ServedVersionPinned                         bool            `json:"served_version_pinned"`
	Type                                        string          `json:"type"`
	UpdatedAt                                   string          `json:"updated_at"`
}

// PluginOwner is the organization, or the member who owns a plugin.
type PluginOwner struct {
	Type   string  `json:"type"`
	UserID *string `json:"user_id,omitempty"`
}

// PluginVersion is one stored version of a plugin. Only the id is used.
type PluginVersion struct {
	ID string `json:"id"`
}

// PluginMarketplace holds plugins: the organization's own or a member's.
type PluginMarketplace struct {
	ID                            string      `json:"id"`
	CreatedAt                     string      `json:"created_at"`
	DefaultInstallationPreference *string     `json:"default_installation_preference"`
	LastSyncEndedAt               *string     `json:"last_sync_ended_at"`
	LastSyncReadSHA               *string     `json:"last_sync_read_sha"`
	Name                          string      `json:"name"`
	Owner                         PluginOwner `json:"owner"`
	Source                        string      `json:"source"`
	SyncStatus                    *string     `json:"sync_status"`
	Type                          string      `json:"type"`
}

// PluginInstallationSetting is an organization-wide or group setting.
type PluginInstallationSetting struct {
	CreatedAt              string                   `json:"created_at"`
	InstallationPreference string                   `json:"installation_preference"`
	PluginID               string                   `json:"plugin_id"`
	Target                 PluginInstallationTarget `json:"target"`
	Type                   string                   `json:"type"`
	UpdatedAt              string                   `json:"updated_at"`
}

// PluginInstallationTarget is the organization or an RBAC group.
type PluginInstallationTarget struct {
	Type        string  `json:"type"`
	RBACGroupID *string `json:"rbac_group_id,omitempty"`
}

func pluginPath(id string) string { return orgPath + "/plugins/" + url.PathEscape(id) }

func pluginParts(files []SkillFile) []FilePart { return skillParts(files) }

// ListPlugins lists plugins, optionally in one marketplace.
func (c *Client) ListPlugins(ctx context.Context, marketplaceID string) ([]Plugin, error) {
	var q url.Values
	if marketplaceID != "" {
		q = url.Values{"marketplace_id": {marketplaceID}}
	}
	return listToken[Plugin](ctx, c, CredEnterprise, orgPath+"/plugins", q)
}

// CreatePlugin uploads a plugin's first version. An empty marketplaceID puts
// it in the organization's library marketplace.
func (c *Client) CreatePlugin(ctx context.Context, marketplaceID, releaseNotes string, files []SkillFile) (*Plugin, error) {
	fields := map[string]string{}
	if marketplaceID != "" {
		fields["marketplace_id"] = marketplaceID
	}
	if releaseNotes != "" {
		fields["release_notes"] = releaseNotes
	}
	var out Plugin
	if err := c.postMultipart(context.WithValue(ctx, ctxKeyCreate{}, true), CredEnterprise, orgPath+"/plugins", fields, pluginParts(files), &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// GetPlugin returns one plugin.
func (c *Client) GetPlugin(ctx context.Context, id string) (*Plugin, error) {
	var out Plugin
	if err := c.get(ctx, CredEnterprise, pluginPath(id), nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// DeletePlugin deletes a plugin and every version it holds.
func (c *Client) DeletePlugin(ctx context.Context, id string) error {
	return c.delete(ctx, CredEnterprise, pluginPath(id))
}

// CreatePluginVersion uploads a new version. It is served unless the served
// version is pinned.
func (c *Client) CreatePluginVersion(ctx context.Context, id, releaseNotes string, files []SkillFile) (*PluginVersion, error) {
	fields := map[string]string{}
	if releaseNotes != "" {
		fields["release_notes"] = releaseNotes
	}
	var out PluginVersion
	if err := c.postMultipart(ctx, CredEnterprise, pluginPath(id)+"/versions", fields, pluginParts(files), &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// ListPluginInstallationSettings lists a plugin's installation settings.
func (c *Client) ListPluginInstallationSettings(ctx context.Context, id string) ([]PluginInstallationSetting, error) {
	return listToken[PluginInstallationSetting](ctx, c, CredEnterprise, pluginPath(id)+"/installation_settings", nil)
}

// SetPluginInstallationSetting writes the setting for target: "organization"
// or an rbac_group_ id.
func (c *Client) SetPluginInstallationSetting(ctx context.Context, id, target, preference string) (*PluginInstallationSetting, error) {
	var out PluginInstallationSetting
	body := map[string]string{"installation_preference": preference}
	if err := c.post(ctx, CredEnterprise, pluginPath(id)+"/installation_settings/"+url.PathEscape(target), body, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// RemovePluginInstallationSetting removes the setting for target.
func (c *Client) RemovePluginInstallationSetting(ctx context.Context, id, target string) error {
	return c.delete(ctx, CredEnterprise, pluginPath(id)+"/installation_settings/"+url.PathEscape(target))
}

func marketplacePath(id string) string {
	return orgPath + "/plugin_marketplaces/" + url.PathEscape(id)
}

// ListPluginMarketplaces lists the organization's and members' marketplaces.
func (c *Client) ListPluginMarketplaces(ctx context.Context) ([]PluginMarketplace, error) {
	return listToken[PluginMarketplace](ctx, c, CredEnterprise, orgPath+"/plugin_marketplaces", nil)
}

// GetPluginMarketplace returns one marketplace.
func (c *Client) GetPluginMarketplace(ctx context.Context, id string) (*PluginMarketplace, error) {
	var out PluginMarketplace
	if err := c.get(ctx, CredEnterprise, marketplacePath(id), nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// SetPluginMarketplaceDefault sets an organization marketplace's default
// installation preference. Once set it can be changed but not removed.
func (c *Client) SetPluginMarketplaceDefault(ctx context.Context, id, preference string) (*PluginMarketplace, error) {
	var out PluginMarketplace
	body := map[string]string{"default_installation_preference": preference}
	if err := c.post(ctx, CredEnterprise, marketplacePath(id), body, &out); err != nil {
		return nil, err
	}
	return &out, nil
}
