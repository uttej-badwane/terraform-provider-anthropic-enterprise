package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/uttej-badwane/terraform-provider-anthropic-enterprise/internal/client"
)

func init() {
	registerDataSource(NewPluginDataSource)
	registerDataSource(NewPluginsDataSource)
	registerDataSource(NewPluginMarketplacesDataSource)
}

var attrTypesPlugin = map[string]attr.Type{
	"id": types.StringType, "name": types.StringType, "display_name": types.StringType, "description": types.StringType,
	"marketplace_id": types.StringType, "owner_type": types.StringType, "owner_user_id": types.StringType,
	"manifest_version": types.StringType, "latest_version_id": types.StringType, "served_version_id": types.StringType,
	"served_version_pinned": types.BoolType, "organization_installation_preference": types.StringType,
	"organization_installation_preference_inherited": types.BoolType,
	"created_at": types.StringType, "updated_at": types.StringType,
}

func pluginAttrs() map[string]schema.Attribute {
	return map[string]schema.Attribute{
		"name":                                 dsString("Name, unique within its marketplace."),
		"display_name":                         dsString("Display name."),
		"description":                          dsString("Description."),
		"marketplace_id":                       dsString("Plugin marketplace it lives in."),
		"owner_type":                           dsString("`organization`, or `user` for a member's own plugin."),
		"owner_user_id":                        dsString("Owning member, for a member's own plugin."),
		"manifest_version":                     dsString("`version` from the manifest."),
		"latest_version_id":                    dsString("Newest stored version."),
		"served_version_id":                    dsString("Version members are served."),
		"served_version_pinned":                dsBool("Whether the served version is pinned."),
		"organization_installation_preference": dsString("Organization-wide installation setting in effect; null for a member's own plugin."),
		"organization_installation_preference_inherited": dsBool("Whether that setting comes from the marketplace default."),
		"created_at": dsString("Creation timestamp."),
		"updated_at": dsString("Last change."),
	}
}

func pluginValues(p *client.Plugin) map[string]attr.Value {
	return map[string]attr.Value{
		"id": types.StringValue(p.ID), "name": types.StringValue(p.Name), "display_name": stringFromPtr(p.DisplayName),
		"description": stringFromPtr(p.Description), "marketplace_id": types.StringValue(p.MarketplaceID),
		"owner_type": types.StringValue(p.Owner.Type), "owner_user_id": stringFromPtr(p.Owner.UserID),
		"manifest_version": stringFromPtr(p.ManifestVersion), "latest_version_id": types.StringValue(p.LatestVersionID),
		"served_version_id": types.StringValue(p.ServedVersionID), "served_version_pinned": types.BoolValue(p.ServedVersionPinned),
		"organization_installation_preference":           stringFromPtr(p.OrganizationInstallationPreference),
		"organization_installation_preference_inherited": boolFromPtrOrNull(p.OrganizationInstallationPreferenceInherited),
		"created_at": types.StringValue(p.CreatedAt), "updated_at": types.StringValue(p.UpdatedAt),
	}
}

// NewPluginDataSource returns the anthropic_plugin data source.
func NewPluginDataSource() datasource.DataSource { return &pluginDataSource{} }

type pluginDataSource struct{ client *client.Client }

func (d *pluginDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_plugin"
}

func (d *pluginDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	attrs := pluginAttrs()
	attrs["id"] = schema.StringAttribute{MarkdownDescription: "Plugin id.", Required: true}
	resp.Schema = schema.Schema{MarkdownDescription: "Reads one plugin. " + pluginAuthNote, Attributes: attrs}
}

func (d *pluginDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.client = clientFromDataSource(req, client.CredEnterprise, &resp.Diagnostics)
}

func (d *pluginDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var id types.String
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("id"), &id)...)
	if resp.Diagnostics.HasError() {
		return
	}
	p, err := d.client.GetPlugin(ctx, id.ValueString())
	if err != nil {
		apiErrorDiag(&resp.Diagnostics, "Error reading plugin", err)
		return
	}
	obj, diags := types.ObjectValue(attrTypesPlugin, pluginValues(p))
	resp.Diagnostics.Append(diags...)
	resp.Diagnostics.Append(resp.State.Set(ctx, obj)...)
}

// NewPluginsDataSource returns the anthropic_plugins data source.
func NewPluginsDataSource() datasource.DataSource { return &pluginsDataSource{} }

type pluginsDataSource struct{ client *client.Client }

type pluginsModel struct {
	MarketplaceID types.String `tfsdk:"marketplace_id"`
	Plugins       types.List   `tfsdk:"plugins"`
}

func (d *pluginsDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_plugins"
}

