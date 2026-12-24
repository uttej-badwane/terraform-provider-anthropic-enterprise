package provider

import (
	"context"
	"regexp"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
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

func init() { registerResource(NewExternalStorageResource) }

var (
	_ resource.Resource                   = &externalStorageResource{}
	_ resource.ResourceWithConfigure      = &externalStorageResource{}
	_ resource.ResourceWithImportState    = &externalStorageResource{}
	_ resource.ResourceWithModifyPlan     = &externalStorageResource{}
	_ resource.ResourceWithValidateConfig = &externalStorageResource{}
)

// NewExternalStorageResource returns the anthropic_external_storage resource.
func NewExternalStorageResource() resource.Resource { return &externalStorageResource{} }

type externalStorageResource struct {
	client *client.Client
}

type externalStorageModel struct {
	ID                   types.String `tfsdk:"id"`
	Cloud                types.String `tfsdk:"cloud"`
	BucketName           types.String `tfsdk:"bucket_name"`
	Region               types.String `tfsdk:"region"`
	AccountID            types.String `tfsdk:"account_id"`
	ProjectNumber        types.String `tfsdk:"project_number"`
	DisplayName          types.String `tfsdk:"display_name"`
	UserProfileID        types.String `tfsdk:"user_profile_id"`
	Activate             types.Bool   `tfsdk:"activate"`
	Status               types.String `tfsdk:"status"`
	Healthy              types.Bool   `tfsdk:"healthy"`
	LastCheckedAt        types.String `tfsdk:"last_checked_at"`
	SetupTemplateVersion types.String `tfsdk:"setup_template_version"`
	CreatedAt            types.String `tfsdk:"created_at"`
	UpdatedAt            types.String `tfsdk:"updated_at"`
}

func replaceString() []planmodifier.String {
	return []planmodifier.String{stringplanmodifier.RequiresReplace()}
}

func (r *externalStorageResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_external_storage"
}

func (r *externalStorageResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Registers a bucket in your own AWS or Google Cloud account as external storage, so the organization's " +
			"data is kept there. Beta (`" + client.BetaExternalStorage + "`).\n\n" +
			"Requires `admin_api_key` or `oauth_token`.\n\n" +
			"Registering a bucket is the first step. You then grant Anthropic access to it in your cloud account, using " +
			"the setup template the Console gives for this registration. Until that is done the status stays " +
			"`pending_configuration`, and activating fails.\n\n" +
			"~> Destroying the registration fails while the storage is still attached to a workspace. Detach it first.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				MarkdownDescription: "External storage id.",
				Computed:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"cloud": schema.StringAttribute{
				MarkdownDescription: "`aws` or `gcp`. Changing it replaces the registration.",
				Required:            true,
				Validators:          []validator.String{stringvalidator.OneOf("aws", "gcp")},
				PlanModifiers:       replaceString(),
			},
			"bucket_name": schema.StringAttribute{
				MarkdownDescription: "Name of the bucket. Changing it replaces the registration.",
				Required:            true,
				Validators:          []validator.String{stringvalidator.LengthBetween(3, 63)},
				PlanModifiers:       replaceString(),
			},
			"region": schema.StringAttribute{
				MarkdownDescription: "Region of the bucket, such as `us-east-1` or `us-central1`. Changing it replaces the registration.",
				Required:            true,
				PlanModifiers:       replaceString(),
			},
			"account_id": schema.StringAttribute{
				MarkdownDescription: "12-digit AWS account id that owns the bucket. Required for `aws`; not allowed for `gcp`.",
				Optional:            true,
				Validators:          []validator.String{stringvalidator.RegexMatches(regexp.MustCompile(`^\d{12}$`), "must be 12 digits")},
				PlanModifiers:       replaceString(),
			},
			"project_number": schema.StringAttribute{
				MarkdownDescription: "Google Cloud project number that owns the bucket. Required for `gcp`; not allowed for `aws`.",
				Optional:            true,
				Validators:          []validator.String{stringvalidator.RegexMatches(regexp.MustCompile(`^\d+$`), "must be digits only")},
				PlanModifiers:       replaceString(),
			},
			"display_name": schema.StringAttribute{
				MarkdownDescription: "Human-readable name. Removing it clears the name.",
				Optional:            true,
				Validators:          []validator.String{stringvalidator.LengthBetween(1, 255)},
			},
			"user_profile_id": schema.StringAttribute{
				MarkdownDescription: "User profile the storage belongs to, when it is a member's own rather than the organization's. " +
					"Changing it replaces the registration.",
				Optional:      true,
				PlanModifiers: replaceString(),
			},
			"activate": schema.BoolAttribute{
				MarkdownDescription: "Whether to activate the storage once it is registered. Defaults to `true`. Activation needs the " +
					"bucket access to be set up already; if it is not, the apply fails with the API's message and the next " +
					"apply tries again. Set `false` to register now and activate in a later apply.",
				Optional: true,
				Computed: true,
				Default:  booldefault.StaticBool(true),
			},
			"status": schema.StringAttribute{
				MarkdownDescription: "`pending_configuration`, `available`, `active` or another state the API reports.",
				Computed:            true,
			},
			"healthy": schema.BoolAttribute{
				MarkdownDescription: "Result of the latest health check, once there has been one.",
				Computed:            true,
			},
			"last_checked_at": schema.StringAttribute{
				MarkdownDescription: "Time of the latest health check.",
				Computed:            true,
			},
			"setup_template_version": schema.StringAttribute{
				MarkdownDescription: "Version of the setup template the bucket was configured with.",
				Computed:            true,
			},
			"created_at": schema.StringAttribute{
				MarkdownDescription: "Creation timestamp (RFC 3339).",
				Computed:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"updated_at": schema.StringAttribute{MarkdownDescription: "Last change (RFC 3339).", Computed: true},
		},
	}
}

