package provider

import (
	"context"
	"regexp"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/uttej-badwane/terraform-provider-anthropic-enterprise/internal/client"
)

func init() {
	registerResource(NewClaudeTagSlackWorkspaceResource)
	registerResource(NewClaudeTagSlackChannelResource)
	registerResource(NewClaudeTagBundleTargetResource)
}

const claudeTagAuthNote = "Requires `enterprise_api_key` holding an organization-level Claude Enterprise key with " +
	"the `read:claude_tag` and `write:claude_tag` scopes. Experimental (`" + client.BetaClaudeTag + "`): the API may " +
	"change without notice."

var (
	slackWorkspaceIDRe = regexp.MustCompile(`^[TE][A-Z0-9]+$`)
	slackChannelIDRe   = regexp.MustCompile(`^[CG][A-Z0-9]+$`)
)

// claudeTagSettings is the part shared by a workspace and a channel. A null
// setting is inherited: from the workspace for a channel, else the default.
type claudeTagSettings struct {
	Enabled       types.Bool   `tfsdk:"enabled"`
	EnvironmentID types.String `tfsdk:"environment_id"`
	GuestPolicy   types.String `tfsdk:"guest_policy"`
	Instructions  types.String `tfsdk:"instructions"`
	Model         types.String `tfsdk:"model"`
}

func claudeTagSettingsAttrs(level string) map[string]schema.Attribute {
	inherit := "Unset inherits the default."
	if level == "channel" {
		inherit = "Unset inherits the workspace's setting."
	}
	return map[string]schema.Attribute{
		"enabled": schema.BoolAttribute{
			MarkdownDescription: "Whether Claude answers in this " + level + ". " + inherit,
			Optional:            true,
		},
		"environment_id": schema.StringAttribute{
			MarkdownDescription: "Managed Agents environment Claude's sessions run in. " + inherit,
			Optional:            true,
		},
		"guest_policy": schema.StringAttribute{
			MarkdownDescription: "Who besides full members can use Claude: `allow`, `restrict` or `channel_only`. " + inherit,
			Optional:            true,
			Validators:          []validator.String{stringvalidator.OneOf("allow", "restrict", "channel_only")},
		},
		"instructions": schema.StringAttribute{
			MarkdownDescription: "Instructions Claude follows here, at most 8,192 characters. " + inherit,
			Optional:            true,
			Validators:          []validator.String{stringvalidator.LengthBetween(1, 8192)},
		},
		"model": schema.StringAttribute{
			MarkdownDescription: "Model Claude uses, such as `claude-opus-5-6`. " + inherit,
			Optional:            true,
		},
	}
}

func optString(v types.String) client.Opt[string] {
	if v.IsNull() {
		return client.Null[string]()
	}
	return client.Some(v.ValueString())
}

// update sends every setting, so one left out of the configuration is
// cleared and inherited again.
func (s claudeTagSettings) update() client.ClaudeTagSettingsUpdate {
	u := client.ClaudeTagSettingsUpdate{
		EnvironmentID: optString(s.EnvironmentID),
		Instructions:  optString(s.Instructions),
		Model:         optString(s.Model),
		Enabled:       client.Null[bool](),
		GuestPolicy:   client.Null[client.TypedOnly](),
	}
	if !s.Enabled.IsNull() {
		u.Enabled = client.Some(s.Enabled.ValueBool())
	}
	if !s.GuestPolicy.IsNull() {
		u.GuestPolicy = client.Some(client.TypedOnly{Type: s.GuestPolicy.ValueString()})
	}
	return u
}

func flattenClaudeTagSettings(st client.ClaudeTagSettings) claudeTagSettings {
	out := claudeTagSettings{
		Enabled:       boolFromPtrOrNull(st.Enabled),
		EnvironmentID: stringFromPtr(st.EnvironmentID),
		Instructions:  stringFromPtr(st.Instructions),
		Model:         stringFromPtr(st.Model),
		GuestPolicy:   types.StringNull(),
	}
	if st.GuestPolicy != nil {
		out.GuestPolicy = types.StringValue(st.GuestPolicy.Type)
	}
	return out
}

func clearedSettings() claudeTagSettings {
	return claudeTagSettings{
		Enabled: types.BoolNull(), EnvironmentID: types.StringNull(), GuestPolicy: types.StringNull(),
		Instructions: types.StringNull(), Model: types.StringNull(),
	}
}

// --- anthropic_claude_tag_slack_workspace -----------------------------------------

