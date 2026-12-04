package provider

import (
	"context"
	"fmt"
	"net/http"
	"strings"

	"github.com/autohandai/autohand-code-provider/internal/autohand"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type settingsCatalogDataSource struct{ client *autohand.Client }

func newSettingsCatalogDataSource() datasource.DataSource { return &settingsCatalogDataSource{} }
func (*settingsCatalogDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_coding_agent_settings_catalog"
}
func (d *settingsCatalogDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	configureClient(req.ProviderData, &d.client, &resp.Diagnostics)
}
func (*settingsCatalogDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{Description: "Read the portable CLI settings catalog from the selected Autohand account.", Attributes: map[string]schema.Attribute{
		"entries": schema.MapNestedAttribute{Computed: true, Description: "Catalog keyed by the dotted API setting name.", NestedObject: schema.NestedAttributeObject{Attributes: map[string]schema.Attribute{
			"label":              schema.StringAttribute{Computed: true, Description: "Display label."},
			"description":        schema.StringAttribute{Computed: true, Description: "Meaning of the setting."},
			"category":           schema.StringAttribute{Computed: true, Description: "Display category."},
			"type":               schema.StringAttribute{Computed: true, Description: "API value type: boolean, number, string, or enum."},
			"options":            schema.ListAttribute{Computed: true, ElementType: types.StringType, Description: "Ordered choices for an enum."},
			"option_labels":      schema.MapAttribute{Computed: true, ElementType: types.StringType, Description: "Display labels for values where available."},
			"allow_custom_value": schema.BoolAttribute{Computed: true, Description: "Whether the enum accepts a custom string."},
			"default_json":       schema.StringAttribute{Computed: true, Description: "Default value encoded as JSON, or null if the catalog has no default. Use jsondecode to preserve its type."},
			"terraform_path":     schema.StringAttribute{Computed: true, Description: "Attribute path in the profile resource for this provider version. Null for catalog additions that require settings_json."},
		}}},
	}}
}

type catalogStateEntry struct {
	Label         string            `tfsdk:"label"`
	Description   string            `tfsdk:"description"`
	Category      string            `tfsdk:"category"`
	Type          string            `tfsdk:"type"`
	Options       []string          `tfsdk:"options"`
	OptionLabels  map[string]string `tfsdk:"option_labels"`
	Custom        bool              `tfsdk:"allow_custom_value"`
	Default       types.String      `tfsdk:"default_json"`
	TerraformPath types.String      `tfsdk:"terraform_path"`
}

func (d *settingsCatalogDataSource) Read(ctx context.Context, _ datasource.ReadRequest, resp *datasource.ReadResponse) {
	var result struct {
		Catalog []settingDefinition `json:"catalog"`
	}
	if err := d.client.Do(ctx, http.MethodGet, settingsProfilesPath, nil, &result); err != nil {
		resp.Diagnostics.AddError("Cannot read Coding Agent settings catalog", err.Error())
		return
	}
	if len(result.Catalog) == 0 {
		resp.Diagnostics.AddError("Invalid catalog", "Autohand returned an empty settings catalog.")
		return
	}
	entries := make(map[string]catalogStateEntry, len(result.Catalog))
	for _, e := range result.Catalog {
		if _, dup := entries[e.Key]; dup || e.Key == "" || e.Label == "" || e.Type == "" || e.Category == "" || e.Description == "" {
			resp.Diagnostics.AddError("Invalid catalog", "Autohand returned a duplicate or incomplete catalog entry.")
			return
		}
		state := catalogStateEntry{Label: e.Label, Description: e.Description, Category: e.Category, Type: e.Type, Custom: e.Custom, Options: e.Options, OptionLabels: e.OptionLabels}
		if state.Options == nil {
			state.Options = []string{}
		}
		if state.OptionLabels == nil {
			state.OptionLabels = map[string]string{}
		}
		if len(e.Default) > 0 {
			state.Default = types.StringValue(string(e.Default))
		}
		group, field, ok := strings.Cut(e.Key, ".")
		if ok {
			group, field = hclName(group), hclName(field)
			if def, found := profileSections[group][field]; found && def.Key == e.Key && def.Type == e.Type {
				state.TerraformPath = types.StringValue(fmt.Sprintf("settings.%s.%s", group, field))
			}
		}
		entries[e.Key] = state
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("entries"), entries)...)
}