func (r *externalStorageResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var cfg externalStorageModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &cfg)...)
	if resp.Diagnostics.HasError() || cfg.Cloud.IsUnknown() {
		return
	}
	switch cfg.Cloud.ValueString() {
	case "aws":
		if cfg.AccountID.IsNull() {
			resp.Diagnostics.AddAttributeError(path.Root("account_id"), "account_id is required", "account_id is required when cloud is aws.")
		}
		if !cfg.ProjectNumber.IsNull() {
			resp.Diagnostics.AddAttributeError(path.Root("project_number"), "project_number not allowed", "project_number is only for gcp.")
		}
	case "gcp":
		if cfg.ProjectNumber.IsNull() {
			resp.Diagnostics.AddAttributeError(path.Root("project_number"), "project_number is required", "project_number is required when cloud is gcp.")
		}
		if !cfg.AccountID.IsNull() {
			resp.Diagnostics.AddAttributeError(path.Root("account_id"), "account_id not allowed", "account_id is only for aws.")
		}
	}
}

// ModifyPlan plans an update while the storage still waits for activation,
// so a later apply retries it once the bucket is set up.
func (r *externalStorageResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.State.Raw.IsNull() || req.Plan.Raw.IsNull() {
		return
	}
	var plan, state externalStorageModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if plan.Activate.ValueBool() && state.Status.ValueString() == "pending_configuration" {
		resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, path.Root("status"), types.StringUnknown())...)
	}
}

func (r *externalStorageResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = clientFromResource(req, client.CredAdmin, &resp.Diagnostics)
}