var (
	_ resource.Resource                = &claudeTagWorkspaceResource{}
	_ resource.ResourceWithConfigure   = &claudeTagWorkspaceResource{}
	_ resource.ResourceWithImportState = &claudeTagWorkspaceResource{}
)

// NewClaudeTagSlackWorkspaceResource returns the anthropic_claude_tag_slack_workspace resource.
func NewClaudeTagSlackWorkspaceResource() resource.Resource { return &claudeTagWorkspaceResource{} }

type claudeTagWorkspaceResource struct{ client *client.Client }

type claudeTagWorkspaceModel struct {
	ID               types.String `tfsdk:"id"`
	SlackWorkspaceID types.String `tfsdk:"slack_workspace_id"`
	claudeTagSettings
}

func (r *claudeTagWorkspaceResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_claude_tag_slack_workspace"
}

func (r *claudeTagWorkspaceResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	attrs := claudeTagSettingsAttrs("workspace")
	attrs["id"] = schema.StringAttribute{MarkdownDescription: "Claude Tag's id for the workspace (`slws_...`).", Computed: true, PlanModifiers: useState()}
	attrs["slack_workspace_id"] = schema.StringAttribute{
		MarkdownDescription: "Slack's id for the workspace, such as `T0123ABCD`. The workspace must already be connected to Claude Tag.",
		Required:            true,
		Validators:          []validator.String{stringvalidator.RegexMatches(slackWorkspaceIDRe, "must be a Slack workspace id, such as T0123ABCD")},
		PlanModifiers:       replaceString(),
	}
	resp.Schema = schema.Schema{
		MarkdownDescription: "Claude Tag's settings for a connected Slack workspace, which its channels inherit. " +
			"Connecting the workspace happens in Slack and claude.ai; this resource only manages the settings.\n\n" +
			claudeTagAuthNote + "\n\nSettings left out are cleared. Destroy clears every setting; the workspace stays connected.",
		Attributes: attrs,
	}
}

func (r *claudeTagWorkspaceResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = clientFromResource(req, client.CredEnterprise, &resp.Diagnostics)
}

// resolve finds Claude Tag's id for a Slack workspace id.
func (r *claudeTagWorkspaceResource) resolve(ctx context.Context, slackID string) (string, error) {
	list, err := r.client.ListClaudeTagSlackWorkspaces(ctx)
	if err != nil {
		return "", err
	}
	for _, ws := range list {
		if ws.Slack.WorkspaceID == slackID {
			return ws.ID, nil
		}
	}
	return "", &notConnectedError{slackID}
}

type notConnectedError struct{ id string }

func (e *notConnectedError) Error() string {
	return "Slack workspace " + e.id + " is not connected to Claude Tag. Connect it in Slack first."
}

func (r *claudeTagWorkspaceResource) write(ctx context.Context, m *claudeTagWorkspaceModel) error {
	ws, err := r.client.UpdateClaudeTagSlackWorkspace(ctx, m.ID.ValueString(), m.update())
	if err != nil {
		return err
	}
	m.claudeTagSettings = flattenClaudeTagSettings(ws.Settings)
	return nil
}

