package provider

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/autohandai/autohand-code-provider/internal/autohand"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func codingUserID(ctx context.Context, client *autohand.Client) (string, error) {
	var identity struct {
		Profile struct {
			ID string `json:"id"`
		} `json:"profile"`
	}
	if err := client.Do(ctx, http.MethodGet, "/v1/profile", nil, &identity); err != nil {
		return "", err
	}
	if !profileIDPart.MatchString(identity.Profile.ID) {
		return "", errors.New("Autohand omitted the signed-in user ID")
	}
	return identity.Profile.ID, nil
}

type settingsSnapshotDataSource struct{ client *autohand.Client }

func newSettingsSnapshotDataSource() datasource.DataSource { return &settingsSnapshotDataSource{} }
func (*settingsSnapshotDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_coding_agent_settings_snapshot"
}
func (d *settingsSnapshotDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	configureClient(req.ProviderData, &d.client, &resp.Diagnostics)
}
func (*settingsSnapshotDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{Description: "Read the latest CLI settings snapshot reported for the signed-in user and pinned account.", Attributes: map[string]schema.Attribute{
		"account_id": schema.StringAttribute{Computed: true}, "user_id": schema.StringAttribute{Computed: true}, "present": schema.BoolAttribute{Computed: true, Description: "True when a Code client has reported a snapshot."},
		"device_id": schema.StringAttribute{Computed: true}, "schema_version": schema.Int64Attribute{Computed: true}, "updated_at": schema.StringAttribute{Computed: true},
		"settings_json": schema.StringAttribute{Computed: true, Sensitive: true, Description: "Snapshot's settings list, encoded as JSON. Stored in Terraform state."},
		"config_json":   schema.StringAttribute{Computed: true, Sensitive: true, Description: "Snapshot's reported configuration object, encoded as JSON. Stored in Terraform state."},
	}}
}
func (d *settingsSnapshotDataSource) Read(ctx context.Context, _ datasource.ReadRequest, resp *datasource.ReadResponse) {
	var state struct {
		Account  string       `tfsdk:"account_id"`
		User     string       `tfsdk:"user_id"`
		Present  bool         `tfsdk:"present"`
		Device   types.String `tfsdk:"device_id"`
		Version  types.Int64  `tfsdk:"schema_version"`
		Updated  types.String `tfsdk:"updated_at"`
		Settings types.String `tfsdk:"settings_json"`
		Config   types.String `tfsdk:"config_json"`
	}
	user, err := codingUserID(ctx, d.client)
	if err != nil {
		resp.Diagnostics.AddError("Cannot resolve snapshot owner", err.Error())
		return
	}
	state.Account = d.client.AccountID
	state.User = user
	var out struct {
		Snapshot json.RawMessage `json:"snapshot"`
	}
	if err := d.client.Do(ctx, http.MethodGet, "/v1/coding-agent/settings-snapshot", nil, &out); err != nil {
		resp.Diagnostics.AddError("Cannot read CLI settings snapshot", err.Error())
		return
	}
	if string(out.Snapshot) != "null" {
		var snapshot struct {
			Device   string          `json:"deviceId"`
			Version  int64           `json:"schemaVersion"`
			Updated  string          `json:"updatedAt"`
			Settings json.RawMessage `json:"settings"`
			Config   json.RawMessage `json:"config"`
		}
		if json.Unmarshal(out.Snapshot, &snapshot) != nil || snapshot.Device == "" || snapshot.Updated == "" || snapshot.Version < 1 || len(snapshot.Settings) == 0 || snapshot.Settings[0] != '[' || len(snapshot.Config) == 0 || snapshot.Config[0] != '{' {
			resp.Diagnostics.AddError("Invalid settings snapshot", "Autohand returned an incomplete snapshot. The data source requires a snapshot object or an explicit null.")
			return
		}
		state.Present = true
		state.Device = types.StringValue(snapshot.Device)
		state.Version = types.Int64Value(snapshot.Version)
		state.Updated = types.StringValue(snapshot.Updated)
		state.Settings = types.StringValue(string(snapshot.Settings))
		state.Config = types.StringValue(string(snapshot.Config))
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, state)...)
}
