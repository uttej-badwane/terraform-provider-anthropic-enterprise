package provider

import (
	"context"
	"regexp"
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
	registerResource(NewTunnelResource)
	registerResource(NewTunnelCertificateResource)
}

const tunnelAuthNote = "Requires `oauth_token` holding a token with the `workspace:manage_tunnels` scope, such as one " +
	"minted by `anthropic_federation_token`. Admin API keys are refused. Since that token usually differs from the " +
	"one other resources use, give tunnels their own provider alias."

var pemCertRe = regexp.MustCompile(`^\s*-----BEGIN CERTIFICATE-----`)

// replaceUnlessImported forces replacement, except when the prior value is
// null because the API does not return it and the resource was imported.
func replaceUnlessImported() []planmodifier.String {
	return []planmodifier.String{stringplanmodifier.RequiresReplaceIf(
		func(_ context.Context, req planmodifier.StringRequest, resp *stringplanmodifier.RequiresReplaceIfFuncResponse) {
			resp.RequiresReplace = !req.StateValue.IsNull()
		},
		"Changing the value replaces the object.", "Changing the value replaces the object.")}
}

func useState() []planmodifier.String {
	return []planmodifier.String{stringplanmodifier.UseStateForUnknown()}
}

// --- anthropic_tunnel ---------------------------------------------------------

var (
	_ resource.Resource                = &tunnelResource{}
	_ resource.ResourceWithConfigure   = &tunnelResource{}
	_ resource.ResourceWithImportState = &tunnelResource{}
)

// NewTunnelResource returns the anthropic_tunnel resource.
func NewTunnelResource() resource.Resource { return &tunnelResource{} }

type tunnelResource struct{ client *client.Client }

type tunnelModel struct {
	ID          types.String `tfsdk:"id"`
	DisplayName types.String `tfsdk:"display_name"`
	Domain      types.String `tfsdk:"domain"`
	CreatedAt   types.String `tfsdk:"created_at"`
}

func (r *tunnelResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_tunnel"
}

func (r *tunnelResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "An MCP tunnel: a private path from Anthropic to MCP servers on your own network, served by a " +
			"tunnel client you run. Beta (`" + client.BetaTunnels + "`).\n\n" + tunnelAuthNote + "\n\n" +
			"Read the tunnel client's token with the `anthropic_tunnel_token` ephemeral resource, so it never reaches state.\n\n" +
			"~> The API has no way to change or delete a tunnel. Changing `display_name` archives this tunnel and creates " +
			"a new one, and destroy archives it. Archiving cannot be undone: the domain stops working and is not reused.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{MarkdownDescription: "Tunnel id.", Computed: true, PlanModifiers: useState()},
			"display_name": schema.StringAttribute{
				MarkdownDescription: "Human-readable name. Changing it replaces the tunnel.",
				Optional:            true,
				Validators:          []validator.String{stringvalidator.LengthBetween(1, 255)},
				PlanModifiers:       replaceString(),
			},
			"domain": schema.StringAttribute{
				MarkdownDescription: "Domain Anthropic reaches the tunnel on. MCP server URLs behind the tunnel use it.",
				Computed:            true,
				PlanModifiers:       useState(),
			},
			"created_at": schema.StringAttribute{MarkdownDescription: "Creation timestamp (RFC 3339).", Computed: true, PlanModifiers: useState()},
		},
	}
}

func (r *tunnelResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = clientFromResource(req, client.CredOAuth, &resp.Diagnostics)
}

func flattenTunnel(t *client.Tunnel, m *tunnelModel) {
	m.ID = types.StringValue(t.ID)
	m.DisplayName = stringFromPtr(t.DisplayName)
	m.Domain = types.StringValue(t.Domain)
	m.CreatedAt = types.StringValue(t.CreatedAt)
}

