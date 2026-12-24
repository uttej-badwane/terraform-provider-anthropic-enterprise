package provider

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"regexp"
	"sort"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/uttej-badwane/terraform-provider-anthropic-enterprise/internal/client"
)

func init() {
	registerResource(NewPluginResource)
	registerResource(NewPluginInstallationSettingResource)
	registerResource(NewPluginMarketplaceSettingsResource)
}

const pluginAuthNote = "Requires `enterprise_api_key` holding a Claude Enterprise key with the `read:plugins` and " +
	"`write:plugins` scopes."

var installPreferenceValidator = stringvalidator.OneOf("required", "auto_install", "available", "not_available")

const installPreferenceDoc = "`required` (installed for every member, who cannot remove it), `auto_install` " +
	"(installed, and members can remove it), `available` (members can install it) or `not_available` (hidden)."

// readPluginDir reads a plugin directory. Unlike a skill, a plugin keeps its
// manifest in .claude-plugin/, so that one dot-directory is kept; other
// dotfiles and dot-directories are skipped. Paths are relative to the root.
func readPluginDir(dir string) ([]client.SkillFile, string, error) {
	info, err := os.Stat(dir)
	if err != nil {
		return nil, "", err
	}
	if !info.IsDir() {
		return nil, "", fmt.Errorf("%s is not a directory", dir)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, "", err
	}
	defer root.Close()
	rootFS := root.FS()
	var files []client.SkillFile
	hasManifest := false
	err = fs.WalkDir(rootFS, ".", func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			if p != "." && p != ".claude-plugin" && strings.HasPrefix(d.Name(), ".") {
				return fs.SkipDir
			}
			return nil
		}
		if strings.HasPrefix(d.Name(), ".") || !d.Type().IsRegular() {
			return nil
		}
		data, err := fs.ReadFile(rootFS, p)
		if err != nil {
			return err
		}
		if p == ".claude-plugin/plugin.json" {
			hasManifest = true
		}
		files = append(files, client.SkillFile{Path: p, Data: data})
		return nil
	})
	if err != nil {
		return nil, "", err
	}
	if !hasManifest {
		return nil, "", errors.New(dir + " must contain .claude-plugin/plugin.json")
	}
	sort.Slice(files, func(i, j int) bool { return files[i].Path < files[j].Path })
	h := sha256.New()
	for _, f := range files {
		fmt.Fprintf(h, "%s\x00%d\x00", f.Path, len(f.Data))
		h.Write(f.Data)
	}
	return files, hex.EncodeToString(h.Sum(nil)), nil
}

// --- anthropic_plugin -----------------------------------------------------------

var (
	_ resource.Resource                = &pluginResource{}
	_ resource.ResourceWithConfigure   = &pluginResource{}
	_ resource.ResourceWithImportState = &pluginResource{}
	_ resource.ResourceWithModifyPlan  = &pluginResource{}
)

// NewPluginResource returns the anthropic_plugin resource.
func NewPluginResource() resource.Resource { return &pluginResource{} }

type pluginResource struct{ client *client.Client }

type pluginModel struct {
	ID              types.String `tfsdk:"id"`
	SourceDir       types.String `tfsdk:"source_dir"`
	MarketplaceID   types.String `tfsdk:"marketplace_id"`
	ReleaseNotes    types.String `tfsdk:"release_notes"`
	ContentHash     types.String `tfsdk:"content_hash"`
	Name            types.String `tfsdk:"name"`
	DisplayName     types.String `tfsdk:"display_name"`
	Description     types.String `tfsdk:"description"`
	ManifestVersion types.String `tfsdk:"manifest_version"`
	LatestVersionID types.String `tfsdk:"latest_version_id"`
	ServedVersionID types.String `tfsdk:"served_version_id"`
	CreatedAt       types.String `tfsdk:"created_at"`
	UpdatedAt       types.String `tfsdk:"updated_at"`
}

func (r *pluginResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_plugin"
}

