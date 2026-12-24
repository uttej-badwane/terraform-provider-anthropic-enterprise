package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework-validators/setvalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"

	"github.com/uttej-badwane/terraform-provider-anthropic-enterprise/internal/client"
)

func init() { registerResource(NewOrganizationWebhookResource) }

var (
	_ resource.Resource                = &organizationWebhookResource{}
	_ resource.ResourceWithConfigure   = &organizationWebhookResource{}
	_ resource.ResourceWithImportState = &organizationWebhookResource{}
)

// NewOrganizationWebhookResource returns the anthropic_organization_webhook resource.
func NewOrganizationWebhookResource() resource.Resource { return &organizationWebhookResource{} }

type organizationWebhookResource struct {
	client *client.Client
}

type organizationWebhookModel struct {
	ID             types.String `tfsdk:"id"`
	URL            types.String `tfsdk:"url"`
	EnabledEvents  types.Set    `tfsdk:"enabled_events"`
	Name           types.String `tfsdk:"name"`
	Description    types.String `tfsdk:"description"`
	Enabled        types.Bool   `tfsdk:"enabled"`
	DisabledReason types.String `tfsdk:"disabled_reason"`
	CreatedAt      types.String `tfsdk:"created_at"`
	UpdatedAt      types.String `tfsdk:"updated_at"`
}

func (r *organizationWebhookResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_organization_webhook"
}

func (r *organizationWebhookResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "A webhook endpoint that belongs to the organization rather than to one of its workspaces. " +
			"Anthropic sends a signed request to `url` for each event in `enabled_events`.\n\n" +
			"Requires `admin_api_key` or `oauth_token`. The API is in beta and Anthropic turns it on per organization; " +
			"until it is on, every request returns 404. It is not available to organizations with HIPAA readiness enabled. " +
			"An organization can have at most 32 endpoints.\n\n" +
			"~> The signing secret is not an attribute, so it never reaches Terraform state. The API returns it only on " +
			"create, and the provider drops it. Once the endpoint exists, call " +
			"`POST /v1/organizations/webhooks/{id}/regenerate_signing_secret` with this resource's `id` and store the value " +
			"in your secrets manager. Deliveries can start before that, and the receiver cannot verify them until then. " +
			"A replacement creates a new endpoint, so regenerate the secret again after one.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				MarkdownDescription: "Webhook endpoint id.",
				Computed:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"url": schema.StringAttribute{
				MarkdownDescription: "The HTTPS URL deliveries are sent to. Sensitive, because receivers often put a token in it.",
				Required:            true,
				Sensitive:           true,
				Validators:          []validator.String{httpsURL()},
			},
			"enabled_events": schema.SetAttribute{
				MarkdownDescription: "Event types to deliver. At least one. Values today: `external_key.failed`, " +
					"`external_key.recovered`, `external_storage.failed`, `external_storage.recovered`, " +
					"`user_profile.enforcement_action_opened`, `user_profile.enforcement_action_resolved` and " +
					"`user_profile.program_status_updated`. New types are passed through without a provider update.",
				Required:    true,
				ElementType: types.StringType,
				Validators:  []validator.Set{setvalidator.SizeAtLeast(1)},
			},
			"name": schema.StringAttribute{
				MarkdownDescription: "A short label. Defaults to an empty string.",
				Optional:            true,
				Computed:            true,
				Default:             stringdefault.StaticString(""),
			},
			"description": schema.StringAttribute{
				MarkdownDescription: "Notes about the endpoint. Defaults to an empty string.",
				Optional:            true,
				Computed:            true,
				Default:             stringdefault.StaticString(""),
			},
			"enabled": schema.BoolAttribute{
				MarkdownDescription: "Whether deliveries are sent. Leave it unset to let the API decide: new endpoints start " +
					"enabled, and Anthropic disables an endpoint whose deliveries keep failing (`disabled_reason` says why). " +
					"Set it to `true` to have every apply turn the endpoint back on, or `false` to stop deliveries. Events " +
					"that happen while an endpoint is disabled are never delivered.",
				Optional:      true,
				Computed:      true,
				PlanModifiers: []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()},
			},
			"disabled_reason": schema.StringAttribute{
				MarkdownDescription: "Why Anthropic disabled the endpoint. Empty when it is enabled or you disabled it.",
				Computed:            true,
			},
			"created_at": schema.StringAttribute{
				MarkdownDescription: "Creation timestamp (RFC 3339).",
				Computed:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"updated_at": schema.StringAttribute{
				MarkdownDescription: "Last update timestamp (RFC 3339).",
				Computed:            true,
			},
		},
	}
}

func (r *organizationWebhookResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = clientFromResource(req, client.CredAdmin, &resp.Diagnostics)
}

func webhookState(enabled bool) *string {
	if enabled {
		return new("enabled")
	}
	return new("disabled")
}

