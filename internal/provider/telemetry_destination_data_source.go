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
	registerDataSource(NewTelemetryDestinationDataSource)
	registerDataSource(NewTelemetryDestinationsDataSource)
}

var attrTypesTelemetryDestination = map[string]attr.Type{
	"id":                  types.StringType,
	"endpoint_url":        types.StringType,
	"display_name":        types.StringType,
	"header_names":        types.SetType{ElemType: types.StringType},
	"workspaces_type":     types.StringType,
	"content_mode":        types.StringType,
	"traces_enabled":      types.BoolType,
	"traces_endpoint_url": types.StringType,
	"max_content_bytes":   types.Int64Type,
	"enabled":             types.BoolType,
	"disabled_reason":     types.StringType,
	"last_error":          types.StringType,
	"last_error_at":       types.StringType,
	"last_success_at":     types.StringType,
	"created_at":          types.StringType,
	"updated_at":          types.StringType,
}

func telemetryDestinationAttrs() map[string]schema.Attribute {
	return map[string]schema.Attribute{
		"endpoint_url":        dsString("Base URL of the collector's OTLP/HTTP endpoint."),
		"display_name":        dsString("Display name."),
		"header_names":        schema.SetAttribute{MarkdownDescription: "Names of the stored headers. Values are never returned.", Computed: true, ElementType: types.StringType},
		"workspaces_type":     dsString("`all`, `include` or `exclude`."),
		"content_mode":        dsString("`metadata_only` or `content`."),
		"traces_enabled":      dsBool("Whether the destination receives traces."),
		"traces_endpoint_url": dsString("Full traces URL, when set."),
		"max_content_bytes":   dsInt64("Most bytes of content per span, when set."),
		"enabled":             dsBool("Whether the destination receives deliveries."),
		"disabled_reason":     dsString("Why it is disabled; empty when enabled."),
		"last_error":          dsString("Most recent failed delivery."),
		"last_error_at":       dsString("Time of `last_error`."),
		"last_success_at":     dsString("Time of the most recent successful delivery."),
		"created_at":          dsString("Creation timestamp."),
		"updated_at":          dsString("Last configuration change."),
	}
}

func telemetryDestinationObject(ctx context.Context, d *client.TelemetryDestination) (types.Object, diag.Diagnostics) {
	names, diags := types.SetValueFrom(ctx, types.StringType, d.HeaderNames)
	reason := ""
	if d.State.Reason != nil {
		reason = d.State.Reason.Type
	}
	tURL, maxBytes := types.StringNull(), types.Int64Null()
	if d.Traces.EndpointURL.Set && !d.Traces.EndpointURL.Null {
		tURL = types.StringValue(d.Traces.EndpointURL.Value)
	}
	if d.Traces.MaxContentBytes.Set && !d.Traces.MaxContentBytes.Null {
		maxBytes = types.Int64Value(d.Traces.MaxContentBytes.Value)
	}
	h := d.DeliveryHealth.Traces
	obj, ds := types.ObjectValue(attrTypesTelemetryDestination, map[string]attr.Value{
		"id":                  types.StringValue(d.ID),
		"endpoint_url":        types.StringValue(d.EndpointURL),
		"display_name":        stringFromPtr(d.DisplayName),
		"header_names":        names,
		"workspaces_type":     types.StringValue(d.Workspaces.Type),
		"content_mode":        stringFromPtr(d.Traces.ContentMode),
		"traces_enabled":      boolFromPtrOrNull(d.Traces.Enabled),
		"traces_endpoint_url": tURL,
		"max_content_bytes":   maxBytes,
		"enabled":             types.BoolValue(d.State.Type == "enabled"),
		"disabled_reason":     types.StringValue(reason),
		"last_error":          stringFromPtr(h.LastError),
		"last_error_at":       stringFromPtr(h.LastErrorAt),
		"last_success_at":     stringFromPtr(h.LastSuccessAt),
		"created_at":          types.StringValue(d.CreatedAt),
		"updated_at":          types.StringValue(d.UpdatedAt),
	})
	diags.Append(ds...)
	return obj, diags
}

// NewTelemetryDestinationDataSource returns the anthropic_telemetry_destination data source.
func NewTelemetryDestinationDataSource() datasource.DataSource {
	return &telemetryDestinationDataSource{}
}

type telemetryDestinationDataSource struct{ client *client.Client }

func (d *telemetryDestinationDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_telemetry_destination"
}

func (d *telemetryDestinationDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	attrs := telemetryDestinationAttrs()
	attrs["id"] = schema.StringAttribute{MarkdownDescription: "Destination id.", Required: true}
	resp.Schema = schema.Schema{
		MarkdownDescription: "Reads one OpenTelemetry destination, including its latest delivery results. Requires `admin_api_key` or `oauth_token`.",
		Attributes:          attrs,
	}
}

func (d *telemetryDestinationDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.client = clientFromDataSource(req, client.CredAdmin, &resp.Diagnostics)
}

func (d *telemetryDestinationDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var id types.String
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("id"), &id)...)
	if resp.Diagnostics.HasError() {
		return
	}
	dest, err := d.client.GetTelemetryDestination(ctx, id.ValueString())
	if err != nil {
		apiErrorDiag(&resp.Diagnostics, "Error reading telemetry destination", err)
		return
	}
	obj, diags := telemetryDestinationObject(ctx, dest)
	resp.Diagnostics.Append(diags...)
	resp.Diagnostics.Append(resp.State.Set(ctx, obj)...)
}

// NewTelemetryDestinationsDataSource returns the anthropic_telemetry_destinations data source.
func NewTelemetryDestinationsDataSource() datasource.DataSource {
	return &telemetryDestinationsDataSource{}
}

type telemetryDestinationsDataSource struct{ client *client.Client }

type telemetryDestinationsModel struct {
	Destinations types.List `tfsdk:"destinations"`
}

func (d *telemetryDestinationsDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_telemetry_destinations"
}

func (d *telemetryDestinationsDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	attrs := telemetryDestinationAttrs()
	attrs["id"] = dsString("Destination id.")
	resp.Schema = schema.Schema{
		MarkdownDescription: "Lists the organization's OpenTelemetry destinations. Requires `admin_api_key` or `oauth_token`.",
		Attributes: map[string]schema.Attribute{
			"destinations": schema.ListNestedAttribute{
				MarkdownDescription: "Telemetry destinations.",
				Computed:            true,
				NestedObject:        schema.NestedAttributeObject{Attributes: attrs},
			},
		},
	}
}

func (d *telemetryDestinationsDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.client = clientFromDataSource(req, client.CredAdmin, &resp.Diagnostics)
}

func (d *telemetryDestinationsDataSource) Read(ctx context.Context, _ datasource.ReadRequest, resp *datasource.ReadResponse) {
	list, err := d.client.ListTelemetryDestinations(ctx)
	if err != nil {
		apiErrorDiag(&resp.Diagnostics, "Error listing telemetry destinations", err)
		return
	}
	objs := make([]attr.Value, 0, len(list))
	for i := range list {
		obj, diags := telemetryDestinationObject(ctx, &list[i])
		resp.Diagnostics.Append(diags...)
		objs = append(objs, obj)
	}
	l, diags := types.ListValue(types.ObjectType{AttrTypes: attrTypesTelemetryDestination}, objs)
	resp.Diagnostics.Append(diags...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &telemetryDestinationsModel{Destinations: l})...)
}
