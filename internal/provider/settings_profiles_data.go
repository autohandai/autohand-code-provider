package provider

import (
	"context"
	"net/http"

	"github.com/autohandai/autohand-code-provider/internal/autohand"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
)

type settingsProfilesDataSource struct{ client *autohand.Client }

func newSettingsProfilesDataSource() datasource.DataSource { return &settingsProfilesDataSource{} }
func (*settingsProfilesDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_coding_agent_settings_profiles"
}
func (d *settingsProfilesDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	configureClient(req.ProviderData, &d.client, &resp.Diagnostics)
}
func (*settingsProfilesDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{Description: "List the signed-in user's saved Coding Agent profiles in the configured account.", Attributes: map[string]schema.Attribute{
		"account_id": schema.StringAttribute{Computed: true}, "user_id": schema.StringAttribute{Computed: true}, "limit": schema.Int64Attribute{Computed: true, Description: "Maximum saved profiles in this scope."},
		"profiles": schema.ListNestedAttribute{Computed: true, NestedObject: schema.NestedAttributeObject{Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{Computed: true}, "name": schema.StringAttribute{Computed: true}, "settings_json": schema.StringAttribute{Computed: true}, "is_default": schema.BoolAttribute{Computed: true},
		}}},
	}}
}

type profileSummary struct {
	ID        string `tfsdk:"id"`
	Name      string `tfsdk:"name"`
	Settings  string `tfsdk:"settings_json"`
	IsDefault bool   `tfsdk:"is_default"`
}

func (d *settingsProfilesDataSource) Read(ctx context.Context, _ datasource.ReadRequest, resp *datasource.ReadResponse) {
	user, err := codingUserID(ctx, d.client)
	if err != nil {
		resp.Diagnostics.AddError("Cannot resolve profile owner", err.Error())
		return
	}
	var out struct {
		Limit    int64             `json:"limit"`
		Profiles []settingsProfile `json:"profiles"`
	}
	if err := d.client.Do(ctx, http.MethodGet, settingsProfilesPath, nil, &out); err != nil {
		resp.Diagnostics.AddError("Cannot read settings profiles", err.Error())
		return
	}
	if out.Limit < 1 || out.Profiles == nil {
		resp.Diagnostics.AddError("Incomplete settings profile inventory", "Autohand must return both the profile list and its limit.")
		return
	}
	summaries := make([]profileSummary, 0, len(out.Profiles))
	for _, p := range out.Profiles {
		if err := p.validate(); err != nil {
			resp.Diagnostics.AddError("Invalid settings profile", err.Error())
			return
		}
		summaries = append(summaries, profileSummary{p.ID, p.Name, string(p.Settings), *p.IsDefault})
	}
	state := struct {
		Account  string           `tfsdk:"account_id"`
		User     string           `tfsdk:"user_id"`
		Limit    int64            `tfsdk:"limit"`
		Profiles []profileSummary `tfsdk:"profiles"`
	}{d.client.AccountID, user, out.Limit, summaries}
	resp.Diagnostics.Append(resp.State.Set(ctx, state)...)
}
