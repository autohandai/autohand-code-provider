package provider

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/autohandai/autohand-code-provider/internal/autohand"
	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	ds "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// The policy endpoint distinguishes an explicit JSON null from a missing field.
// Treat a malformed or truncated envelope as a read failure.
type nullableField[T any] struct {
	value   *T
	present bool
}

func (n *nullableField[T]) UnmarshalJSON(data []byte) error {
	n.present = true
	return json.Unmarshal(data, &n.value)
}

type sandboxPolicyReply struct {
	AccountID  string                `json:"accountId"`
	Plan       nullableField[string] `json:"plan"`
	Eligible   *bool                 `json:"eligible"`
	CanManage  *bool                 `json:"canManage"`
	Enabled    *bool                 `json:"enabled"`
	PlanCap    *int64                `json:"planConcurrentLimit"`
	Cap        *int64                `json:"concurrentLimit"`
	DefaultCap nullableField[int64]  `json:"memberConcurrentLimit"`
	MaxMinutes *int64                `json:"maxSessionMinutes"`
	Members    []struct {
		UserID  string               `json:"userId"`
		Enabled *bool                `json:"enabled"`
		Cap     nullableField[int64] `json:"concurrentLimit"`
	} `json:"members"`
}

func sandboxPath(c *autohand.Client) string { return accountPath(c) + "/sandboxes/policy" }
func loadSandboxPolicy(ctx context.Context, c *autohand.Client) (sandboxPolicyReply, error) {
	var out struct{ Policy sandboxPolicyReply }
	if err := c.Do(ctx, http.MethodGet, sandboxPath(c), nil, &out); err != nil {
		return sandboxPolicyReply{}, err
	}
	p := out.Policy
	if p.AccountID != c.AccountID || !p.Plan.present || p.Eligible == nil || p.CanManage == nil || p.Enabled == nil || p.PlanCap == nil || p.Cap == nil || !p.DefaultCap.present || p.MaxMinutes == nil || p.Members == nil {
		return p, errors.New("Autohand returned an incomplete or differently scoped sandbox policy")
	}
	if *p.PlanCap < 0 || *p.Cap < 0 || *p.Cap > *p.PlanCap || *p.MaxMinutes < 1 || (p.DefaultCap.value != nil && (*p.DefaultCap.value < 0 || *p.DefaultCap.value > *p.Cap)) {
		return p, errors.New("Autohand returned inconsistent sandbox limits")
	}
	seen := map[string]bool{}
	for _, m := range p.Members {
		if m.UserID == "" || seen[m.UserID] || m.Enabled == nil || !m.Cap.present || (m.Cap.value != nil && (*m.Cap.value < 0 || *m.Cap.value > *p.Cap)) {
			return p, errors.New("Autohand returned an incomplete or inconsistent member roster")
		}
		seen[m.UserID] = true
	}
	return p, nil
}
func optionalSandboxCap(description string) schema.Int64Attribute {
	return schema.Int64Attribute{Optional: true, Description: description, Validators: []validator.Int64{int64validator.Between(1, 10)}}
}

type sandboxAccountPolicy struct {
	ID         types.String `tfsdk:"account_id"`
	Enabled    types.Bool   `tfsdk:"enabled"`
	Cap        types.Int64  `tfsdk:"concurrent_limit"`
	DefaultCap types.Int64  `tfsdk:"member_concurrent_limit"`
}

func newSandboxPolicyResource() resource.Resource {
	return &accountConfiguration[sandboxAccountPolicy]{name: "_sandbox_policy", schema: schema.Schema{Description: "Manage cloud sandbox admission and concurrency for the selected account. Removing this resource preserves its policy.", Attributes: map[string]schema.Attribute{
		"account_id":              boundAccountID(),
		"enabled":                 schema.BoolAttribute{Required: true, Description: "Allow cloud sandboxes when permitted by the account's plan."},
		"concurrent_limit":        optionalSandboxCap("Account concurrency cap. Omit to inherit the plan allowance."),
		"member_concurrent_limit": optionalSandboxCap("Default concurrent sandboxes per member (team accounts only). Omit to clear the default."),
	}}, bind: func(s *sandboxAccountPolicy, id string) { s.ID = types.StringValue(id) }, read: readSandboxAccountPolicy, patch: patchSandboxAccountPolicy}
}

