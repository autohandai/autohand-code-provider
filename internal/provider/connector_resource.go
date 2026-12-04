package provider

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"

	"github.com/autohandai/autohand-code-provider/internal/autohand"
	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/listdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

const retargetAdvice = "Clear credentials and apply at the original destination first. Retarget without credential_env or credential_version. Attach new credentials in a subsequent apply."

type connectorResource struct{ client *autohand.Client }
type connectorState struct {
	ID                types.String `tfsdk:"id"`
	AccountID         types.String `tfsdk:"account_id"`
	Name              types.String `tfsdk:"name"`
	Transport         types.String `tfsdk:"transport"`
	URL               types.String `tfsdk:"url"`
	Command           types.String `tfsdk:"command"`
	Args              types.List   `tfsdk:"args"`
	Enabled           types.Bool   `tfsdk:"enabled"`
	HasCredentials    types.Bool   `tfsdk:"has_credentials"`
	Revision          types.Int64  `tfsdk:"revision"`
	CredentialEnv     types.String `tfsdk:"credential_env"`
	CredentialVersion types.Int64  `tfsdk:"credential_version"`
	ClearCredentials  types.Bool   `tfsdk:"clear_credentials"`
}

func newConnectorResource() resource.Resource { return &connectorResource{} }
func (*connectorResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_coding_agent_connector"
}
func (r *connectorResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	configureClient(req.ProviderData, &r.client, &resp.Diagnostics)
}
func (*connectorResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	stable := []planmodifier.String{stringplanmodifier.UseStateForUnknown()}
	resp.Schema = schema.Schema{Description: "An account-wide Coding Agent MCP connector. Public configuration is synchronized to Code clients.", Attributes: map[string]schema.Attribute{
		"id":                 schema.StringAttribute{Computed: true, PlanModifiers: stable, Description: "Server-generated connector ID."},
		"account_id":         schema.StringAttribute{Computed: true, PlanModifiers: stable, Description: "Owning Autohand account."},
		"name":               schema.StringAttribute{Required: true, Description: "Connector name, unique in the account ignoring case."},
		"transport":          schema.StringAttribute{Required: true, Validators: []validator.String{stringvalidator.OneOf("http", "stdio")}, Description: "Connector transport: http or stdio."},
		"url":                schema.StringAttribute{Optional: true, Description: "HTTP connector endpoint, HTTPS or loopback HTTP. Public metadata. Keep credentials out of the URL."},
		"command":            schema.StringAttribute{Optional: true, Description: "Executable for a stdio connector. Code devices execute this command when using the connector."},
		"args":               schema.ListAttribute{Optional: true, Computed: true, ElementType: types.StringType, Default: listdefault.StaticValue(types.ListValueMust(types.StringType, []attr.Value{})), Description: "Ordered, publicly readable arguments for a stdio connector. Defaults to an empty list."},
		"enabled":            schema.BoolAttribute{Optional: true, Computed: true, Default: booldefault.StaticBool(true), Description: "Whether Code clients should enable the connector."},
		"has_credentials":    schema.BoolAttribute{Computed: true, Description: "Whether Autohand has stored any credentials. Secret contents are never returned."},
		"revision":           schema.Int64Attribute{Computed: true, Description: "Last account connector revision that changed this connector."},
		"credential_env":     schema.StringAttribute{Optional: true, Validators: []validator.String{stringvalidator.RegexMatches(connectorEnvName, "supply an environment variable name")}, Description: "Name of an environment variable holding a JSON object of HTTP headers or stdio environment values. Only its name is stored in state. Supply credential_version as well."},
		"credential_version": schema.Int64Attribute{Optional: true, Validators: []validator.Int64{int64validator.AtLeast(1)}, Description: "Change this positive integer to apply the named credential map. The service merges supplied keys."},
		"clear_credentials":  schema.BoolAttribute{Optional: true, Computed: true, Default: booldefault.StaticBool(false), Description: "Remove all stored credential keys. Omit credential_env and credential_version when true."},
	}}
}
func (*connectorResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var m connectorState
	resp.Diagnostics.Append(req.Config.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	validateConnectorText(m.Name, "name", 80, &resp.Diagnostics)
	validateConnectorText(m.Command, "command", 512, &resp.Diagnostics)
	if !m.URL.IsUnknown() && !m.URL.IsNull() && (!connectorURL(m.URL.ValueString()) || connectorTextSize(m.URL.ValueString()) > 2048) {
		resp.Diagnostics.AddAttributeError(path.Root("url"), "Invalid connector URL", "Use HTTPS without embedded user credentials, or HTTP on localhost, 127.0.0.1, or ::1. The URL limit is 2,048 UTF-16 code units.")
	}
	if !m.Args.IsNull() && !m.Args.IsUnknown() {
		if len(m.Args.Elements()) > 64 {
			resp.Diagnostics.AddAttributeError(path.Root("args"), "Too many arguments", "Use at most 64 stdio arguments.")
		}
		for _, item := range m.Args.Elements() {
			if item.IsUnknown() {
				continue
			}
			v, ok := item.(types.String)
			if !ok || v.IsNull() || connectorTextSize(v.ValueString()) > 2048 {
				resp.Diagnostics.AddAttributeError(path.Root("args"), "Invalid stdio argument", "Use string arguments of at most 2,048 UTF-16 code units.")
				break
			}
		}
	}
	if !m.Transport.IsUnknown() && !m.URL.IsUnknown() && !m.Command.IsUnknown() && !m.Args.IsUnknown() {
		switch m.Transport.ValueString() {
		case "http":
			if m.URL.IsNull() || !m.Command.IsNull() || len(m.Args.Elements()) > 0 {
				resp.Diagnostics.AddError("Invalid HTTP connector", "Set url and omit command and args.")
			}
		case "stdio":
			if m.Command.IsNull() || !m.URL.IsNull() {
				resp.Diagnostics.AddError("Invalid stdio connector", "Set command with optional args and omit url.")
			}
		}
	}
	if !m.CredentialEnv.IsUnknown() && !m.CredentialVersion.IsUnknown() && m.CredentialEnv.IsNull() != m.CredentialVersion.IsNull() {
		resp.Diagnostics.AddError("Incomplete credential configuration", "Set credential_env and credential_version together.")
	}
	if m.ClearCredentials.ValueBool() && !m.CredentialEnv.IsUnknown() && !m.CredentialEnv.IsNull() {
		resp.Diagnostics.AddError("Conflicting credential settings", "Remove credential_env and credential_version when clearing all credentials.")
	}
}

func validateConnectorText(v types.String, name string, max int, d *diag.Diagnostics) {
	if v.IsNull() || v.IsUnknown() {
		return
	}
	s := v.ValueString()
	if s == "" || s != strings.TrimSpace(s) || connectorTextSize(s) > max {
		d.AddAttributeError(path.Root(name), "Invalid connector "+name, "Use nonempty text without surrounding whitespace, within the API length limit.")
	}
}

func connectorArgs(args types.List) ([]string, error) {
	out := make([]string, 0, len(args.Elements()))
	for _, value := range args.Elements() {
		v, ok := value.(types.String)
		if !ok || v.IsUnknown() || v.IsNull() {
			return nil, errors.New("connector arguments must be known strings")
		}
		out = append(out, v.ValueString())
	}
	return out, nil
}

func changedDestination(live connectorPublic, plan connectorState, args []string) bool {
	return live.Transport != plan.Transport.ValueString() || types.StringPointerValue(live.URL) != plan.URL || types.StringPointerValue(live.Command) != plan.Command || !slices.Equal(live.Args, args)
}

func (m *connectorState) refresh(ctx context.Context, live connectorPublic, account string, d *diag.Diagnostics) {
	m.ID = types.StringValue(live.ID)
	m.AccountID = types.StringValue(account)
	m.Name = types.StringValue(live.Name)
	m.Transport = types.StringValue(live.Transport)
	m.URL = types.StringPointerValue(live.URL)
	m.Command = types.StringPointerValue(live.Command)
	args := live.Args
	if args == nil {
		args = []string{}
	}
	list, ds := types.ListValueFrom(ctx, types.StringType, args)
	d.Append(ds...)
	m.Args = list
	m.Enabled = types.BoolPointerValue(live.Enabled)
	m.HasCredentials = types.BoolPointerValue(live.HasCredentials)
	m.Revision = types.Int64PointerValue(live.Revision)
	if m.ClearCredentials.IsNull() {
		m.ClearCredentials = types.BoolValue(false)
	}
}

func (r *connectorResource) lookup(ctx context.Context, state connectorState) (*connectorPublic, error) {
	if state.AccountID.ValueString() != r.client.AccountID {
		return nil, errors.New("the stored connector account differs from the provider account")
	}
	inventory, err := readConnectorInventory(ctx, r.client)
	if err != nil {
		return nil, err
	}
	for i := range inventory.Connectors {
		if inventory.Connectors[i].ID == state.ID.ValueString() {
			return &inventory.Connectors[i], nil
		}
	}
	return nil, nil
}

func (r *connectorResource) save(ctx context.Context, plan *connectorState, prior *connectorState, live *connectorPublic, d *diag.Diagnostics) {
	args, err := connectorArgs(plan.Args)
	if err != nil {
		d.AddError("Cannot configure connector", err.Error())
		return
	}
	method, endpoint := http.MethodPost, connectorPath
	supplied := !plan.CredentialEnv.IsNull()
	sendKeys := supplied
	clear := plan.ClearCredentials.ValueBool()
	if live != nil {
		method = http.MethodPatch
		endpoint += "/" + live.ID
		retarget := changedDestination(*live, *plan, args)
		if retarget && (*live.HasCredentials || supplied) {
			d.AddError("Cannot retarget connector credentials", retargetAdvice)
			return
		}
		// Clear in the same PATCH as every retarget so even credentials added since
		// preflight cannot be carried over to the new command or URL by that PATCH.
		clear = clear || retarget
		sendKeys = supplied && (!*live.HasCredentials || prior.CredentialVersion != plan.CredentialVersion || prior.CredentialEnv != plan.CredentialEnv)
	}
	input := map[string]any{"name": plan.Name.ValueString(), "enabled": plan.Enabled.ValueBool(), "transport": plan.Transport.ValueString()}
	credField := "headers"
	if plan.Transport.ValueString() == "http" {
		input["url"] = plan.URL.ValueString()
	} else {
		input["command"] = plan.Command.ValueString()
		input["args"] = args
		credField = "env"
	}
	if clear && live != nil {
		input["clearCredentials"] = true
	}
	if sendKeys {
		values, err := connectorCredentials(plan.CredentialEnv.ValueString())
		if err != nil {
			d.AddError("Cannot load connector credentials", err.Error())
			return
		}
		input[credField] = values
	}
	var result struct {
		Connector connectorPublic `json:"connector"`
	}
	if err := r.client.Do(ctx, method, endpoint, input, &result); err != nil {
		d.AddError("Cannot save connector", err.Error())
		return
	}
	if err := result.Connector.validate(); err != nil {
		d.AddError("Incomplete connector result", err.Error())
		return
	}
	if live != nil && live.ID != result.Connector.ID {
		d.AddError("Unexpected connector ID", "The service returned a different connector after the update.")
		return
	}
	if clear && *result.Connector.HasCredentials || sendKeys && !*result.Connector.HasCredentials {
		d.AddError("Unexpected connector credential status", "Check the connector's credential status before reapplying.")
		return
	}
	plan.refresh(ctx, result.Connector, r.client.AccountID, d)
}

func (r *connectorResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan connectorState
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	r.save(ctx, &plan, nil, nil, &resp.Diagnostics)
	if !resp.Diagnostics.HasError() {
		resp.Diagnostics.Append(resp.State.Set(ctx, plan)...)
	}
}
func (r *connectorResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state connectorState
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	live, err := r.lookup(ctx, state)
	if err != nil {
		resp.Diagnostics.AddError("Cannot read connector", err.Error())
		return
	}
	if live == nil {
		resp.State.RemoveResource(ctx)
		return
	}
	state.refresh(ctx, *live, r.client.AccountID, &resp.Diagnostics)
	resp.Diagnostics.Append(resp.State.Set(ctx, state)...)
}
func (r *connectorResource) current(ctx context.Context, state connectorState, d *diag.Diagnostics) *connectorPublic {
	live, err := r.lookup(ctx, state)
	if err != nil {
		d.AddError("Cannot verify connector", err.Error())
		return nil
	}
	if live != nil && *live.Revision != state.Revision.ValueInt64() {
		d.AddError("Connector changed", "Another writer changed the connector after refresh. Run a new plan.")
		return nil
	}
	return live
}
func (r *connectorResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state connectorState
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	live := r.current(ctx, state, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	if live == nil {
		resp.Diagnostics.AddError("Connector disappeared", "Run a new plan to review recreation.")
		return
	}
	r.save(ctx, &plan, &state, live, &resp.Diagnostics)
	if !resp.Diagnostics.HasError() {
		resp.Diagnostics.Append(resp.State.Set(ctx, plan)...)
	}
}
func (r *connectorResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state connectorState
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	live := r.current(ctx, state, &resp.Diagnostics)
	if live == nil {
		return
	}
	err := r.client.Do(ctx, http.MethodDelete, connectorPath+"/"+live.ID, nil, nil)
	if autohand.IsStatus(err, http.StatusNotFound) {
		row, check := r.lookup(ctx, state)
		if check != nil {
			err = check
		} else if row == nil {
			return
		}
	}
	if err != nil {
		resp.Diagnostics.AddError("Cannot delete connector", err.Error())
	}
}
func (*connectorResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	parts := strings.Split(req.ID, "/")
	if len(parts) != 2 || !profileIDPart.MatchString(parts[0]) || !profileIDPart.MatchString(parts[1]) {
		resp.Diagnostics.AddError("Invalid connector import ID", "Use account_id/connector_id.")
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("account_id"), parts[0])...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), parts[1])...)
}