func (r *claudeTagWorkspaceResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan claudeTagWorkspaceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	id, err := r.resolve(ctx, plan.SlackWorkspaceID.ValueString())
	if err != nil {
		resp.Diagnostics.AddAttributeError(path.Root("slack_workspace_id"), "Slack workspace not found", err.Error())
		return
	}
	plan.ID = types.StringValue(id)
	if err := r.write(ctx, &plan); err != nil {
		apiErrorDiag(&resp.Diagnostics, "Error updating Claude Tag workspace settings", err)
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *claudeTagWorkspaceResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state claudeTagWorkspaceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if state.ID.IsNull() { // imported by Slack id
		id, err := r.resolve(ctx, state.SlackWorkspaceID.ValueString())
		if err != nil {
			resp.Diagnostics.AddError("Slack workspace not found", err.Error())
			return
		}
		state.ID = types.StringValue(id)
	}
	ws, err := r.client.GetClaudeTagSlackWorkspace(ctx, state.ID.ValueString())
	if err != nil {
		if client.IsNotFound(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		apiErrorDiag(&resp.Diagnostics, "Error reading Claude Tag workspace", err)
		return
	}
	state.SlackWorkspaceID = types.StringValue(ws.Slack.WorkspaceID)
	state.claudeTagSettings = flattenClaudeTagSettings(ws.Settings)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *claudeTagWorkspaceResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan claudeTagWorkspaceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.write(ctx, &plan); err != nil {
		apiErrorDiag(&resp.Diagnostics, "Error updating Claude Tag workspace settings", err)
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *claudeTagWorkspaceResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state claudeTagWorkspaceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	state.claudeTagSettings = clearedSettings()
	if err := r.write(ctx, &state); err != nil && !client.IsNotFound(err) {
		apiErrorDiag(&resp.Diagnostics, "Error clearing Claude Tag workspace settings", err)
	}
}

// ImportState takes Slack's workspace id, as configured.
func (r *claudeTagWorkspaceResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("slack_workspace_id"), req, resp)
}

// --- anthropic_claude_tag_slack_channel --------------------------------------------

var (
	_ resource.Resource                = &claudeTagChannelResource{}
	_ resource.ResourceWithConfigure   = &claudeTagChannelResource{}
	_ resource.ResourceWithImportState = &claudeTagChannelResource{}
)

// NewClaudeTagSlackChannelResource returns the anthropic_claude_tag_slack_channel resource.
func NewClaudeTagSlackChannelResource() resource.Resource { return &claudeTagChannelResource{} }

type claudeTagChannelResource struct{ client *client.Client }

type claudeTagChannelModel struct {
	ID               types.String `tfsdk:"id"`
	SlackWorkspaceID types.String `tfsdk:"slack_workspace_id"`
	SlackChannelID   types.String `tfsdk:"slack_channel_id"`
	ReplyMode        types.String `tfsdk:"reply_mode"`
	RemoveOnDestroy  types.Bool   `tfsdk:"remove_on_destroy"`
	claudeTagSettings
}

func (r *claudeTagChannelResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_claude_tag_slack_channel"
}

func (r *claudeTagChannelResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	attrs := claudeTagSettingsAttrs("channel")
	attrs["id"] = schema.StringAttribute{MarkdownDescription: "Claude Tag's id for the channel (`slch_...`).", Computed: true, PlanModifiers: useState()}
	attrs["slack_workspace_id"] = schema.StringAttribute{
		MarkdownDescription: "Slack's id for the workspace, such as `T0123ABCD`.",
		Required:            true,
		Validators:          []validator.String{stringvalidator.RegexMatches(slackWorkspaceIDRe, "must be a Slack workspace id, such as T0123ABCD")},
		PlanModifiers:       replaceString(),
	}
	attrs["slack_channel_id"] = schema.StringAttribute{
		MarkdownDescription: "Slack's id for the channel, such as `C0123ABCD`. Claude must already be a member of it.",
		Required:            true,
		Validators:          []validator.String{stringvalidator.RegexMatches(slackChannelIDRe, "must be a Slack channel id, such as C0123ABCD")},
		PlanModifiers:       replaceString(),
	}
	attrs["reply_mode"] = schema.StringAttribute{
		MarkdownDescription: "When Claude replies: `automatic`, `mention_only`, `always_awake` or `thread`. The API cannot " +
			"clear a stored mode, so leaving this unset keeps whatever is stored.",
		Optional:      true,
		Computed:      true,
		Validators:    []validator.String{stringvalidator.OneOf("automatic", "mention_only", "always_awake", "thread")},
		PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
	}
	attrs["remove_on_destroy"] = schema.BoolAttribute{
		MarkdownDescription: "Whether destroy removes the channel from Claude Tag. Defaults to `false`, which only clears " +
			"the settings. Removal turns Claude off in the channel first, then deletes its settings, bundle targets, " +
			"sessions, transcripts, memory, routines and published artifacts. **None of it can be restored.**",
		Optional: true,
		Computed: true,
		Default:  booldefault.StaticBool(false),
	}
	resp.Schema = schema.Schema{
		MarkdownDescription: "Sets up a Slack channel for Claude Tag and manages its settings, which override the " +
			"workspace's.\n\n" + claudeTagAuthNote + "\n\nSettings left out are cleared and inherited from the workspace.",
		Attributes: attrs,
	}
}

func (r *claudeTagChannelResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = clientFromResource(req, client.CredEnterprise, &resp.Diagnostics)
}

func (m *claudeTagChannelModel) update() client.ClaudeTagSettingsUpdate {
	u := m.claudeTagSettings.update()
	if !m.ReplyMode.IsNull() && !m.ReplyMode.IsUnknown() {
		u.ReplyMode = &client.TypedOnly{Type: m.ReplyMode.ValueString()}
	}
	return u
}

func flattenClaudeTagChannel(c *client.ClaudeTagSlackChannel, m *claudeTagChannelModel) {
	m.ID = types.StringValue(c.ID)
	m.SlackWorkspaceID = types.StringValue(c.Slack.WorkspaceID)
	m.SlackChannelID = types.StringValue(c.Slack.ChannelID)
	m.claudeTagSettings = flattenClaudeTagSettings(c.Settings)
	m.ReplyMode = types.StringNull()
	if c.Settings.ReplyMode != nil {
		m.ReplyMode = types.StringValue(c.Settings.ReplyMode.Type)
	}
}

func (r *claudeTagChannelResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan claudeTagChannelModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	u := plan.update()
	c, err := r.client.SetUpClaudeTagSlackChannel(ctx, client.ClaudeTagSlackIDs{
		WorkspaceID: plan.SlackWorkspaceID.ValueString(), ChannelID: plan.SlackChannelID.ValueString(),
	}, &u)
	if err != nil {
		apiErrorDiag(&resp.Diagnostics, "Error setting up Claude Tag channel", err)
		return
	}
	flattenClaudeTagChannel(c, &plan)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *claudeTagChannelResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state claudeTagChannelModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	c, err := r.client.GetClaudeTagSlackChannel(ctx, state.ID.ValueString())
	if err != nil {
		// A removed channel that is set up again gets a new id, so a 404 means
		// this one is gone and the next apply sets the channel up again.
		if client.IsNotFound(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		apiErrorDiag(&resp.Diagnostics, "Error reading Claude Tag channel", err)
		return
	}
	flattenClaudeTagChannel(c, &state)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *claudeTagChannelResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan claudeTagChannelModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	c, err := r.client.UpdateClaudeTagSlackChannel(ctx, plan.ID.ValueString(), plan.update())
	if err != nil {
		apiErrorDiag(&resp.Diagnostics, "Error updating Claude Tag channel", err)
		return
	}
	flattenClaudeTagChannel(c, &plan)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *claudeTagChannelResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state claudeTagChannelModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	cleared := clearedSettings()
	if state.RemoveOnDestroy.ValueBool() {
		cleared.Enabled = types.BoolValue(false) // the API refuses to remove a channel Claude is on in
	}
	state.claudeTagSettings = cleared
	state.ReplyMode = types.StringNull()
	if _, err := r.client.UpdateClaudeTagSlackChannel(ctx, state.ID.ValueString(), state.update()); err != nil {
		if !client.IsNotFound(err) {
			apiErrorDiag(&resp.Diagnostics, "Error clearing Claude Tag channel settings", err)
		}
		return
	}
	if state.RemoveOnDestroy.ValueBool() {
		if err := r.client.RemoveClaudeTagSlackChannel(ctx, state.ID.ValueString()); err != nil && !client.IsNotFound(err) {
			apiErrorDiag(&resp.Diagnostics, "Error removing Claude Tag channel", err)
		}
	}
}

func (r *claudeTagChannelResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("remove_on_destroy"), false)...)
}

// --- anthropic_claude_tag_bundle_target ----------------------------------------------

var (
	_ resource.Resource                   = &claudeTagBundleTargetResource{}
	_ resource.ResourceWithConfigure      = &claudeTagBundleTargetResource{}
	_ resource.ResourceWithImportState    = &claudeTagBundleTargetResource{}
	_ resource.ResourceWithValidateConfig = &claudeTagBundleTargetResource{}
)

// NewClaudeTagBundleTargetResource returns the anthropic_claude_tag_bundle_target resource.
func NewClaudeTagBundleTargetResource() resource.Resource { return &claudeTagBundleTargetResource{} }

type claudeTagBundleTargetResource struct{ client *client.Client }

type claudeTagBundleTargetModel struct {
	ID          types.String `tfsdk:"id"`
	BundleID    types.String `tfsdk:"bundle_id"`
	ChannelID   types.String `tfsdk:"channel_id"`
	WorkspaceID types.String `tfsdk:"workspace_id"`
	CreatedAt   types.String `tfsdk:"created_at"`
}

func (r *claudeTagBundleTargetResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_claude_tag_bundle_target"
}

func (r *claudeTagBundleTargetResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Attaches a Claude Tag bundle (the plugins, repositories, credentials and domains Claude can " +
			"use) to a channel or a whole workspace. Bundles themselves are made in claude.ai.\n\n" + claudeTagAuthNote +
			"\n\nDestroy detaches the bundle.",
		Attributes: map[string]schema.Attribute{
			"id":        schema.StringAttribute{MarkdownDescription: "Bundle target id (`btgt_...`).", Computed: true, PlanModifiers: useState()},
			"bundle_id": schema.StringAttribute{MarkdownDescription: "Bundle id (`capp_...`).", Required: true, PlanModifiers: replaceString()},
			"channel_id": schema.StringAttribute{
				MarkdownDescription: "Claude Tag's id for a set-up channel (`slch_...`), such as `anthropic_claude_tag_slack_channel.x.id`. Exactly one of `channel_id` and `workspace_id`.",
				Optional:            true,
				Validators:          []validator.String{stringvalidator.RegexMatches(regexp.MustCompile(`^slch_`), "must be a slch_ id")},
				PlanModifiers:       replaceString(),
			},
			"workspace_id": schema.StringAttribute{
				MarkdownDescription: "Claude Tag's id for a connected workspace (`slws_...`), such as `anthropic_claude_tag_slack_workspace.x.id`.",
				Optional:            true,
				Validators:          []validator.String{stringvalidator.RegexMatches(regexp.MustCompile(`^slws_`), "must be a slws_ id")},
				PlanModifiers:       replaceString(),
			},
			"created_at": schema.StringAttribute{MarkdownDescription: "When it was attached.", Computed: true, PlanModifiers: useState()},
		},
	}
}

func (r *claudeTagBundleTargetResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var cfg claudeTagBundleTargetModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &cfg)...)
	if resp.Diagnostics.HasError() || cfg.ChannelID.IsUnknown() || cfg.WorkspaceID.IsUnknown() {
		return
	}
	if cfg.ChannelID.IsNull() == cfg.WorkspaceID.IsNull() {
		resp.Diagnostics.AddError("Set exactly one target", "Set exactly one of channel_id and workspace_id.")
	}
}

