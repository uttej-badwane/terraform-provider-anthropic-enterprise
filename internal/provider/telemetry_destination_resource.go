package provider

import (
	"context"
	"net/url"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/mapvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"

	"github.com/uttej-badwane/terraform-provider-anthropic-enterprise/internal/client"
)

func init() { registerResource(NewTelemetryDestinationResource) }

var (
	_ resource.Resource                   = &telemetryDestinationResource{}
	_ resource.ResourceWithConfigure      = &telemetryDestinationResource{}
	_ resource.ResourceWithImportState    = &telemetryDestinationResource{}
	_ resource.ResourceWithValidateConfig = &telemetryDestinationResource{}
)

// NewTelemetryDestinationResource returns the anthropic_telemetry_destination resource.
func NewTelemetryDestinationResource() resource.Resource { return &telemetryDestinationResource{} }

type telemetryDestinationResource struct {
	client *client.Client
}

type telemetryDestinationModel struct {
	ID                types.String `tfsdk:"id"`
	EndpointURL       types.String `tfsdk:"endpoint_url"`
	DisplayName       types.String `tfsdk:"display_name"`
	Headers           types.Map    `tfsdk:"headers"`
	HeadersVersion    types.String `tfsdk:"headers_version"`
	HeaderNames       types.Set    `tfsdk:"header_names"`
	WorkspacesType    types.String `tfsdk:"workspaces_type"`
	WorkspaceIDs      types.Set    `tfsdk:"workspace_ids"`
	ContentMode       types.String `tfsdk:"content_mode"`
	TracesEnabled     types.Bool   `tfsdk:"traces_enabled"`
	TracesEndpointURL types.String `tfsdk:"traces_endpoint_url"`
	MaxContentBytes   types.Int64  `tfsdk:"max_content_bytes"`
	Enabled           types.Bool   `tfsdk:"enabled"`
	DisabledReason    types.String `tfsdk:"disabled_reason"`
	LastError         types.String `tfsdk:"last_error"`
	LastErrorAt       types.String `tfsdk:"last_error_at"`
	LastSuccessAt     types.String `tfsdk:"last_success_at"`
	CreatedAt         types.String `tfsdk:"created_at"`
	UpdatedAt         types.String `tfsdk:"updated_at"`
}

func (r *telemetryDestinationResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_telemetry_destination"
}

