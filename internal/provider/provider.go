// Package provider implements Terraform resources and data sources for Autohand.
package provider

import (
	"context"
	"os"

	"github.com/autohandai/autohand-code-provider/internal/autohand"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/provider/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type autohandProvider struct{ version string }

// New builds the provider factory used by Terraform's plugin server.
func New(version string) func() provider.Provider {
	return func() provider.Provider { return &autohandProvider{version: version} }
}

func (p *autohandProvider) Metadata(ctx context.Context, req provider.MetadataRequest, resp *provider.MetadataResponse) {
	resp.TypeName = "autohand"
	resp.Version = p.version
}

func (p *autohandProvider) Schema(ctx context.Context, req provider.SchemaRequest, resp *provider.SchemaResponse) {
	resp.Schema = schema.Schema{Description: "Manage account-scoped Autohand resources.", Attributes: map[string]schema.Attribute{
		"account_id": schema.StringAttribute{Optional: true, Description: "Concrete Autohand account ID. Defaults to AUTOHAND_ACCOUNT_ID. Required from configuration or the environment."},
		"api_key":    schema.StringAttribute{Optional: true, Sensitive: true, Description: "Autohand account API key. Defaults to AUTOHAND_API_KEY. Required from configuration or the environment."},
		"endpoint":   schema.StringAttribute{Optional: true, Description: "Autohand API origin. Defaults to https://api.autohand.ai. Use HTTP only for loopback testing."},
	}}
}

func (p *autohandProvider) Configure(ctx context.Context, req provider.ConfigureRequest, resp *provider.ConfigureResponse) {
	var cfg struct {
		AccountID types.String `tfsdk:"account_id"`
		APIKey    types.String `tfsdk:"api_key"`
		Endpoint  types.String `tfsdk:"endpoint"`
	}
	resp.Diagnostics.Append(req.Config.Get(ctx, &cfg)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if cfg.AccountID.IsUnknown() || cfg.APIKey.IsUnknown() || cfg.Endpoint.IsUnknown() {
		resp.Diagnostics.AddError("Unknown provider configuration", "The account ID, API key, and endpoint must be known to plan Autohand operations.")
		return
	}
	endpoint := "https://api.autohand.ai"
	if !cfg.Endpoint.IsNull() {
		endpoint = cfg.Endpoint.ValueString()
	}
	key := os.Getenv("AUTOHAND_API_KEY")
	if !cfg.APIKey.IsNull() {
		key = cfg.APIKey.ValueString()
	}
	account := os.Getenv("AUTOHAND_ACCOUNT_ID")
	if !cfg.AccountID.IsNull() {
		account = cfg.AccountID.ValueString()
	}
	c, err := autohand.NewClient(endpoint, key, account)
	if err == nil {
		err = c.VerifyAccount(ctx)
	}
	if err != nil {
		resp.Diagnostics.AddError("Cannot configure Autohand", err.Error())
		return
	}
	resp.DataSourceData = c
	resp.ResourceData = c
}

func (p *autohandProvider) Resources(context.Context) []func() resource.Resource {
	return []func() resource.Resource{
		newSkillResource, newSettingsProfileResource, newConnectorResource,
		newAccountDetailsResource, newTeamSettingsResource, newSandboxPolicyResource,
		newSandboxMemberPolicyResource,
	}
}

func (p *autohandProvider) DataSources(context.Context) []func() datasource.DataSource {
	return []func() datasource.DataSource{
		newRegistrySkillDataSource, newSettingsCatalogDataSource, newSandboxPolicyDataSource,
		newConnectorsDataSource, newSettingsSnapshotDataSource, newSettingsProfilesDataSource,
	}
}

func configureClient(data any, dest **autohand.Client, diags *diag.Diagnostics) {
	if data == nil {
		return
	}
	client, ok := data.(*autohand.Client)
	if !ok {
		diags.AddError("Invalid provider client", "Terraform supplied an incompatible Autohand client.")
		return
	}
	*dest = client
}