func readSandboxAccountPolicy(ctx context.Context, c *autohand.Client, prior sandboxAccountPolicy) (sandboxAccountPolicy, error) {
	p, err := loadSandboxPolicy(ctx, c)
	if err != nil {
		return sandboxAccountPolicy{}, err
	}
	cap := types.Int64PointerValue(p.Cap)
	// The API returns the plan cap for an inherited account limit. Keep the
	// state's inheritance intent while the effective value still matches it.
	if (prior.Cap.IsNull() || prior.Cap.IsUnknown()) && *p.Cap == *p.PlanCap {
		cap = types.Int64Null()
	}
	return sandboxAccountPolicy{types.StringValue(p.AccountID), types.BoolPointerValue(p.Enabled), cap, types.Int64PointerValue(p.DefaultCap.value)}, nil
}
func patchSandboxAccountPolicy(ctx context.Context, c *autohand.Client, old, target sandboxAccountPolicy) error {
	if !target.DefaultCap.IsNull() && !target.Cap.IsNull() && target.DefaultCap.ValueInt64() > target.Cap.ValueInt64() {
		return errors.New("the per-member default must not exceed the configured account limit")
	}
	body := map[string]any{"enabled": target.Enabled.ValueBool(), "concurrentLimit": target.Cap.ValueInt64Pointer()}
	// Personal accounts reject any write to memberConcurrentLimit, including null.
	if !target.DefaultCap.IsNull() || !old.DefaultCap.IsNull() {
		body["memberConcurrentLimit"] = target.DefaultCap.ValueInt64Pointer()
	}
	return c.Do(ctx, http.MethodPatch, sandboxPath(c), body, nil)
}

type sandboxMemberPolicy struct {
	ID      types.String `tfsdk:"account_id"`
	UserID  types.String `tfsdk:"user_id"`
	Enabled types.Bool   `tfsdk:"enabled"`
	Cap     types.Int64  `tfsdk:"concurrent_limit"`
}

func newSandboxMemberPolicyResource() resource.Resource {
	return &accountConfiguration[sandboxMemberPolicy]{name: "_sandbox_member_policy", memberScoped: true, schema: schema.Schema{Description: "Manage the sandbox override for one active team member. The membership and its override survive Terraform destroy.", Attributes: map[string]schema.Attribute{
		"account_id":       boundAccountID(),
		"user_id":          schema.StringAttribute{Required: true, Description: "User ID of an active team member.", Validators: []validator.String{stringvalidator.LengthBetween(1, 128)}, PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()}},
		"enabled":          schema.BoolAttribute{Required: true, Description: "Allow cloud sandboxes for this member, subject to account policy."},
		"concurrent_limit": optionalSandboxCap("Explicit member limit, capped by the account limit. Omit to inherit the member default."),
	}}, bind: func(s *sandboxMemberPolicy, id string) { s.ID = types.StringValue(id) }, read: readSandboxMemberPolicy, patch: patchSandboxMemberPolicy}
}

func readSandboxMemberPolicy(ctx context.Context, c *autohand.Client, prior sandboxMemberPolicy) (sandboxMemberPolicy, error) {
	p, err := loadSandboxPolicy(ctx, c)
	if err != nil {
		return sandboxMemberPolicy{}, err
	}
	if !*p.CanManage {
		return sandboxMemberPolicy{}, errors.New("full sandbox management permission is required to read the complete team roster")
	}
	for _, m := range p.Members {
		if m.UserID == prior.UserID.ValueString() {
			return sandboxMemberPolicy{types.StringValue(c.AccountID), prior.UserID, types.BoolPointerValue(m.Enabled), types.Int64PointerValue(m.Cap.value)}, nil
		}
	}
	return sandboxMemberPolicy{}, errInactiveSandboxMember
}

