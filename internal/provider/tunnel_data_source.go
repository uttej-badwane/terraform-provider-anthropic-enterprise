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
	registerDataSource(NewTunnelDataSource)
	registerDataSource(NewTunnelsDataSource)
	registerDataSource(NewTunnelCertificatesDataSource)
}

var attrTypesTunnel = map[string]attr.Type{
	"id": types.StringType, "display_name": types.StringType, "domain": types.StringType,
	"created_at": types.StringType, "archived_at": types.StringType,
}

var attrTypesTunnelCert = map[string]attr.Type{
	"id": types.StringType, "tunnel_id": types.StringType, "fingerprint": types.StringType,
	"expires_at": types.StringType, "created_at": types.StringType, "archived_at": types.StringType,
}

func tunnelAttrs() map[string]schema.Attribute {
	return map[string]schema.Attribute{
		"display_name": dsString("Display name."),
		"domain":       dsString("Domain Anthropic reaches the tunnel on."),
		"created_at":   dsString("Creation timestamp."),
		"archived_at":  dsString("When the tunnel was archived; null while it is in use."),
	}
}

func tunnelValues(t *client.Tunnel) map[string]attr.Value {
	return map[string]attr.Value{
		"id": types.StringValue(t.ID), "display_name": stringFromPtr(t.DisplayName), "domain": types.StringValue(t.Domain),
		"created_at": types.StringValue(t.CreatedAt), "archived_at": stringFromPtr(t.ArchivedAt),
	}
}

// --- anthropic_tunnel ---

// NewTunnelDataSource returns the anthropic_tunnel data source.
func NewTunnelDataSource() datasource.DataSource { return &tunnelDataSource{} }

type tunnelDataSource struct{ client *client.Client }

func (d *tunnelDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_tunnel"
}

func (d *tunnelDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	attrs := tunnelAttrs()
	attrs["id"] = schema.StringAttribute{MarkdownDescription: "Tunnel id.", Required: true}
	resp.Schema = schema.Schema{MarkdownDescription: "Reads one MCP tunnel. Beta. " + tunnelAuthNote, Attributes: attrs}
}

func (d *tunnelDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.client = clientFromDataSource(req, client.CredOAuth, &resp.Diagnostics)
}

func (d *tunnelDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var id types.String
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("id"), &id)...)
	if resp.Diagnostics.HasError() {
		return
	}
	t, err := d.client.GetTunnel(ctx, id.ValueString())
	if err != nil {
		apiErrorDiag(&resp.Diagnostics, "Error reading tunnel", err)
		return
	}
	obj, diags := types.ObjectValue(attrTypesTunnel, tunnelValues(t))
	resp.Diagnostics.Append(diags...)
	resp.Diagnostics.Append(resp.State.Set(ctx, obj)...)
}

// --- anthropic_tunnels ---

// NewTunnelsDataSource returns the anthropic_tunnels data source.
func NewTunnelsDataSource() datasource.DataSource { return &tunnelsDataSource{} }

type tunnelsDataSource struct{ client *client.Client }

type tunnelsModel struct {
	IncludeArchived types.Bool `tfsdk:"include_archived"`
	Tunnels         types.List `tfsdk:"tunnels"`
}

func (d *tunnelsDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_tunnels"
}

func (d *tunnelsDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	attrs := tunnelAttrs()
	attrs["id"] = dsString("Tunnel id.")
	resp.Schema = schema.Schema{
		MarkdownDescription: "Lists the MCP tunnels. Beta. " + tunnelAuthNote,
		Attributes: map[string]schema.Attribute{
			"include_archived": schema.BoolAttribute{MarkdownDescription: "Include archived tunnels. Defaults to `false`.", Optional: true},
			"tunnels": schema.ListNestedAttribute{
				MarkdownDescription: "Tunnels.", Computed: true,
				NestedObject: schema.NestedAttributeObject{Attributes: attrs},
			},
		},
	}
}

func (d *tunnelsDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.client = clientFromDataSource(req, client.CredOAuth, &resp.Diagnostics)
}

func (d *tunnelsDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var m tunnelsModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	list, err := d.client.ListTunnels(ctx, m.IncludeArchived.ValueBool())
	if err != nil {
		apiErrorDiag(&resp.Diagnostics, "Error listing tunnels", err)
		return
	}
	objs := make([]attr.Value, 0, len(list))
	for i := range list {
		obj, diags := types.ObjectValue(attrTypesTunnel, tunnelValues(&list[i]))
		resp.Diagnostics.Append(diags...)
		objs = append(objs, obj)
	}
	l, diags := types.ListValue(types.ObjectType{AttrTypes: attrTypesTunnel}, objs)
	resp.Diagnostics.Append(diags...)
	m.Tunnels = l
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

// --- anthropic_tunnel_certificates ---

// NewTunnelCertificatesDataSource returns the anthropic_tunnel_certificates data source.
func NewTunnelCertificatesDataSource() datasource.DataSource { return &tunnelCertificatesDataSource{} }

type tunnelCertificatesDataSource struct{ client *client.Client }

type tunnelCertificatesModel struct {
	TunnelID        types.String `tfsdk:"tunnel_id"`
	IncludeArchived types.Bool   `tfsdk:"include_archived"`
	Certificates    types.List   `tfsdk:"certificates"`
}

func (d *tunnelCertificatesDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_tunnel_certificates"
}

func (d *tunnelCertificatesDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Lists the CA certificates of one MCP tunnel, for spotting ones close to expiry. Beta. " + tunnelAuthNote,
		Attributes: map[string]schema.Attribute{
			"tunnel_id":        schema.StringAttribute{MarkdownDescription: "Tunnel id.", Required: true},
			"include_archived": schema.BoolAttribute{MarkdownDescription: "Include archived certificates. Defaults to `false`.", Optional: true},
			"certificates": schema.ListNestedAttribute{
				MarkdownDescription: "Certificates.", Computed: true,
				NestedObject: schema.NestedAttributeObject{Attributes: map[string]schema.Attribute{
					"id":          dsString("Certificate id."),
					"tunnel_id":   dsString("Tunnel id."),
					"fingerprint": dsString("SHA-256 fingerprint."),
					"expires_at":  dsString("When the certificate expires."),
					"created_at":  dsString("Creation timestamp."),
					"archived_at": dsString("When it was archived; null while in use."),
				}},
			},
		},
	}
}

func (d *tunnelCertificatesDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.client = clientFromDataSource(req, client.CredOAuth, &resp.Diagnostics)
}

func (d *tunnelCertificatesDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var m tunnelCertificatesModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	list, err := d.client.ListTunnelCertificates(ctx, m.TunnelID.ValueString(), m.IncludeArchived.ValueBool())
	if err != nil {
		apiErrorDiag(&resp.Diagnostics, "Error listing tunnel certificates", err)
		return
	}
	objs := make([]attr.Value, 0, len(list))
	for _, c := range list {
		obj, diags := types.ObjectValue(attrTypesTunnelCert, map[string]attr.Value{
			"id": types.StringValue(c.ID), "tunnel_id": types.StringValue(c.TunnelID), "fingerprint": types.StringValue(c.Fingerprint),
			"expires_at": stringFromPtr(c.ExpiresAt), "created_at": types.StringValue(c.CreatedAt), "archived_at": stringFromPtr(c.ArchivedAt),
		})
		resp.Diagnostics.Append(diags...)
		objs = append(objs, obj)
	}
	l, diags := types.ListValue(types.ObjectType{AttrTypes: attrTypesTunnelCert}, objs)
	resp.Diagnostics.Append(diags...)
	m.Certificates = l
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}
