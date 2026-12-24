package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/uttej-badwane/terraform-provider-anthropic-enterprise/internal/client"
)

func init() {
	registerDataSource(NewClaudeTagSlackWorkspacesDataSource)
	registerDataSource(NewClaudeTagSlackChannelsDataSource)
	registerDataSource(NewClaudeTagBundlesDataSource)
}

var attrTypesTagSettings = map[string]attr.Type{
	"enabled": types.BoolType, "environment_id": types.StringType, "guest_policy": types.StringType,
	"instructions": types.StringType, "model": types.StringType, "reply_mode": types.StringType,
}

var attrTypesTagPlace = map[string]attr.Type{
	"id": types.StringType, "slack_workspace_id": types.StringType, "slack_channel_id": types.StringType,
	"settings": types.ObjectType{AttrTypes: attrTypesTagSettings}, "created_at": types.StringType, "updated_at": types.StringType,
}

func tagPlaceAttrs() map[string]schema.Attribute {
	return map[string]schema.Attribute{
		"id":                 dsString("Claude Tag's id (`slws_...` or `slch_...`)."),
		"slack_workspace_id": dsString("Slack's workspace id."),
		"slack_channel_id":   dsString("Slack's channel id; null for a workspace."),
		"settings": schema.SingleNestedAttribute{
			MarkdownDescription: "Settings stored at this level. Null settings are inherited.",
			Computed:            true,
			Attributes: map[string]schema.Attribute{
				"enabled":        dsBool("Whether Claude answers here."),
				"environment_id": dsString("Managed Agents environment."),
				"guest_policy":   dsString("`allow`, `restrict` or `channel_only`."),
				"instructions":   dsString("Instructions."),
				"model":          dsString("Model."),
				"reply_mode":     dsString("When Claude replies; channels only."),
			},
		},
		"created_at": dsString("Creation timestamp."),
		"updated_at": dsString("Last change."),
	}
}

func tagPlaceObject(id string, slack client.ClaudeTagSlackIDs, st client.ClaudeTagSettings, created, updated string) (types.Object, diag.Diagnostics) {
	gp, rm := types.StringNull(), types.StringNull()
	if st.GuestPolicy != nil {
		gp = types.StringValue(st.GuestPolicy.Type)
	}
	if st.ReplyMode != nil {
		rm = types.StringValue(st.ReplyMode.Type)
	}
	settings, d1 := types.ObjectValue(attrTypesTagSettings, map[string]attr.Value{
		"enabled": boolFromPtrOrNull(st.Enabled), "environment_id": stringFromPtr(st.EnvironmentID), "guest_policy": gp,
		"instructions": stringFromPtr(st.Instructions), "model": stringFromPtr(st.Model), "reply_mode": rm,
	})
	ch := types.StringNull()
	if slack.ChannelID != "" {
		ch = types.StringValue(slack.ChannelID)
	}
	obj, d2 := types.ObjectValue(attrTypesTagPlace, map[string]attr.Value{
		"id": types.StringValue(id), "slack_workspace_id": types.StringValue(slack.WorkspaceID), "slack_channel_id": ch,
		"settings": settings, "created_at": types.StringValue(created), "updated_at": types.StringValue(updated),
	})
	return obj, append(d1, d2...)
}

// --- anthropic_claude_tag_slack_workspaces ---

// NewClaudeTagSlackWorkspacesDataSource returns the anthropic_claude_tag_slack_workspaces data source.
func NewClaudeTagSlackWorkspacesDataSource() datasource.DataSource { return &tagWorkspacesDataSource{} }

type tagWorkspacesDataSource struct{ client *client.Client }

type tagWorkspacesModel struct {
	Workspaces types.List `tfsdk:"workspaces"`
}

func (d *tagWorkspacesDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_claude_tag_slack_workspaces"
}

func (d *tagWorkspacesDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Lists the Slack workspaces connected to Claude Tag and their settings. " + claudeTagAuthNote,
		Attributes: map[string]schema.Attribute{
			"workspaces": schema.ListNestedAttribute{
				MarkdownDescription: "Connected workspaces.", Computed: true,
				NestedObject: schema.NestedAttributeObject{Attributes: tagPlaceAttrs()},
			},
		},
	}
}

func (d *tagWorkspacesDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.client = clientFromDataSource(req, client.CredEnterprise, &resp.Diagnostics)
}

func (d *tagWorkspacesDataSource) Read(ctx context.Context, _ datasource.ReadRequest, resp *datasource.ReadResponse) {
	list, err := d.client.ListClaudeTagSlackWorkspaces(ctx)
	if err != nil {
		apiErrorDiag(&resp.Diagnostics, "Error listing Claude Tag workspaces", err)
		return
	}
	objs := make([]attr.Value, 0, len(list))
	for _, ws := range list {
		obj, diags := tagPlaceObject(ws.ID, ws.Slack, ws.Settings, ws.CreatedAt, ws.UpdatedAt)
		resp.Diagnostics.Append(diags...)
		objs = append(objs, obj)
	}
	l, diags := types.ListValue(types.ObjectType{AttrTypes: attrTypesTagPlace}, objs)
	resp.Diagnostics.Append(diags...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &tagWorkspacesModel{Workspaces: l})...)
}