func (*connectorResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.Plan.Raw.IsNull() {
		return
	}
	var plan connectorState
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() || plan.ClearCredentials.IsUnknown() || plan.CredentialEnv.IsUnknown() {
		return
	}
	var target types.Bool
	if plan.ClearCredentials.ValueBool() {
		target = types.BoolValue(false)
	} else if !plan.CredentialEnv.IsNull() {
		target = types.BoolValue(true)
	}
	if !target.IsNull() {
		resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, path.Root("has_credentials"), target)...)
	}
	if req.State.Raw.IsNull() {
		return
	}
	var state connectorState
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if !target.IsNull() && !state.HasCredentials.Equal(target) {
		// A missing remote credential may be the only difference. Mark the
		// resulting revision unknown explicitly before Terraform applies it.
		resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, path.Root("revision"), types.Int64Unknown())...)
	}
	if plan.Transport.IsUnknown() || plan.URL.IsUnknown() || plan.Command.IsUnknown() || plan.Args.IsUnknown() {
		return
	}
	args, err := connectorArgs(plan.Args)
	if err != nil {
		return
	} // An element can depend on a resource still being planned.
	priorArgs, err := connectorArgs(state.Args)
	if err != nil {
		return
	}
	actual := connectorPublic{Transport: state.Transport.ValueString(), URL: state.URL.ValueStringPointer(), Command: state.Command.ValueStringPointer(), Args: priorArgs}
	if changedDestination(actual, plan, args) && (state.HasCredentials.ValueBool() || !plan.CredentialEnv.IsNull()) {
		resp.Diagnostics.AddError("Cannot retarget connector credentials", retargetAdvice)
	}
}