func patchSandboxMemberPolicy(ctx context.Context, c *autohand.Client, _, target sandboxMemberPolicy) error {
	// The API returns a member override clipped to the current account cap.
	// Avoid writing a hidden value which Terraform cannot confirm after apply.
	if !target.Cap.IsNull() {
		policy, err := loadSandboxPolicy(ctx, c)
		if err != nil {
			return err
		}
		if target.Cap.ValueInt64() > *policy.Cap {
			return errors.New("the member override must not exceed the current account cap")
		}
	}
	member := map[string]any{"userId": target.UserID.ValueString(), "enabled": target.Enabled.ValueBool(), "concurrentLimit": target.Cap.ValueInt64Pointer()}
	return c.Do(ctx, http.MethodPatch, sandboxPath(c), map[string]any{"members": []any{member}}, nil)
}

type sandboxPolicyDataSource struct{ client *autohand.Client }

func newSandboxPolicyDataSource() datasource.DataSource { return &sandboxPolicyDataSource{} }
func (*sandboxPolicyDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_sandbox_policy"
}
func (d *sandboxPolicyDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	configureClient(req.ProviderData, &d.client, &resp.Diagnostics)
}
func (*sandboxPolicyDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = ds.Schema{Description: "Read account sandbox policy and current entitlement. The API returns configured limits capped to the plan.", Attributes: map[string]ds.Attribute{
		"account_id":              ds.StringAttribute{Computed: true, Description: "Selected account ID."},
		"plan":                    ds.StringAttribute{Computed: true, Description: "Sandbox entitlement tier, or null for unsupported plans."},
		"eligible":                ds.BoolAttribute{Computed: true, Description: "Whether current entitlement and account status permit cloud sandboxes."},
		"can_manage":              ds.BoolAttribute{Computed: true, Description: "Whether the authenticated user can edit the sandbox policy."},
		"enabled":                 ds.BoolAttribute{Computed: true, Description: "Configured account-wide sandbox switch."},
		"plan_concurrent_limit":   ds.Int64Attribute{Computed: true, Description: "Maximum concurrent sessions allowed by the current plan."},
		"concurrent_limit":        ds.Int64Attribute{Computed: true, Description: "Configured concurrency ceiling capped to the plan allowance."},
		"member_concurrent_limit": ds.Int64Attribute{Computed: true, Description: "Default member cap, or null when unset."},
		"max_session_minutes":     ds.Int64Attribute{Computed: true, Description: "Maximum duration of a sandbox session."},
	}}
}
func (d *sandboxPolicyDataSource) Read(ctx context.Context, _ datasource.ReadRequest, resp *datasource.ReadResponse) {
	p, err := loadSandboxPolicy(ctx, d.client)
	if err != nil {
		resp.Diagnostics.AddError("Cannot read sandbox policy", err.Error())
		return
	}
	state := struct {
		ID         types.String `tfsdk:"account_id"`
		Plan       types.String `tfsdk:"plan"`
		Eligible   types.Bool   `tfsdk:"eligible"`
		CanManage  types.Bool   `tfsdk:"can_manage"`
		Enabled    types.Bool   `tfsdk:"enabled"`
		PlanCap    types.Int64  `tfsdk:"plan_concurrent_limit"`
		Cap        types.Int64  `tfsdk:"concurrent_limit"`
		DefaultCap types.Int64  `tfsdk:"member_concurrent_limit"`
		MaxMinutes types.Int64  `tfsdk:"max_session_minutes"`
	}{types.StringValue(p.AccountID), types.StringPointerValue(p.Plan.value), types.BoolPointerValue(p.Eligible), types.BoolPointerValue(p.CanManage), types.BoolPointerValue(p.Enabled), types.Int64PointerValue(p.PlanCap), types.Int64PointerValue(p.Cap), types.Int64PointerValue(p.DefaultCap.value), types.Int64PointerValue(p.MaxMinutes)}
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}