func (r *telemetryDestinationResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "An OpenTelemetry destination: an OTLP/HTTP endpoint that receives the spans of the workspaces it covers. " +
			"An organization can have at most 10.\n\n" +
			"Requires `admin_api_key` or `oauth_token`.\n\n" +
			"~> `headers` is write-only, because it usually holds the collector's credential. The API never returns the " +
			"values, so Terraform cannot see them change outside Terraform. Change `headers_version` to send them again. " +
			"A change of the endpoint's host or port makes the API drop every stored header, so the provider sends " +
			"`headers` again with such a change.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				MarkdownDescription: "Destination id.",
				Computed:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"endpoint_url": schema.StringAttribute{
				MarkdownDescription: "Base URL of the collector's OTLP/HTTP endpoint, such as `https://otel.example.com`. A hostname, " +
					"not an IP address; port 443 only; no query string. The API appends `/v1/traces` unless `traces_endpoint_url` is set.",
				Required:   true,
				Validators: []validator.String{httpsURL(), stringvalidator.LengthAtMost(2048)},
			},
			"display_name": schema.StringAttribute{
				MarkdownDescription: "Human-readable name, 1 to 255 characters. Removing it clears the name.",
				Optional:            true,
				Validators:          []validator.String{stringvalidator.LengthBetween(1, 255)},
			},
			"headers": schema.MapAttribute{
				MarkdownDescription: "Request headers sent with every delivery, typically the collector's `authorization` header. " +
					"At most 20. Write-only: sent to the API, never stored in state. Requires Terraform 1.11 or newer.",
				Optional:    true,
				Sensitive:   true,
				WriteOnly:   true,
				ElementType: types.StringType,
				Validators:  []validator.Map{mapvalidator.SizeAtMost(20)},
			},
			"headers_version": schema.StringAttribute{
				MarkdownDescription: "Any value. Change it to send `headers` again, for example after rotating the collector's token. " +
					"Headers left out of `headers` are then removed.",
				Optional: true,
			},
			"header_names": schema.SetAttribute{
				MarkdownDescription: "Names of the headers the API holds. The values are never returned.",
				Computed:            true,
				ElementType:         types.StringType,
			},
			"workspaces_type": schema.StringAttribute{
				MarkdownDescription: "`all` (default) covers every workspace, including ones created later. `include` covers only " +
					"`workspace_ids`. `exclude` covers every workspace except `workspace_ids`.",
				Optional:   true,
				Computed:   true,
				Default:    stringdefault.StaticString("all"),
				Validators: []validator.String{stringvalidator.OneOf("all", "include", "exclude")},
			},
			"workspace_ids": schema.SetAttribute{
				MarkdownDescription: "Workspaces on the include or exclude list (`wrkspc_...`). Not allowed with `all`.",
				Optional:            true,
				ElementType:         types.StringType,
			},
			"content_mode": schema.StringAttribute{
				MarkdownDescription: "`metadata_only` (default) exports identifiers, timing and token counts. `content` adds prompts, " +
					"completions and tool inputs and outputs. An organization with a data-handling restriction, such as HIPAA, " +
					"always gets metadata only.",
				Optional:   true,
				Computed:   true,
				Default:    stringdefault.StaticString("metadata_only"),
				Validators: []validator.String{stringvalidator.OneOf("metadata_only", "content")},
			},
			"traces_enabled": schema.BoolAttribute{
				MarkdownDescription: "Whether the destination receives traces. Defaults to `true`.",
				Optional:            true,
				Computed:            true,
				Default:             booldefault.StaticBool(true),
			},
			"traces_endpoint_url": schema.StringAttribute{
				MarkdownDescription: "Full traces URL, for a collector that takes traces on a path other than `/v1/traces`. Same " +
					"scheme, host and port as `endpoint_url`.",
				Optional:   true,
				Validators: []validator.String{httpsURL(), stringvalidator.LengthAtMost(2048)},
			},
			"max_content_bytes": schema.Int64Attribute{
				MarkdownDescription: "Most bytes of content one span can carry. Unset means only the API's maximum applies. Applies " +
					"once `content_mode` is `content`.",
				Optional:   true,
				Validators: []validator.Int64{int64validator.AtLeast(1)},
			},
			"enabled": schema.BoolAttribute{
				MarkdownDescription: "Whether the destination receives deliveries. Leave it unset to let the API decide: it starts " +
					"enabled, and the API disables it after sustained delivery failures or a redirect (`disabled_reason` says why). " +
					"Set `true` to have every apply turn it back on, or `false` to stop deliveries.",
				Optional:      true,
				Computed:      true,
				PlanModifiers: []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()},
			},
			"disabled_reason": schema.StringAttribute{
				MarkdownDescription: "`caller`, `sustained_failure`, `invalid_address` or `redirect` when disabled; empty when enabled.",
				Computed:            true,
			},
			"last_error":      schema.StringAttribute{MarkdownDescription: "Most recent failed delivery, such as `timeout`. A later success does not clear it.", Computed: true},
			"last_error_at":   schema.StringAttribute{MarkdownDescription: "Time of `last_error`.", Computed: true},
			"last_success_at": schema.StringAttribute{MarkdownDescription: "Time of the most recent successful delivery.", Computed: true},
			"created_at": schema.StringAttribute{
				MarkdownDescription: "Creation timestamp (RFC 3339).",
				Computed:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"updated_at": schema.StringAttribute{MarkdownDescription: "Last configuration change (RFC 3339).", Computed: true},
		},
	}
}

func (r *telemetryDestinationResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var cfg telemetryDestinationModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &cfg)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if (cfg.WorkspacesType.IsNull() || cfg.WorkspacesType.ValueString() == "all") && !cfg.WorkspaceIDs.IsNull() && !cfg.WorkspaceIDs.IsUnknown() {
		resp.Diagnostics.AddAttributeError(path.Root("workspace_ids"), "workspace_ids needs include or exclude",
			"workspace_ids is only allowed when workspaces_type is include or exclude.")
	}
}

func (r *telemetryDestinationResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = clientFromResource(req, client.CredAdmin, &resp.Diagnostics)
}

func telemetryWorkspaces(ctx context.Context, m telemetryDestinationModel, diags *diag.Diagnostics) client.TelemetryDestinationWorkspace {
	ws := client.TelemetryDestinationWorkspace{Type: m.WorkspacesType.ValueString()}
	if ws.Type != "all" {
		ws.WorkspaceIDs = []string{}
		if !m.WorkspaceIDs.IsNull() {
			diags.Append(m.WorkspaceIDs.ElementsAs(ctx, &ws.WorkspaceIDs, false)...)
		}
	}
	return ws
}