func (r *tunnelResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan tunnelModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	t, err := r.client.CreateTunnel(ctx, stringPtr(plan.DisplayName))
	if err != nil {
		apiErrorDiag(&resp.Diagnostics, "Error creating tunnel", err)
		return
	}
	flattenTunnel(t, &plan)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *tunnelResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state tunnelModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	t, err := r.client.GetTunnel(ctx, state.ID.ValueString())
	if err != nil {
		if client.IsNotFound(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		apiErrorDiag(&resp.Diagnostics, "Error reading tunnel", err)
		return
	}
	if t.ArchivedAt != nil { // archived outside Terraform: gone for good
		resp.State.RemoveResource(ctx)
		return
	}
	flattenTunnel(t, &state)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

// Update is never called: every configurable attribute forces replacement.
func (r *tunnelResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	resp.Diagnostics.Append(resp.State.Set(ctx, req.Plan.Raw)...)
}

func (r *tunnelResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state tunnelModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if _, err := r.client.ArchiveTunnel(ctx, state.ID.ValueString()); err != nil && !client.IsNotFound(err) {
		apiErrorDiag(&resp.Diagnostics, "Error archiving tunnel", err)
	}
}

func (r *tunnelResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

// --- anthropic_tunnel_certificate ----------------------------------------------

var (
	_ resource.Resource                = &tunnelCertificateResource{}
	_ resource.ResourceWithConfigure   = &tunnelCertificateResource{}
	_ resource.ResourceWithImportState = &tunnelCertificateResource{}
)

// NewTunnelCertificateResource returns the anthropic_tunnel_certificate resource.
func NewTunnelCertificateResource() resource.Resource { return &tunnelCertificateResource{} }

type tunnelCertificateResource struct{ client *client.Client }

type tunnelCertificateModel struct {
	ID               types.String `tfsdk:"id"`
	TunnelID         types.String `tfsdk:"tunnel_id"`
	CACertificatePEM types.String `tfsdk:"ca_certificate_pem"`
	Fingerprint      types.String `tfsdk:"fingerprint"`
	ExpiresAt        types.String `tfsdk:"expires_at"`
	CreatedAt        types.String `tfsdk:"created_at"`
}

func (r *tunnelCertificateResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_tunnel_certificate"
}

func (r *tunnelCertificateResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "A CA certificate a tunnel trusts for the TLS connection to your MCP servers. A tunnel holds " +
			"at most two, so a new CA can be added before the old one is removed. Beta.\n\n" + tunnelAuthNote + "\n\n" +
			"~> Destroy archives the certificate, which cannot be undone. Changing either attribute archives it and adds " +
			"a new one; to rotate without a gap, add the new certificate as a second resource first.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{MarkdownDescription: "Certificate id.", Computed: true, PlanModifiers: useState()},
			"tunnel_id": schema.StringAttribute{
				MarkdownDescription: "Tunnel the certificate belongs to.",
				Required:            true,
				PlanModifiers:       replaceString(),
			},
			"ca_certificate_pem": schema.StringAttribute{
				MarkdownDescription: "One PEM-encoded CA certificate, with no private key. It is public, so it is kept in state.",
				Required:            true,
				Validators: []validator.String{
					stringvalidator.LengthAtMost(8192),
					stringvalidator.RegexMatches(pemCertRe, "must be one PEM certificate (-----BEGIN CERTIFICATE-----)"),
				},
				PlanModifiers: replaceUnlessImported(),
			},
			"fingerprint": schema.StringAttribute{MarkdownDescription: "SHA-256 fingerprint.", Computed: true, PlanModifiers: useState()},
			"expires_at":  schema.StringAttribute{MarkdownDescription: "When the certificate expires.", Computed: true, PlanModifiers: useState()},
			"created_at":  schema.StringAttribute{MarkdownDescription: "Creation timestamp (RFC 3339).", Computed: true, PlanModifiers: useState()},
		},
	}
}

func (r *tunnelCertificateResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = clientFromResource(req, client.CredOAuth, &resp.Diagnostics)
}

func flattenTunnelCert(c *client.TunnelCertificate, m *tunnelCertificateModel) {
	m.ID = types.StringValue(c.ID)
	m.TunnelID = types.StringValue(c.TunnelID)
	m.Fingerprint = types.StringValue(c.Fingerprint)
	m.ExpiresAt = stringFromPtr(c.ExpiresAt)
	m.CreatedAt = types.StringValue(c.CreatedAt)
}

func (r *tunnelCertificateResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan tunnelCertificateModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	c, err := r.client.CreateTunnelCertificate(ctx, plan.TunnelID.ValueString(), plan.CACertificatePEM.ValueString())
	if err != nil {
		apiErrorDiag(&resp.Diagnostics, "Error adding tunnel certificate", err)
		return
	}
	flattenTunnelCert(c, &plan)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *tunnelCertificateResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state tunnelCertificateModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	c, err := r.client.GetTunnelCertificate(ctx, state.TunnelID.ValueString(), state.ID.ValueString())
	if err != nil {
		if client.IsNotFound(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		apiErrorDiag(&resp.Diagnostics, "Error reading tunnel certificate", err)
		return
	}
	if c.ArchivedAt != nil {
		resp.State.RemoveResource(ctx)
		return
	}
	flattenTunnelCert(c, &state)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

// Update only runs after an import, to record the configured PEM.
func (r *tunnelCertificateResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	resp.Diagnostics.Append(resp.State.Set(ctx, req.Plan.Raw)...)
}

func (r *tunnelCertificateResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state tunnelCertificateModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if _, err := r.client.ArchiveTunnelCertificate(ctx, state.TunnelID.ValueString(), state.ID.ValueString()); err != nil && !client.IsNotFound(err) {
		apiErrorDiag(&resp.Diagnostics, "Error archiving tunnel certificate", err)
	}
}

// ImportState takes tunnel_id/certificate_id. The API does not return the
// PEM, so the next apply records the configured one without replacing.
func (r *tunnelCertificateResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	tunnelID, certID, ok := strings.Cut(req.ID, "/")
	if !ok || tunnelID == "" || certID == "" {
		resp.Diagnostics.AddError("Invalid import id", "Expected tunnel_id/certificate_id.")
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("tunnel_id"), tunnelID)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), certID)...)
}