func (r *externalStorageResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan externalStorageModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	e, err := r.client.CreateExternalStorage(ctx, client.ExternalStorageCreate{
		ProviderConfig: client.StorageProviderConfig{
			Type:          plan.Cloud.ValueString(),
			BucketName:    plan.BucketName.ValueString(),
			Region:        plan.Region.ValueString(),
			AccountID:     stringPtr(plan.AccountID),
			ProjectNumber: stringPtr(plan.ProjectNumber),
		},
		DisplayName:   stringPtr(plan.DisplayName),
		UserProfileID: stringPtr(plan.UserProfileID),
	})
	if err != nil {
		apiErrorDiag(&resp.Diagnostics, "Error registering external storage", err)
		return
	}
	state := plan
	flattenExternalStorage(e, &state)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	// A failed activation only warns here: an error would taint the new
	// registration and the next apply would replace it.
	r.activateIfPending(ctx, &state, &resp.Diagnostics, false)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

// activateIfPending activates the storage when asked to and it still waits.
// On failure the state keeps the registration, and the error explains why.
func (r *externalStorageResource) activateIfPending(ctx context.Context, m *externalStorageModel, diags *diag.Diagnostics, fail bool) {
	if !m.Activate.ValueBool() || m.Status.ValueString() != "pending_configuration" {
		return
	}
	e, err := r.client.ActivateExternalStorage(ctx, m.ID.ValueString())
	if err != nil {
		if fail {
			apiErrorDiag(diags, "Error activating external storage", err)
			return
		}
		diags.AddWarning("External storage is registered but not active",
			"The registration was saved, but activating it failed: "+err.Error()+
				" Finish the bucket setup in your cloud account, then apply again to activate it.")
		return
	}
	flattenExternalStorage(e, m)
}

func (r *externalStorageResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state externalStorageModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	e, err := r.client.GetExternalStorage(ctx, state.ID.ValueString())
	if err != nil {
		if client.IsNotFound(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		apiErrorDiag(&resp.Diagnostics, "Error reading external storage", err)
		return
	}
	flattenExternalStorage(e, &state)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *externalStorageResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state externalStorageModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	newState := plan
	newState.Status = state.Status
	if !plan.DisplayName.Equal(state.DisplayName) {
		e, err := r.client.UpdateExternalStorage(ctx, state.ID.ValueString(), client.ExternalStorageUpdate{DisplayName: stringPtr(plan.DisplayName)})
		if err != nil {
			apiErrorDiag(&resp.Diagnostics, "Error updating external storage", err)
			return
		}
		flattenExternalStorage(e, &newState)
	} else {
		newState.Healthy, newState.LastCheckedAt = state.Healthy, state.LastCheckedAt
		newState.SetupTemplateVersion, newState.UpdatedAt = state.SetupTemplateVersion, state.UpdatedAt
	}
	r.activateIfPending(ctx, &newState, &resp.Diagnostics, true)
	resp.Diagnostics.Append(resp.State.Set(ctx, &newState)...)
}

func (r *externalStorageResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state externalStorageModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.client.DeleteExternalStorage(ctx, state.ID.ValueString()); err != nil && !client.IsNotFound(err) {
		apiErrorDiag(&resp.Diagnostics, "Error deleting external storage", err)
	}
}

func (r *externalStorageResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("activate"), types.BoolValue(true))...)
}

func flattenExternalStorage(e *client.ExternalStorage, m *externalStorageModel) {
	m.ID = types.StringValue(e.ID)
	m.Cloud = types.StringValue(e.ProviderConfig.Type)
	m.BucketName = types.StringValue(e.ProviderConfig.BucketName)
	m.Region = types.StringValue(e.ProviderConfig.Region)
	m.AccountID = stringFromPtr(e.ProviderConfig.AccountID)
	m.ProjectNumber = stringFromPtr(e.ProviderConfig.ProjectNumber)
	m.DisplayName = stringFromPtr(e.DisplayName)
	m.UserProfileID = stringFromPtr(e.UserProfileID)
	m.Status = types.StringValue(e.Status.Type)
	m.Healthy = boolFromPtrOrNull(e.Status.Healthy)
	m.LastCheckedAt = stringFromPtr(e.Status.LastCheckedAt)
	m.SetupTemplateVersion = stringFromPtr(e.SetupTemplateVersion)
	m.CreatedAt = types.StringValue(e.CreatedAt)
	m.UpdatedAt = types.StringValue(e.UpdatedAt)
}