func telemetryTraces(m telemetryDestinationModel, update bool) *client.TelemetryDestinationTraces {
	t := &client.TelemetryDestinationTraces{
		ContentMode: new(m.ContentMode.ValueString()),
		Enabled:     new(m.TracesEnabled.ValueBool()),
	}
	switch {
	case !m.TracesEndpointURL.IsNull():
		t.EndpointURL = client.Some(m.TracesEndpointURL.ValueString())
	case update:
		t.EndpointURL = client.Null[string]()
	}
	switch {
	case !m.MaxContentBytes.IsNull():
		t.MaxContentBytes = client.Some(m.MaxContentBytes.ValueInt64())
	case update:
		t.MaxContentBytes = client.Null[int64]()
	}
	return t
}

func configHeaders(ctx context.Context, cfg types.Map, diags *diag.Diagnostics) map[string]string {
	out := map[string]string{}
	if !cfg.IsNull() && !cfg.IsUnknown() {
		diags.Append(cfg.ElementsAs(ctx, &out, false)...)
	}
	return out
}

func (r *telemetryDestinationResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan, cfg telemetryDestinationModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.Config.Get(ctx, &cfg)...)
	if resp.Diagnostics.HasError() {
		return
	}
	in := client.TelemetryDestinationCreate{
		EndpointURL: plan.EndpointURL.ValueString(),
		Workspaces:  telemetryWorkspaces(ctx, plan, &resp.Diagnostics),
		DisplayName: stringPtr(plan.DisplayName),
		Traces:      telemetryTraces(plan, false),
	}
	if h := configHeaders(ctx, cfg.Headers, &resp.Diagnostics); len(h) > 0 {
		in.Headers = h
	}
	if resp.Diagnostics.HasError() {
		return
	}
	d, err := r.client.CreateTelemetryDestination(ctx, in)
	if err != nil {
		apiErrorDiag(&resp.Diagnostics, "Error creating telemetry destination", err)
		return
	}
	tflog.Trace(ctx, "created telemetry destination", map[string]any{"id": d.ID})
	state := plan
	state.Headers = types.MapNull(types.StringType)
	r.flatten(ctx, d, &state, &resp.Diagnostics)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if !plan.Enabled.IsNull() && !plan.Enabled.IsUnknown() && !plan.Enabled.ValueBool() {
		d, err = r.client.UpdateTelemetryDestination(ctx, d.ID, client.TelemetryDestinationUpdate{State: &client.TypedOnly{Type: "disabled"}})
		if err != nil {
			apiErrorDiag(&resp.Diagnostics, "Error disabling telemetry destination", err)
			return
		}
		r.flatten(ctx, d, &state, &resp.Diagnostics)
		resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
	}
}