func (r *organizationWebhookResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan organizationWebhookModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	var events []string
	resp.Diagnostics.Append(plan.EnabledEvents.ElementsAs(ctx, &events, false)...)
	if resp.Diagnostics.HasError() {
		return
	}
	created, err := r.client.CreateOrganizationWebhook(ctx, client.OrganizationWebhookEndpointCreate{
		URL:           plan.URL.ValueString(),
		EnabledEvents: events,
		Name:          new(plan.Name.ValueString()),
		Description:   new(plan.Description.ValueString()),
	})
	if err != nil {
		apiErrorDiag(&resp.Diagnostics, "Error creating organization webhook", err)
		return
	}
	tflog.Trace(ctx, "created organization webhook", map[string]any{"id": created.ID})

	state := plan
	ep := &created.OrganizationWebhookEndpoint
	// Save what exists before the follow-up call, so a failure there does not
	// leave an endpoint Terraform has lost track of.
	resp.Diagnostics.Append(flattenOrganizationWebhook(ctx, ep, &state)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if !plan.Enabled.IsNull() && !plan.Enabled.IsUnknown() && plan.Enabled.ValueBool() != (ep.State == "enabled") {
		ep, err = r.client.UpdateOrganizationWebhook(ctx, created.ID, client.OrganizationWebhookEndpointUpdate{
			State: webhookState(plan.Enabled.ValueBool()),
		})
		if err != nil {
			apiErrorDiag(&resp.Diagnostics, "Error setting organization webhook state", err)
			return
		}
		resp.Diagnostics.Append(flattenOrganizationWebhook(ctx, ep, &state)...)
		resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
	}
}

func (r *organizationWebhookResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state organizationWebhookModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	ep, err := r.client.GetOrganizationWebhook(ctx, state.ID.ValueString())
	if err != nil {
		if client.IsNotFound(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		apiErrorDiag(&resp.Diagnostics, "Error reading organization webhook", err)
		return
	}
	resp.Diagnostics.Append(flattenOrganizationWebhook(ctx, ep, &state)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *organizationWebhookResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state organizationWebhookModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	id := state.ID.ValueString()
	in := client.OrganizationWebhookEndpointUpdate{}
	changed := false
	if !plan.URL.Equal(state.URL) {
		in.URL, changed = new(plan.URL.ValueString()), true
	}
	if !plan.EnabledEvents.Equal(state.EnabledEvents) {
		resp.Diagnostics.Append(plan.EnabledEvents.ElementsAs(ctx, &in.EnabledEvents, false)...)
		changed = true
	}
	if !plan.Name.Equal(state.Name) {
		in.Name, changed = new(plan.Name.ValueString()), true
	}
	if !plan.Description.Equal(state.Description) {
		in.Description, changed = new(plan.Description.ValueString()), true
	}
	if !plan.Enabled.IsNull() && !plan.Enabled.IsUnknown() && !plan.Enabled.Equal(state.Enabled) {
		in.State, changed = webhookState(plan.Enabled.ValueBool()), true
	}
	if resp.Diagnostics.HasError() {
		return
	}

	newState := plan
	var ep *client.OrganizationWebhookEndpoint
	var err error
	if changed {
		ep, err = r.client.UpdateOrganizationWebhook(ctx, id, in)
	} else {
		ep, err = r.client.GetOrganizationWebhook(ctx, id)
	}
	if err != nil {
		apiErrorDiag(&resp.Diagnostics, "Error updating organization webhook", err)
		return
	}
	resp.Diagnostics.Append(flattenOrganizationWebhook(ctx, ep, &newState)...)

	resp.Diagnostics.Append(resp.State.Set(ctx, &newState)...)
}

func (r *organizationWebhookResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state organizationWebhookModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.client.DeleteOrganizationWebhook(ctx, state.ID.ValueString()); err != nil && !client.IsNotFound(err) {
		apiErrorDiag(&resp.Diagnostics, "Error deleting organization webhook", err)
	}
}

func (r *organizationWebhookResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

func flattenOrganizationWebhook(ctx context.Context, ep *client.OrganizationWebhookEndpoint, m *organizationWebhookModel) diag.Diagnostics {
	m.ID = types.StringValue(ep.ID)
	m.URL = types.StringValue(ep.URL)
	m.Name = types.StringValue(ep.Name)
	m.Description = types.StringValue(ep.Description)
	m.Enabled = types.BoolValue(ep.State == "enabled")
	m.DisabledReason = types.StringValue(ep.DisabledReason)
	m.CreatedAt = types.StringValue(ep.CreatedAt)
	m.UpdatedAt = types.StringValue(ep.UpdatedAt)
	events, diags := types.SetValueFrom(ctx, types.StringType, ep.EnabledEvents)
	m.EnabledEvents = events
	return diags
}