func (d *pluginsDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	attrs := pluginAttrs()
	attrs["id"] = dsString("Plugin id.")
	resp.Schema = schema.Schema{
		MarkdownDescription: "Lists the organization's plugins, including members' own. " + pluginAuthNote,
		Attributes: map[string]schema.Attribute{
			"marketplace_id": schema.StringAttribute{MarkdownDescription: "Only plugins in this marketplace.", Optional: true},
			"plugins": schema.ListNestedAttribute{
				MarkdownDescription: "Plugins.", Computed: true,
				NestedObject: schema.NestedAttributeObject{Attributes: attrs},
			},
		},
	}
}

func (d *pluginsDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.client = clientFromDataSource(req, client.CredEnterprise, &resp.Diagnostics)
}

func (d *pluginsDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var m pluginsModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	list, err := d.client.ListPlugins(ctx, m.MarketplaceID.ValueString())
	if err != nil {
		apiErrorDiag(&resp.Diagnostics, "Error listing plugins", err)
		return
	}
	objs := make([]attr.Value, 0, len(list))
	for i := range list {
		obj, diags := types.ObjectValue(attrTypesPlugin, pluginValues(&list[i]))
		resp.Diagnostics.Append(diags...)
		objs = append(objs, obj)
	}
	l, diags := types.ListValue(types.ObjectType{AttrTypes: attrTypesPlugin}, objs)
	resp.Diagnostics.Append(diags...)
	m.Plugins = l
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

var attrTypesMarketplace = map[string]attr.Type{
	"id": types.StringType, "name": types.StringType, "source": types.StringType, "owner_type": types.StringType,
	"owner_user_id": types.StringType, "default_installation_preference": types.StringType, "sync_status": types.StringType,
	"last_sync_ended_at": types.StringType, "last_sync_read_sha": types.StringType, "created_at": types.StringType,
}

// NewPluginMarketplacesDataSource returns the anthropic_plugin_marketplaces data source.
func NewPluginMarketplacesDataSource() datasource.DataSource { return &pluginMarketplacesDataSource{} }

type pluginMarketplacesDataSource struct{ client *client.Client }

type pluginMarketplacesModel struct {
	Marketplaces types.List `tfsdk:"marketplaces"`
}

func (d *pluginMarketplacesDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_plugin_marketplaces"
}

func (d *pluginMarketplacesDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Lists the plugin marketplaces: the organization's library, GitHub-synced marketplaces, and " +
			"members' personal ones. " + pluginAuthNote,
		Attributes: map[string]schema.Attribute{
			"marketplaces": schema.ListNestedAttribute{
				MarkdownDescription: "Plugin marketplaces.", Computed: true,
				NestedObject: schema.NestedAttributeObject{Attributes: map[string]schema.Attribute{
					"id":                              dsString("Marketplace id."),
					"name":                            dsString("Name."),
					"source":                          dsString("`manual` for uploads, or where it syncs from, such as `github`."),
					"owner_type":                      dsString("`organization` or `user`."),
					"owner_user_id":                   dsString("Owning member, for a personal marketplace."),
					"default_installation_preference": dsString("Default for its plugins."),
					"sync_status":                     dsString("Result of the latest sync, for a synced marketplace."),
					"last_sync_ended_at":              dsString("When the latest sync ended."),
					"last_sync_read_sha":              dsString("Commit the latest sync read."),
					"created_at":                      dsString("Creation timestamp."),
				}},
			},
		},
	}
}

func (d *pluginMarketplacesDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.client = clientFromDataSource(req, client.CredEnterprise, &resp.Diagnostics)
}

func (d *pluginMarketplacesDataSource) Read(ctx context.Context, _ datasource.ReadRequest, resp *datasource.ReadResponse) {
	list, err := d.client.ListPluginMarketplaces(ctx)
	if err != nil {
		apiErrorDiag(&resp.Diagnostics, "Error listing plugin marketplaces", err)
		return
	}
	objs := make([]attr.Value, 0, len(list))
	for _, m := range list {
		obj, diags := types.ObjectValue(attrTypesMarketplace, map[string]attr.Value{
			"id": types.StringValue(m.ID), "name": types.StringValue(m.Name), "source": types.StringValue(m.Source),
			"owner_type": types.StringValue(m.Owner.Type), "owner_user_id": stringFromPtr(m.Owner.UserID),
			"default_installation_preference": stringFromPtr(m.DefaultInstallationPreference),
			"sync_status":                     stringFromPtr(m.SyncStatus), "last_sync_ended_at": stringFromPtr(m.LastSyncEndedAt),
			"last_sync_read_sha": stringFromPtr(m.LastSyncReadSHA), "created_at": types.StringValue(m.CreatedAt),
		})
		resp.Diagnostics.Append(diags...)
		objs = append(objs, obj)
	}
	l, diags := types.ListValue(types.ObjectType{AttrTypes: attrTypesMarketplace}, objs)
	resp.Diagnostics.Append(diags...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &pluginMarketplacesModel{Marketplaces: l})...)
}