func (r *telemetryDestinationResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state telemetryDestinationModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	d, err := r.client.GetTelemetryDestination(ctx, state.ID.ValueString())
	if err != nil {
		if client.IsNotFound(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		apiErrorDiag(&resp.Diagnostics, "Error reading telemetry destination", err)
		return
	}
	r.flatten(ctx, d, &state, &resp.Diagnostics)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func hostOf(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return raw
	}
	return strings.ToLower(u.Host)
}

func (r *telemetryDestinationResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state, cfg telemetryDestinationModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	resp.Diagnostics.Append(req.Config.Get(ctx, &cfg)...)
	if resp.Diagnostics.HasError() {
		return
	}
	in := client.TelemetryDestinationUpdate{Traces: telemetryTraces(plan, true)}
	if !plan.EndpointURL.Equal(state.EndpointURL) {
		in.EndpointURL = new(plan.EndpointURL.ValueString())
	}
	if !plan.DisplayName.Equal(state.DisplayName) {
		if plan.DisplayName.IsNull() {
			in.DisplayName = client.Null[string]()
		} else {
			in.DisplayName = client.Some(plan.DisplayName.ValueString())
		}
	}
	if !plan.WorkspacesType.Equal(state.WorkspacesType) || !plan.WorkspaceIDs.Equal(state.WorkspaceIDs) {
		ws := telemetryWorkspaces(ctx, plan, &resp.Diagnostics)
		in.Workspaces = &ws
	}
	if !plan.Enabled.IsNull() && !plan.Enabled.IsUnknown() && !plan.Enabled.Equal(state.Enabled) {
		in.State = &client.TypedOnly{Type: "disabled"}
		if plan.Enabled.ValueBool() {
			in.State.Type = "enabled"
		}
	}
	// Send headers when asked to, or when a new host or port is about to make
	// the API drop them. Names held but no longer configured are removed.
	hostChanged := in.EndpointURL != nil && hostOf(*in.EndpointURL) != hostOf(state.EndpointURL.ValueString())
	if !plan.HeadersVersion.Equal(state.HeadersVersion) || hostChanged {
		want := configHeaders(ctx, cfg.Headers, &resp.Diagnostics)
		in.Headers = map[string]*string{}
		for k, v := range want {
			in.Headers[k] = new(v)
		}
		if !hostChanged {
			var held []string
			resp.Diagnostics.Append(state.HeaderNames.ElementsAs(ctx, &held, false)...)
			for _, n := range held {
				if _, ok := lookupFold(want, n); !ok {
					in.Headers[n] = nil
				}
			}
		}
		if len(in.Headers) == 0 {
			in.Headers = nil
		}
	}
	if resp.Diagnostics.HasError() {
		return
	}
	d, err := r.client.UpdateTelemetryDestination(ctx, state.ID.ValueString(), in)
	if err != nil {
		apiErrorDiag(&resp.Diagnostics, "Error updating telemetry destination", err)
		return
	}
	newState := plan
	newState.Headers = types.MapNull(types.StringType)
	r.flatten(ctx, d, &newState, &resp.Diagnostics)
	resp.Diagnostics.Append(resp.State.Set(ctx, &newState)...)
}

func lookupFold(m map[string]string, name string) (string, bool) {
	for k, v := range m {
		if strings.EqualFold(k, name) {
			return v, true
		}
	}
	return "", false
}

func (r *telemetryDestinationResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state telemetryDestinationModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.client.DeleteTelemetryDestination(ctx, state.ID.ValueString()); err != nil && !client.IsNotFound(err) {
		apiErrorDiag(&resp.Diagnostics, "Error deleting telemetry destination", err)
	}
}

func (r *telemetryDestinationResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

// flatten copies the API object into m. The workspace list comes from its
// own endpoint, because the destination object does not carry it.
func (r *telemetryDestinationResource) flatten(ctx context.Context, d *client.TelemetryDestination, m *telemetryDestinationModel, diags *diag.Diagnostics) {
	m.ID = types.StringValue(d.ID)
	m.EndpointURL = types.StringValue(d.EndpointURL)
	m.DisplayName = stringFromPtr(d.DisplayName)
	names, ds := types.SetValueFrom(ctx, types.StringType, d.HeaderNames)
	diags.Append(ds...)
	m.HeaderNames = names
	m.WorkspacesType = types.StringValue(d.Workspaces.Type)
	if d.Traces.ContentMode != nil {
		m.ContentMode = types.StringValue(*d.Traces.ContentMode)
	}
	if d.Traces.Enabled != nil {
		m.TracesEnabled = types.BoolValue(*d.Traces.Enabled)
	}
	m.TracesEndpointURL = types.StringNull()
	if d.Traces.EndpointURL.Set && !d.Traces.EndpointURL.Null {
		m.TracesEndpointURL = types.StringValue(d.Traces.EndpointURL.Value)
	}
	m.MaxContentBytes = types.Int64Null()
	if d.Traces.MaxContentBytes.Set && !d.Traces.MaxContentBytes.Null {
		m.MaxContentBytes = types.Int64Value(d.Traces.MaxContentBytes.Value)
	}
	m.Enabled = types.BoolValue(d.State.Type == "enabled")
	m.DisabledReason = types.StringValue("")
	if d.State.Reason != nil {
		m.DisabledReason = types.StringValue(d.State.Reason.Type)
	}
	h := d.DeliveryHealth.Traces
	m.LastError, m.LastErrorAt, m.LastSuccessAt = stringFromPtr(h.LastError), stringFromPtr(h.LastErrorAt), stringFromPtr(h.LastSuccessAt)
	m.CreatedAt = types.StringValue(d.CreatedAt)
	m.UpdatedAt = types.StringValue(d.UpdatedAt)

	if d.Workspaces.Type == "all" {
		m.WorkspaceIDs = types.SetNull(types.StringType)
		return
	}
	entries, err := r.client.ListTelemetryDestinationWorkspaces(ctx, d.ID)
	if err != nil {
		apiErrorDiag(diags, "Error reading telemetry destination workspaces", err)
		return
	}
	ids := make([]string, 0, len(entries))
	for _, e := range entries {
		ids = append(ids, e.WorkspaceID)
	}
	// An empty list and an unset attribute mean the same; keep what the
	// configuration says so an empty list does not plan a change.
	if len(ids) == 0 && m.WorkspaceIDs.IsNull() {
		return
	}
	set, ds := types.SetValueFrom(ctx, types.StringType, ids)
	diags.Append(ds...)
	m.WorkspaceIDs = set
}
