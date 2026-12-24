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
	registerDataSource(NewExternalStorageDataSource)
	registerDataSource(NewExternalStoragesDataSource)
}

var attrTypesExternalStorage = map[string]attr.Type{
	"id":                     types.StringType,
	"cloud":                  types.StringType,
	"bucket_name":            types.StringType,
	"region":                 types.StringType,
	"account_id":             types.StringType,
	"project_number":         types.StringType,
	"display_name":           types.StringType,
	"user_profile_id":        types.StringType,
	"status":                 types.StringType,
	"healthy":                types.BoolType,
	"last_checked_at":        types.StringType,
	"removal_started":        types.BoolType,
	"setup_template_version": types.StringType,
	"created_at":             types.StringType,
	"updated_at":             types.StringType,
}

func externalStorageAttrs() map[string]schema.Attribute {
	return map[string]schema.Attribute{
		"cloud":                  dsString("`aws` or `gcp`."),
		"bucket_name":            dsString("Bucket name."),
		"region":                 dsString("Bucket region."),
		"account_id":             dsString("AWS account id, for `aws`."),
		"project_number":         dsString("Google Cloud project number, for `gcp`."),
		"display_name":           dsString("Display name."),
		"user_profile_id":        dsString("User profile the storage belongs to, if any."),
		"status":                 dsString("Registration status."),
		"healthy":                dsBool("Result of the latest health check."),
		"last_checked_at":        dsString("Time of the latest health check."),
		"removal_started":        dsBool("Whether removal has started."),
		"setup_template_version": dsString("Setup template version."),
		"created_at":             dsString("Creation timestamp."),
		"updated_at":             dsString("Last change."),
	}
}

func externalStorageObject(e *client.ExternalStorage) (types.Object, diag.Diagnostics) {
	return types.ObjectValue(attrTypesExternalStorage, map[string]attr.Value{
		"id":                     types.StringValue(e.ID),
		"cloud":                  types.StringValue(e.ProviderConfig.Type),
		"bucket_name":            types.StringValue(e.ProviderConfig.BucketName),
		"region":                 types.StringValue(e.ProviderConfig.Region),
		"account_id":             stringFromPtr(e.ProviderConfig.AccountID),
		"project_number":         stringFromPtr(e.ProviderConfig.ProjectNumber),
		"display_name":           stringFromPtr(e.DisplayName),
		"user_profile_id":        stringFromPtr(e.UserProfileID),
		"status":                 types.StringValue(e.Status.Type),
		"healthy":                boolFromPtrOrNull(e.Status.Healthy),
		"last_checked_at":        stringFromPtr(e.Status.LastCheckedAt),
		"removal_started":        boolFromPtrOrNull(e.Status.RemovalStarted),
		"setup_template_version": stringFromPtr(e.SetupTemplateVersion),
		"created_at":             types.StringValue(e.CreatedAt),
		"updated_at":             types.StringValue(e.UpdatedAt),
	})
}

// NewExternalStorageDataSource returns the anthropic_external_storage data source.
func NewExternalStorageDataSource() datasource.DataSource { return &externalStorageDataSource{} }

type externalStorageDataSource struct{ client *client.Client }

func (d *externalStorageDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_external_storage"
}

func (d *externalStorageDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	attrs := externalStorageAttrs()
	attrs["id"] = schema.StringAttribute{MarkdownDescription: "External storage id.", Required: true}
	resp.Schema = schema.Schema{
		MarkdownDescription: "Reads one external storage registration and its health. Beta. Requires `admin_api_key` or `oauth_token`.",
		Attributes:          attrs,
	}
}

func (d *externalStorageDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.client = clientFromDataSource(req, client.CredAdmin, &resp.Diagnostics)
}

func (d *externalStorageDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var id types.String
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("id"), &id)...)
	if resp.Diagnostics.HasError() {
		return
	}
	e, err := d.client.GetExternalStorage(ctx, id.ValueString())
	if err != nil {
		apiErrorDiag(&resp.Diagnostics, "Error reading external storage", err)
		return
	}
	obj, diags := externalStorageObject(e)
	resp.Diagnostics.Append(diags...)
	resp.Diagnostics.Append(resp.State.Set(ctx, obj)...)
}

// NewExternalStoragesDataSource returns the anthropic_external_storages data source.
func NewExternalStoragesDataSource() datasource.DataSource { return &externalStoragesDataSource{} }

type externalStoragesDataSource struct{ client *client.Client }

type externalStoragesModel struct {
	Storages types.List `tfsdk:"storages"`
}

func (d *externalStoragesDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_external_storages"
}

func (d *externalStoragesDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	attrs := externalStorageAttrs()
	attrs["id"] = dsString("External storage id.")
	resp.Schema = schema.Schema{
		MarkdownDescription: "Lists the organization's external storage registrations. Beta. Requires `admin_api_key` or `oauth_token`.",
		Attributes: map[string]schema.Attribute{
			"storages": schema.ListNestedAttribute{
				MarkdownDescription: "External storage registrations.",
				Computed:            true,
				NestedObject:        schema.NestedAttributeObject{Attributes: attrs},
			},
		},
	}
}

func (d *externalStoragesDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.client = clientFromDataSource(req, client.CredAdmin, &resp.Diagnostics)
}

func (d *externalStoragesDataSource) Read(ctx context.Context, _ datasource.ReadRequest, resp *datasource.ReadResponse) {
	list, err := d.client.ListExternalStorage(ctx)
	if err != nil {
		apiErrorDiag(&resp.Diagnostics, "Error listing external storage", err)
		return
	}
	objs := make([]attr.Value, 0, len(list))
	for i := range list {
		obj, diags := externalStorageObject(&list[i])
		resp.Diagnostics.Append(diags...)
		objs = append(objs, obj)
	}
	l, diags := types.ListValue(types.ObjectType{AttrTypes: attrTypesExternalStorage}, objs)
	resp.Diagnostics.Append(diags...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &externalStoragesModel{Storages: l})...)
}
