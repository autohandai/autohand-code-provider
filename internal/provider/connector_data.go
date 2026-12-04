package provider

import (
	"context"

	"github.com/autohandai/autohand-code-provider/internal/autohand"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type connectorsDataSource struct{ client *autohand.Client }

func newConnectorsDataSource() datasource.DataSource { return &connectorsDataSource{} }
func (*connectorsDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_coding_agent_connectors"
}
func (d *connectorsDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	configureClient(req.ProviderData, &d.client, &resp.Diagnostics)
}
func (*connectorsDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{Description: "List public Coding Agent connectors in the pinned account, with device synchronization status.", Attributes: map[string]schema.Attribute{
		"account_id": schema.StringAttribute{Computed: true}, "revision": schema.Int64Attribute{Computed: true, Description: "Current connector collection revision."},
		"synced_device_count": schema.Int64Attribute{Computed: true, Description: "Number of devices that have acknowledged any connector revision."},
		"last_applied_at":     schema.StringAttribute{Computed: true, Description: "Last connector application time across devices, or null."},
		"connectors": schema.ListNestedAttribute{Computed: true, NestedObject: schema.NestedAttributeObject{Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{Computed: true}, "name": schema.StringAttribute{Computed: true}, "transport": schema.StringAttribute{Computed: true},
			"url": schema.StringAttribute{Computed: true}, "command": schema.StringAttribute{Computed: true}, "args": schema.ListAttribute{Computed: true, ElementType: types.StringType},
			"enabled": schema.BoolAttribute{Computed: true}, "revision": schema.Int64Attribute{Computed: true}, "has_credentials": schema.BoolAttribute{Computed: true},
		}}},
	}}
}

type connectorSummary struct {
	ID             string       `tfsdk:"id"`
	Name           string       `tfsdk:"name"`
	Transport      string       `tfsdk:"transport"`
	URL            types.String `tfsdk:"url"`
	Command        types.String `tfsdk:"command"`
	Args           []string     `tfsdk:"args"`
	Enabled        bool         `tfsdk:"enabled"`
	Revision       int64        `tfsdk:"revision"`
	HasCredentials bool         `tfsdk:"has_credentials"`
}

func (d *connectorsDataSource) Read(ctx context.Context, _ datasource.ReadRequest, resp *datasource.ReadResponse) {
	out, err := readConnectorInventory(ctx, d.client)
	if err != nil {
		resp.Diagnostics.AddError("Cannot read Coding Agent connectors", err.Error())
		return
	}
	summaries := make([]connectorSummary, 0, len(out.Connectors))
	for _, c := range out.Connectors {
		args := c.Args
		if args == nil {
			args = []string{}
		}
		summaries = append(summaries, connectorSummary{ID: c.ID, Name: c.Name, Transport: c.Transport, URL: types.StringPointerValue(c.URL), Command: types.StringPointerValue(c.Command), Args: args, Enabled: *c.Enabled, Revision: *c.Revision, HasCredentials: *c.HasCredentials})
	}
	state := struct {
		Account       string             `tfsdk:"account_id"`
		Revision      int64              `tfsdk:"revision"`
		DeviceCount   int64              `tfsdk:"synced_device_count"`
		LastAppliedAt types.String       `tfsdk:"last_applied_at"`
		Connectors    []connectorSummary `tfsdk:"connectors"`
	}{d.client.AccountID, *out.Revision, *out.Sync.DeviceCount, types.StringPointerValue(out.Sync.LastAppliedAt), summaries}
	resp.Diagnostics.Append(resp.State.Set(ctx, state)...)
}