func (r *claudeTagBundleTargetResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = clientFromResource(req, client.CredEnterprise, &resp.Diagnostics)
}

func flattenBundleTarget(t *client.ClaudeTagBundleTarget, m *claudeTagBundleTargetModel) {
	m.ID = types.StringValue(t.ID)
	m.ChannelID = stringFromPtr(t.SlackChannelID)
	m.WorkspaceID = stringFromPtr(t.SlackWorkspaceID)
	m.CreatedAt = types.StringValue(t.CreatedAt)
}

func (r *claudeTagBundleTargetResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan claudeTagBundleTargetModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	kind, target := "slack_channel", plan.ChannelID.ValueString()
	if plan.ChannelID.IsNull() {
		kind, target = "slack_workspace", plan.WorkspaceID.ValueString()
	}
	t, err := r.client.AttachClaudeTagBundle(ctx, plan.BundleID.ValueString(), kind, target)
	if err != nil {
		apiErrorDiag(&resp.Diagnostics, "Error attaching Claude Tag bundle", err)
		return
	}
	flattenBundleTarget(t, &plan)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *claudeTagBundleTargetResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state claudeTagBundleTargetModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	t, err := r.client.GetClaudeTagBundleTarget(ctx, state.BundleID.ValueString(), state.ID.ValueString())
	if err != nil {
		if client.IsNotFound(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		apiErrorDiag(&resp.Diagnostics, "Error reading Claude Tag bundle target", err)
		return
	}
	flattenBundleTarget(t, &state)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

// Update is never called: every configurable attribute forces replacement.
func (r *claudeTagBundleTargetResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	resp.Diagnostics.Append(resp.State.Set(ctx, req.Plan.Raw)...)
}

func (r *claudeTagBundleTargetResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state claudeTagBundleTargetModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.client.DetachClaudeTagBundle(ctx, state.BundleID.ValueString(), state.ID.ValueString()); err != nil && !client.IsNotFound(err) {
		apiErrorDiag(&resp.Diagnostics, "Error detaching Claude Tag bundle", err)
	}
}

func (r *claudeTagBundleTargetResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	bundleID, targetID, ok := strings.Cut(req.ID, "/")
	if !ok || bundleID == "" || targetID == "" {
		resp.Diagnostics.AddError("Invalid import id", "Expected bundle_id/target_id.")
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("bundle_id"), bundleID)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), targetID)...)
}
