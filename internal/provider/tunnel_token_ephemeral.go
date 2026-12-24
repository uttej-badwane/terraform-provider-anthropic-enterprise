package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/ephemeral"
	"github.com/hashicorp/terraform-plugin-framework/ephemeral/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/uttej-badwane/terraform-provider-anthropic-enterprise/internal/client"
)

var _ ephemeral.EphemeralResourceWithConfigure = &tunnelTokenEphemeralResource{}

func init() { registerEphemeralResource(NewTunnelTokenEphemeralResource) }

// NewTunnelTokenEphemeralResource reveals a tunnel client's token.
func NewTunnelTokenEphemeralResource() ephemeral.EphemeralResource {
	return &tunnelTokenEphemeralResource{}
}

type tunnelTokenEphemeralResource struct{ client *client.Client }

type tunnelTokenModel struct {
	TunnelID types.String `tfsdk:"tunnel_id"`
	Token    types.String `tfsdk:"token"`
}

func (r *tunnelTokenEphemeralResource) Metadata(_ context.Context, req ephemeral.MetadataRequest, resp *ephemeral.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_tunnel_token"
}

func (r *tunnelTokenEphemeralResource) Schema(_ context.Context, _ ephemeral.SchemaRequest, resp *ephemeral.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Reveals the token a tunnel client uses to connect, so it can be passed straight to a " +
			"write-only attribute or a secrets manager without being stored in state or the plan. Beta.\n\n" +
			tunnelAuthNote + "\n\n~> Requires Terraform 1.10 or later. Anyone with the token can serve the tunnel; " +
			"keep it out of outputs and logs.",
		Attributes: map[string]schema.Attribute{
			"tunnel_id": schema.StringAttribute{MarkdownDescription: "Tunnel to reveal the token of.", Required: true},
			"token":     schema.StringAttribute{MarkdownDescription: "The tunnel client's token.", Computed: true, Sensitive: true},
		},
	}
}

func (r *tunnelTokenEphemeralResource) Configure(_ context.Context, req ephemeral.ConfigureRequest, resp *ephemeral.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	c, ok := req.ProviderData.(*client.Client)
	if !ok {
		resp.Diagnostics.AddError("Unexpected provider data", "Expected *client.Client.")
		return
	}
	if !c.Has(client.CredOAuth) {
		resp.Diagnostics.AddError("Missing credential for this resource", (&client.MissingCredentialError{Class: client.CredOAuth}).Error())
		return
	}
	r.client = c
}

func (r *tunnelTokenEphemeralResource) Open(ctx context.Context, req ephemeral.OpenRequest, resp *ephemeral.OpenResponse) {
	var cfg tunnelTokenModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &cfg)...)
	if resp.Diagnostics.HasError() {
		return
	}
	tok, err := r.client.RevealTunnelToken(ctx, cfg.TunnelID.ValueString())
	if err != nil {
		apiErrorDiag(&resp.Diagnostics, "Error revealing tunnel token", err)
		return
	}
	cfg.Token = types.StringValue(tok.TunnelToken)
	resp.Diagnostics.Append(resp.Result.Set(ctx, &cfg)...)
}
