package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/uttej-badwane/terraform-provider-anthropic-enterprise/internal/client"
)

func init() {
	registerDataSource(NewOrganizationWebhookDataSource)
	registerDataSource(NewOrganizationWebhooksDataSource)
}

var (
	_ datasource.DataSourceWithConfigure = &organizationWebhookDataSource{}
	_ datasource.DataSourceWithConfigure = &organizationWebhooksDataSource{}
)

var attrTypesOrganizationWebhook = map[string]attr.Type{
	"id":              types.StringType,
	"url":             types.StringType,
	"enabled_events":  types.SetType{ElemType: types.StringType},
	"name":            types.StringType,
	"description":     types.StringType,
	"enabled":         types.BoolType,
	"disabled_reason": types.StringType,
	"created_at":      types.StringType,
	"updated_at":      types.StringType,
}

// organizationWebhookAttrs describes an endpoint. The signing secret is not
// here: no read returns it.
func organizationWebhookAttrs() map[string]schema.Attribute {
	return map[string]schema.Attribute{
		"url":             schema.StringAttribute{MarkdownDescription: "HTTPS URL deliveries are sent to.", Computed: true, Sensitive: true},
		"enabled_events":  schema.SetAttribute{MarkdownDescription: "Event types delivered.", Computed: true, ElementType: types.StringType},
		"name":            dsString("Short label. Empty when none was given."),
		"description":     dsString("Notes. Empty when none were given."),
		"enabled":         schema.BoolAttribute{MarkdownDescription: "Whether deliveries are sent.", Computed: true},
		"disabled_reason": dsString("Why Anthropic disabled the endpoint, if it did."),
		"created_at":      dsString("Creation timestamp."),
		"updated_at":      dsString("Last update timestamp."),
	}
}

func organizationWebhookObject(ctx context.Context, ep *client.OrganizationWebhookEndpoint) (types.Object, diag.Diagnostics) {
	events, diags := types.SetValueFrom(ctx, types.StringType, ep.EnabledEvents)
	obj, d := types.ObjectValue(attrTypesOrganizationWebhook, map[string]attr.Value{
		"id":              types.StringValue(ep.ID),
		"url":             types.StringValue(ep.URL),
		"enabled_events":  events,
		"name":            types.StringValue(ep.Name),
		"description":     types.StringValue(ep.Description),
		"enabled":         types.BoolValue(ep.State == "enabled"),
		"disabled_reason": types.StringValue(ep.DisabledReason),
		"created_at":      types.StringValue(ep.CreatedAt),
		"updated_at":      types.StringValue(ep.UpdatedAt),
	})
	diags.Append(d...)
	return obj, diags
}

// NewOrganizationWebhookDataSource returns the anthropic_organization_webhook data source.
func NewOrganizationWebhookDataSource() datasource.DataSource {
	return &organizationWebhookDataSource{}
}

type organizationWebhookDataSource struct{ client *client.Client }

func (d *organizationWebhookDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_organization_webhook"
}

func (d *organizationWebhookDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	attrs := organizationWebhookAttrs()
	attrs["id"] = schema.StringAttribute{MarkdownDescription: "Webhook endpoint id.", Required: true}
	resp.Schema = schema.Schema{
		MarkdownDescription: "Reads one organization webhook endpoint by id. Requires `admin_api_key` or `oauth_token`. " +
			"The signing secret is never returned by a read.",
		Attributes: attrs,
	}
}

func (d *organizationWebhookDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.client = clientFromDataSource(req, client.CredAdmin, &resp.Diagnostics)
}

func (d *organizationWebhookDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var id types.String
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("id"), &id)...)
	if resp.Diagnostics.HasError() {
		return
	}
	ep, err := d.client.GetOrganizationWebhook(ctx, id.ValueString())
	if err != nil {
		apiErrorDiag(&resp.Diagnostics, "Error reading organization webhook", err)
		return
	}
	obj, diags := organizationWebhookObject(ctx, ep)
	resp.Diagnostics.Append(diags...)
	resp.Diagnostics.Append(resp.State.Set(ctx, obj)...)
}

// NewOrganizationWebhooksDataSource returns the anthropic_organization_webhooks data source.
func NewOrganizationWebhooksDataSource() datasource.DataSource {
	return &organizationWebhooksDataSource{}
}

type organizationWebhooksDataSource struct{ client *client.Client }

type organizationWebhooksModel struct {
	Webhooks types.List `tfsdk:"webhooks"`
}

func (d *organizationWebhooksDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_organization_webhooks"
}

func (d *organizationWebhooksDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	attrs := organizationWebhookAttrs()
	attrs["id"] = dsString("Webhook endpoint id.")
	resp.Schema = schema.Schema{
		MarkdownDescription: "Lists the organization's webhook endpoints, newest first. Endpoints that belong to a workspace " +
			"are not included. Requires `admin_api_key` or `oauth_token`.",
		Attributes: map[string]schema.Attribute{
			"webhooks": schema.ListNestedAttribute{
				MarkdownDescription: "Webhook endpoints.",
				Computed:            true,
				NestedObject:        schema.NestedAttributeObject{Attributes: attrs},
			},
		},
	}
}

func (d *organizationWebhooksDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.client = clientFromDataSource(req, client.CredAdmin, &resp.Diagnostics)
}

func (d *organizationWebhooksDataSource) Read(ctx context.Context, _ datasource.ReadRequest, resp *datasource.ReadResponse) {
	list, err := d.client.ListOrganizationWebhooks(ctx)
	if err != nil {
		apiErrorDiag(&resp.Diagnostics, "Error listing organization webhooks", err)
		return
	}
	objs := make([]attr.Value, 0, len(list))
	for i := range list {
		obj, diags := organizationWebhookObject(ctx, &list[i])
		resp.Diagnostics.Append(diags...)
		objs = append(objs, obj)
	}
	l, diags := types.ListValue(types.ObjectType{AttrTypes: attrTypesOrganizationWebhook}, objs)
	resp.Diagnostics.Append(diags...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &organizationWebhooksModel{Webhooks: l})...)
}