func (r *pluginResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	computed := func(desc string) schema.StringAttribute {
		return schema.StringAttribute{MarkdownDescription: desc, Computed: true}
	}
	resp.Schema = schema.Schema{
		MarkdownDescription: "A Claude Enterprise plugin uploaded from a local directory. A change to the files uploads a " +
			"new version, which members are served unless the served version is pinned in claude.ai.\n\n" +
			pluginAuthNote + "\n\n" +
			"The directory must hold `.claude-plugin/plugin.json`. Its `name` becomes the plugin's name and cannot change " +
			"later. Who gets the plugin is set with `anthropic_plugin_installation_setting`.\n\n" +
			"~> Destroy deletes the plugin and every version, and removes it from members who installed it.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{MarkdownDescription: "Plugin id.", Computed: true, PlanModifiers: useState()},
			"source_dir": schema.StringAttribute{
				MarkdownDescription: "Local directory holding the plugin. Dotfiles and dot-directories are skipped, except " +
					"`.claude-plugin/`.",
				Required: true,
			},
			"marketplace_id": schema.StringAttribute{
				MarkdownDescription: "Manual plugin marketplace to upload to. Defaults to the organization's library, which " +
					"the API creates on first use. A GitHub-synced marketplace takes no uploads. Changing it replaces the plugin.",
				Optional:      true,
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown(), stringplanmodifier.RequiresReplace()},
			},
			"release_notes": schema.StringAttribute{
				MarkdownDescription: "Release notes sent with each new version. Changing only this does not upload a version.",
				Optional:            true,
			},
			"content_hash": schema.StringAttribute{
				MarkdownDescription: "SHA-256 of the directory's files, worked out at plan time. A change uploads a new version.",
				Computed:            true,
			},
			"name":              schema.StringAttribute{MarkdownDescription: "Name from the manifest.", Computed: true, PlanModifiers: useState()},
			"display_name":      computed("Display name from the manifest."),
			"description":       computed("Description from the manifest."),
			"manifest_version":  computed("`version` from the manifest."),
			"latest_version_id": computed("Newest stored version."),
			"served_version_id": computed("Version members are served."),
			"created_at":        schema.StringAttribute{MarkdownDescription: "Creation timestamp (RFC 3339).", Computed: true, PlanModifiers: useState()},
			"updated_at":        computed("Last change (RFC 3339)."),
		},
	}
}

func (r *pluginResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = clientFromResource(req, client.CredEnterprise, &resp.Diagnostics)
}

// ModifyPlan works out content_hash from the files, so a change to them shows
// as an update. Version-related values are then unknown.
func (r *pluginResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.Plan.Raw.IsNull() {
		return
	}
	var dir types.String
	resp.Diagnostics.Append(req.Plan.GetAttribute(ctx, path.Root("source_dir"), &dir)...)
	if resp.Diagnostics.HasError() || dir.IsUnknown() || dir.IsNull() {
		return
	}
	_, hash, err := readPluginDir(dir.ValueString())
	if err != nil {
		resp.Diagnostics.AddAttributeError(path.Root("source_dir"), "Invalid plugin directory", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, path.Root("content_hash"), hash)...)
	if req.State.Raw.IsNull() {
		return
	}
	var prior types.String
	resp.Diagnostics.Append(req.State.GetAttribute(ctx, path.Root("content_hash"), &prior)...)
	if prior.ValueString() == hash {
		for _, a := range []string{"display_name", "description", "manifest_version", "latest_version_id", "served_version_id", "updated_at"} {
			var v types.String
			resp.Diagnostics.Append(req.State.GetAttribute(ctx, path.Root(a), &v)...)
			resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, path.Root(a), v)...)
		}
	}
}

func flattenPlugin(p *client.Plugin, m *pluginModel) {
	m.ID = types.StringValue(p.ID)
	m.MarketplaceID = types.StringValue(p.MarketplaceID)
	m.Name = types.StringValue(p.Name)
	m.DisplayName = stringFromPtr(p.DisplayName)
	m.Description = stringFromPtr(p.Description)
	m.ManifestVersion = stringFromPtr(p.ManifestVersion)
	m.LatestVersionID = types.StringValue(p.LatestVersionID)
	m.ServedVersionID = types.StringValue(p.ServedVersionID)
	m.CreatedAt = types.StringValue(p.CreatedAt)
	m.UpdatedAt = types.StringValue(p.UpdatedAt)
}