// --- anthropic_claude_tag_slack_channels ---

// NewClaudeTagSlackChannelsDataSource returns the anthropic_claude_tag_slack_channels data source.
func NewClaudeTagSlackChannelsDataSource() datasource.DataSource { return &tagChannelsDataSource{} }

type tagChannelsDataSource struct{ client *client.Client }

type tagChannelsModel struct {
	SlackWorkspaceID types.String `tfsdk:"slack_workspace_id"`
	Channels         types.List   `tfsdk:"channels"`
}

func (d *tagChannelsDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_claude_tag_slack_channels"
}

func (d *tagChannelsDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Lists the channels of one Slack workspace that are set up for Claude Tag. " + claudeTagAuthNote,
		Attributes: map[string]schema.Attribute{
			"slack_workspace_id": schema.StringAttribute{MarkdownDescription: "Slack's workspace id, such as `T0123ABCD`.", Required: true},
			"channels": schema.ListNestedAttribute{
				MarkdownDescription: "Channels.", Computed: true,
				NestedObject: schema.NestedAttributeObject{Attributes: tagPlaceAttrs()},
			},
		},
	}
}

func (d *tagChannelsDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.client = clientFromDataSource(req, client.CredEnterprise, &resp.Diagnostics)
}

func (d *tagChannelsDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var m tagChannelsModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	list, err := d.client.ListClaudeTagSlackChannels(ctx, m.SlackWorkspaceID.ValueString())
	if err != nil {
		apiErrorDiag(&resp.Diagnostics, "Error listing Claude Tag channels", err)
		return
	}
	objs := make([]attr.Value, 0, len(list))
	for _, c := range list {
		obj, diags := tagPlaceObject(c.ID, c.Slack, c.Settings, c.CreatedAt, c.UpdatedAt)
		resp.Diagnostics.Append(diags...)
		objs = append(objs, obj)
	}
	l, diags := types.ListValue(types.ObjectType{AttrTypes: attrTypesTagPlace}, objs)
	resp.Diagnostics.Append(diags...)
	m.Channels = l
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

// --- anthropic_claude_tag_bundles ---

// NewClaudeTagBundlesDataSource returns the anthropic_claude_tag_bundles data source.
func NewClaudeTagBundlesDataSource() datasource.DataSource { return &tagBundlesDataSource{} }

type tagBundlesDataSource struct{ client *client.Client }

type tagBundlesModel struct {
	Bundles types.List `tfsdk:"bundles"`
}

var attrTypesTagBundle = map[string]attr.Type{
	"id": types.StringType, "display_name": types.StringType, "description": types.StringType,
	"instructions": types.StringType, "created_at": types.StringType, "updated_at": types.StringType,
}

func (d *tagBundlesDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_claude_tag_bundles"
}

func (d *tagBundlesDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Lists the Claude Tag bundles, for attaching with `anthropic_claude_tag_bundle_target`. " + claudeTagAuthNote,
		Attributes: map[string]schema.Attribute{
			"bundles": schema.ListNestedAttribute{
				MarkdownDescription: "Bundles.", Computed: true,
				NestedObject: schema.NestedAttributeObject{Attributes: map[string]schema.Attribute{
					"id":           dsString("Bundle id (`capp_...`)."),
					"display_name": dsString("Display name."),
					"description":  dsString("Description."),
					"instructions": dsString("Instructions the bundle adds."),
					"created_at":   dsString("Creation timestamp."),
					"updated_at":   dsString("Last change."),
				}},
			},
		},
	}
}

func (d *tagBundlesDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.client = clientFromDataSource(req, client.CredEnterprise, &resp.Diagnostics)
}

func (d *tagBundlesDataSource) Read(ctx context.Context, _ datasource.ReadRequest, resp *datasource.ReadResponse) {
	list, err := d.client.ListClaudeTagBundles(ctx)
	if err != nil {
		apiErrorDiag(&resp.Diagnostics, "Error listing Claude Tag bundles", err)
		return
	}
	objs := make([]attr.Value, 0, len(list))
	for _, b := range list {
		obj, diags := types.ObjectValue(attrTypesTagBundle, map[string]attr.Value{
			"id": types.StringValue(b.ID), "display_name": types.StringValue(b.DisplayName), "description": stringFromPtr(b.Description),
			"instructions": stringFromPtr(b.Instructions), "created_at": types.StringValue(b.CreatedAt), "updated_at": types.StringValue(b.UpdatedAt),
		})
		resp.Diagnostics.Append(diags...)
		objs = append(objs, obj)
	}
	l, diags := types.ListValue(types.ObjectType{AttrTypes: attrTypesTagBundle}, objs)
	resp.Diagnostics.Append(diags...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &tagBundlesModel{Bundles: l})...)
}
