package provider

import (
	"context"
	"net/http"

	"github.com/autohandai/autohand-code-provider/internal/autohand"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type registrySkillDataSource struct{ client *autohand.Client }
type registrySkillModel struct {
	ID           types.String `tfsdk:"id"`
	Name         types.String `tfsdk:"name"`
	Description  types.String `tfsdk:"description"`
	Instructions types.String `tfsdk:"instructions"`
}

func newRegistrySkillDataSource() datasource.DataSource { return &registrySkillDataSource{} }

func (d *registrySkillDataSource) Metadata(ctx context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_registry_skill"
}

func (d *registrySkillDataSource) Configure(ctx context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	configureClient(req.ProviderData, &d.client, &resp.Diagnostics)
}

func (d *registrySkillDataSource) Schema(ctx context.Context, req datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{Description: "Look up an entry in Autohand's Skilled registry through the account API.", Attributes: map[string]schema.Attribute{
		"id":           schema.StringAttribute{Required: true, Description: "Registry skill identifier.", Validators: []validator.String{stringvalidator.RegexMatches(autohand.Identifier, "use a lowercase skill identifier of up to 100 characters")}},
		"name":         schema.StringAttribute{Computed: true, Description: "Installable skill name."},
		"description":  schema.StringAttribute{Computed: true, Description: "Description from the registry."},
		"instructions": schema.StringAttribute{Computed: true, Description: "Registry instructions with front matter removed by the API."},
	}}
}

func (d *registrySkillDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var state registrySkillModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	var result struct {
		Skill struct{ ID, Name, Description, Instructions string }
	}
	err := d.client.Do(ctx, http.MethodGet, autohand.LibraryPath+"/registry/"+state.ID.ValueString(), nil, &result)
	if err != nil {
		resp.Diagnostics.AddError("Cannot read registry skill", err.Error())
		return
	}
	s := result.Skill
	if s.ID != state.ID.ValueString() || s.Name == "" || s.Description == "" || s.Instructions == "" {
		resp.Diagnostics.AddError("Invalid registry skill", "The API returned incomplete data or a different skill identifier.")
		return
	}
	state.Name = types.StringValue(s.Name)
	state.Description = types.StringValue(s.Description)
	state.Instructions = types.StringValue(s.Instructions)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}