func (r *pluginResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan pluginModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	files, hash, err := readPluginDir(plan.SourceDir.ValueString())
	if err != nil {
		resp.Diagnostics.AddAttributeError(path.Root("source_dir"), "Invalid plugin directory", err.Error())
		return
	}
	marketplace := ""
	if !plan.MarketplaceID.IsUnknown() {
		marketplace = plan.MarketplaceID.ValueString()
	}
	p, err := r.client.CreatePlugin(ctx, marketplace, plan.ReleaseNotes.ValueString(), files)
	if err != nil {
		apiErrorDiag(&resp.Diagnostics, "Error creating plugin", err)
		return
	}
	flattenPlugin(p, &plan)
	plan.ContentHash = types.StringValue(hash)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *pluginResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state pluginModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	p, err := r.client.GetPlugin(ctx, state.ID.ValueString())
	if err != nil {
		if client.IsNotFound(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		apiErrorDiag(&resp.Diagnostics, "Error reading plugin", err)
		return
	}
	flattenPlugin(p, &state)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *pluginResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state pluginModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if plan.ContentHash.Equal(state.ContentHash) {
		resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
		return
	}
	files, hash, err := readPluginDir(plan.SourceDir.ValueString())
	if err != nil {
		resp.Diagnostics.AddAttributeError(path.Root("source_dir"), "Invalid plugin directory", err.Error())
		return
	}
	if _, err := r.client.CreatePluginVersion(ctx, state.ID.ValueString(), plan.ReleaseNotes.ValueString(), files); err != nil {
		apiErrorDiag(&resp.Diagnostics, "Error uploading plugin version", err)
		return
	}
	p, err := r.client.GetPlugin(ctx, state.ID.ValueString())
	if err != nil {
		apiErrorDiag(&resp.Diagnostics, "Error reading plugin", err)
		return
	}
	flattenPlugin(p, &plan)
	plan.ContentHash = types.StringValue(hash)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *pluginResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state pluginModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.client.DeletePlugin(ctx, state.ID.ValueString()); err != nil && !client.IsNotFound(err) {
		apiErrorDiag(&resp.Diagnostics, "Error deleting plugin", err)
	}
}

// ImportState takes the plugin id. The next apply uploads the configured
// directory as a new version, since its hash cannot be compared.
func (r *pluginResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

// --- anthropic_plugin_installation_setting ---------------------------------------

var (
	_ resource.Resource                = &pluginInstallSettingResource{}
	_ resource.ResourceWithConfigure   = &pluginInstallSettingResource{}
	_ resource.ResourceWithImportState = &pluginInstallSettingResource{}
)

// NewPluginInstallationSettingResource returns the anthropic_plugin_installation_setting resource.
func NewPluginInstallationSettingResource() resource.Resource { return &pluginInstallSettingResource{} }

type pluginInstallSettingResource struct{ client *client.Client }

type pluginInstallSettingModel struct {
	ID                     types.String `tfsdk:"id"`
	PluginID               types.String `tfsdk:"plugin_id"`
	Target                 types.String `tfsdk:"target"`
	InstallationPreference types.String `tfsdk:"installation_preference"`
}

func (r *pluginInstallSettingResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_plugin_installation_setting"
}

func (r *pluginInstallSettingResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "How an organization-owned plugin is installed for the whole organization or for one RBAC group. " +
			"A group's setting overrides the organization's for its members. Without an organization setting, the " +
			"plugin follows its marketplace's default.\n\n" + pluginAuthNote + "\n\nDestroy removes the setting.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{MarkdownDescription: "`plugin_id/target`.", Computed: true, PlanModifiers: useState()},
			"plugin_id": schema.StringAttribute{
				MarkdownDescription: "Plugin id.", Required: true, PlanModifiers: replaceString(),
			},
			"target": schema.StringAttribute{
				MarkdownDescription: "`organization`, or an RBAC group id (`rbac_group_...`).",
				Required:            true,
				Validators: []validator.String{stringvalidator.Any(
					stringvalidator.OneOf("organization"),
					stringvalidator.RegexMatches(regexp.MustCompile(`^rbac_group_\w+$`), "must be organization or an rbac_group_ id"),
				)},
				PlanModifiers: replaceString(),
			},
			"installation_preference": schema.StringAttribute{
				MarkdownDescription: installPreferenceDoc,
				Required:            true,
				Validators:          []validator.String{installPreferenceValidator},
			},
		},
	}
}

func (r *pluginInstallSettingResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = clientFromResource(req, client.CredEnterprise, &resp.Diagnostics)
}

func (r *pluginInstallSettingResource) set(ctx context.Context, m *pluginInstallSettingModel) error {
	st, err := r.client.SetPluginInstallationSetting(ctx, m.PluginID.ValueString(), m.Target.ValueString(), m.InstallationPreference.ValueString())
	if err != nil {
		return err
	}
	m.InstallationPreference = types.StringValue(st.InstallationPreference)
	m.ID = types.StringValue(m.PluginID.ValueString() + "/" + m.Target.ValueString())
	return nil
}

func (r *pluginInstallSettingResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan pluginInstallSettingModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.set(ctx, &plan); err != nil {
		apiErrorDiag(&resp.Diagnostics, "Error setting plugin installation", err)
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *pluginInstallSettingResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state pluginInstallSettingModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	list, err := r.client.ListPluginInstallationSettings(ctx, state.PluginID.ValueString())
	if err != nil {
		if client.IsNotFound(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		apiErrorDiag(&resp.Diagnostics, "Error reading plugin installation settings", err)
		return
	}
	for _, st := range list {
		if installTargetString(st.Target) == state.Target.ValueString() {
			state.InstallationPreference = types.StringValue(st.InstallationPreference)
			state.ID = types.StringValue(state.PluginID.ValueString() + "/" + state.Target.ValueString())
			resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
			return
		}
	}
	resp.State.RemoveResource(ctx)
}

func installTargetString(t client.PluginInstallationTarget) string {
	if t.RBACGroupID != nil {
		return *t.RBACGroupID
	}
	return t.Type
}

func (r *pluginInstallSettingResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan pluginInstallSettingModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.set(ctx, &plan); err != nil {
		apiErrorDiag(&resp.Diagnostics, "Error setting plugin installation", err)
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *pluginInstallSettingResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state pluginInstallSettingModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.client.RemovePluginInstallationSetting(ctx, state.PluginID.ValueString(), state.Target.ValueString()); err != nil && !client.IsNotFound(err) {
		apiErrorDiag(&resp.Diagnostics, "Error removing plugin installation setting", err)
	}
}

func (r *pluginInstallSettingResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	pluginID, target, ok := strings.Cut(req.ID, "/")
	if !ok || pluginID == "" || target == "" {
		resp.Diagnostics.AddError("Invalid import id", "Expected plugin_id/target, where target is organization or an rbac_group_ id.")
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("plugin_id"), pluginID)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("target"), target)...)
}

// --- anthropic_plugin_marketplace_settings ---------------------------------------

var (
	_ resource.Resource                = &pluginMarketplaceSettingsResource{}
	_ resource.ResourceWithConfigure   = &pluginMarketplaceSettingsResource{}
	_ resource.ResourceWithImportState = &pluginMarketplaceSettingsResource{}
)

// NewPluginMarketplaceSettingsResource returns the anthropic_plugin_marketplace_settings resource.
func NewPluginMarketplaceSettingsResource() resource.Resource {
	return &pluginMarketplaceSettingsResource{}
}

type pluginMarketplaceSettingsResource struct{ client *client.Client }

type pluginMarketplaceSettingsModel struct {
	MarketplaceID                 types.String `tfsdk:"marketplace_id"`
	DefaultInstallationPreference types.String `tfsdk:"default_installation_preference"`
}

func (r *pluginMarketplaceSettingsResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_plugin_marketplace_settings"
}

func (r *pluginMarketplaceSettingsResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "The default installation setting of an organization plugin marketplace, which its plugins " +
			"follow when they have no organization-wide setting of their own.\n\n" + pluginAuthNote + "\n\n" +
			"~> The API can change the default but not remove it, so destroy only removes this from state.",
		Attributes: map[string]schema.Attribute{
			"marketplace_id": schema.StringAttribute{
				MarkdownDescription: "Plugin marketplace id. Changing it moves management to another marketplace.",
				Required:            true,
				PlanModifiers:       replaceString(),
			},
			"default_installation_preference": schema.StringAttribute{
				MarkdownDescription: installPreferenceDoc,
				Required:            true,
				Validators:          []validator.String{installPreferenceValidator},
			},
		},
	}
}

func (r *pluginMarketplaceSettingsResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = clientFromResource(req, client.CredEnterprise, &resp.Diagnostics)
}

func (r *pluginMarketplaceSettingsResource) apply(ctx context.Context, plan *pluginMarketplaceSettingsModel) error {
	m, err := r.client.SetPluginMarketplaceDefault(ctx, plan.MarketplaceID.ValueString(), plan.DefaultInstallationPreference.ValueString())
	if err != nil {
		return err
	}
	plan.DefaultInstallationPreference = stringFromPtr(m.DefaultInstallationPreference)
	return nil
}

func (r *pluginMarketplaceSettingsResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan pluginMarketplaceSettingsModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.apply(ctx, &plan); err != nil {
		apiErrorDiag(&resp.Diagnostics, "Error setting plugin marketplace default", err)
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *pluginMarketplaceSettingsResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan pluginMarketplaceSettingsModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.apply(ctx, &plan); err != nil {
		apiErrorDiag(&resp.Diagnostics, "Error setting plugin marketplace default", err)
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *pluginMarketplaceSettingsResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state pluginMarketplaceSettingsModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	m, err := r.client.GetPluginMarketplace(ctx, state.MarketplaceID.ValueString())
	if err != nil {
		if client.IsNotFound(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		apiErrorDiag(&resp.Diagnostics, "Error reading plugin marketplace", err)
		return
	}
	state.DefaultInstallationPreference = stringFromPtr(m.DefaultInstallationPreference)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *pluginMarketplaceSettingsResource) Delete(context.Context, resource.DeleteRequest, *resource.DeleteResponse) {
}

func (r *pluginMarketplaceSettingsResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("marketplace_id"), req, resp)
}
