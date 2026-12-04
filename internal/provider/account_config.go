package provider

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"

	"github.com/autohandai/autohand-code-provider/internal/autohand"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var errInactiveSandboxMember = errors.New("the user does not appear in the active sandbox member roster")

// Account configuration belongs to an existing account. Create adopts its settings;
// destroying the Terraform resource only relinquishes ownership. No account, user,
// or access policy should be removed implicitly with a configuration file.
type accountConfiguration[T comparable] struct {
	client       *autohand.Client
	name         string
	schema       schema.Schema
	memberScoped bool
	bind         func(*T, string)
	read         func(context.Context, *autohand.Client, T) (T, error)
	patch        func(context.Context, *autohand.Client, T, T) error
}

func (r *accountConfiguration[T]) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + r.name
}
func (r *accountConfiguration[T]) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = r.schema
}
func (r *accountConfiguration[T]) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	configureClient(req.ProviderData, &r.client, &resp.Diagnostics)
}

func boundAccountID() schema.StringAttribute {
	return schema.StringAttribute{Computed: true, Description: "Concrete account ID selected in the provider configuration.", PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()}}
}

func (r *accountConfiguration[T]) checkScope(ctx context.Context, state tfsdk.State, diags *diag.Diagnostics) bool {
	var id types.String
	diags.Append(state.GetAttribute(ctx, path.Root("account_id"), &id)...)
	if !diags.HasError() && id.ValueString() != r.client.AccountID {
		diags.AddError("Account configuration belongs to another account", "Select the account that owns this state or import the configuration into a separate resource.")
	}
	return !diags.HasError()
}

func (r *accountConfiguration[T]) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	if !r.checkScope(ctx, req.State, &resp.Diagnostics) {
		return
	}
	var previous T
	resp.Diagnostics.Append(req.State.Get(ctx, &previous)...)
	if resp.Diagnostics.HasError() {
		return
	}
	value, err := r.read(ctx, r.client, previous)
	if errors.Is(err, errInactiveSandboxMember) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Cannot read account configuration", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &value)...)
}

func (r *accountConfiguration[T]) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	r.apply(ctx, req.Plan, nil, &resp.State, &resp.Diagnostics)
}
func (r *accountConfiguration[T]) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	if !r.checkScope(ctx, req.State, &resp.Diagnostics) {
		return
	}
	var previous T
	resp.Diagnostics.Append(req.State.Get(ctx, &previous)...)
	if !resp.Diagnostics.HasError() {
		r.apply(ctx, req.Plan, &previous, &resp.State, &resp.Diagnostics)
	}
}
func (r *accountConfiguration[T]) apply(ctx context.Context, plan tfsdk.Plan, previous *T, state *tfsdk.State, diags *diag.Diagnostics) {
	var desired T
	diags.Append(plan.Get(ctx, &desired)...)
	if diags.HasError() {
		return
	}
	r.bind(&desired, r.client.AccountID)
	reference := desired
	if previous != nil {
		reference = *previous
	}
	remote, err := r.read(ctx, r.client, reference)
	if err != nil {
		diags.AddError("Cannot inspect account configuration", err.Error())
		return
	}
	if previous != nil && remote != *previous {
		diags.AddError("Configuration changed since planning", "Review a new plan before changing these account settings.")
		return
	}
	// Even equivalent effective values can represent different sandbox inheritance
	// rules. First adoption explicitly writes the requested policy.
	if previous == nil || remote != desired {
		if err := r.patch(ctx, r.client, remote, desired); err != nil {
			diags.AddError("Cannot update account configuration", err.Error())
			return
		}
		remote, err = r.read(ctx, r.client, desired)
		if err != nil {
			diags.AddError("Cannot confirm updated account configuration", err.Error())
			return
		}
	}
	if remote != desired {
		diags.AddError("Account configuration differs after writing", "Refresh the plan. An account limit, a permission change, or another writer may have affected the result.")
		return
	}
	diags.Append(state.Set(ctx, &remote)...)
}
func (r *accountConfiguration[T]) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	r.checkScope(ctx, req.State, &resp.Diagnostics)
}
func (r *accountConfiguration[T]) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	parts := strings.Split(req.ID, "/")
	if (r.memberScoped && (len(parts) != 2 || len(parts[1]) == 0 || len(parts[1]) > 128)) || (!r.memberScoped && len(parts) != 1) || parts[0] != r.client.AccountID {
		msg := "Import with the configured ACCOUNT_ID."
		if r.memberScoped {
			msg = "Import with the configured ACCOUNT_ID/USER_ID."
		}
		resp.Diagnostics.AddError("Invalid account configuration import", msg)
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("account_id"), parts[0])...)
	if r.memberScoped {
		resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("user_id"), parts[1])...)
	}
}
func accountPath(c *autohand.Client) string { return "/v1/accounts/" + url.PathEscape(c.AccountID) }

type accountDetails struct {
	AccountID types.String `tfsdk:"account_id"`
	Name      types.String `tfsdk:"name"`
	Slug      types.String `tfsdk:"slug"`
}

func newAccountDetailsResource() resource.Resource {
	return &accountConfiguration[accountDetails]{name: "_account_details", schema: schema.Schema{Description: "Manage the selected account's display name and optional slug in place. Destroy relinquishes management.", Attributes: map[string]schema.Attribute{
		"account_id": boundAccountID(),
		"name":       schema.StringAttribute{Required: true, Description: "Account display name (1–120 characters).", Validators: []validator.String{stringvalidator.LengthBetween(1, 120)}},
		"slug":       schema.StringAttribute{Optional: true, Description: "Lowercase account slug. Omitting the slug clears it.", Validators: []validator.String{stringvalidator.RegexMatches(regexp.MustCompile(`^[a-z0-9][a-z0-9-]{1,58}[a-z0-9]$`), "use 3–60 lowercase letters, digits and internal hyphens")}},
	}}, bind: func(s *accountDetails, id string) { s.AccountID = types.StringValue(id) }, read: readAccountDetails,
		patch: func(ctx context.Context, c *autohand.Client, _, target accountDetails) error {
			return c.Do(ctx, http.MethodPatch, accountPath(c), map[string]any{"name": target.Name.ValueString(), "slug": target.Slug.ValueStringPointer()}, nil)
		}}
}
func readAccountDetails(ctx context.Context, c *autohand.Client, _ accountDetails) (accountDetails, error) {
	var data struct {
		Active   string `json:"activeAccountId"`
		Accounts []struct {
			Account struct {
				ID, Name string
				Slug     json.RawMessage
			}
		}
	}
	if err := c.Do(ctx, http.MethodGet, "/v1/accounts", nil, &data); err != nil {
		return accountDetails{}, err
	}
	if data.Active != c.AccountID {
		return accountDetails{}, errors.New("Autohand returned a different active account")
	}
	for _, entry := range data.Accounts {
		a := entry.Account
		if a.ID != c.AccountID {
			continue
		}
		var slug *string
		if a.Name == "" || json.Unmarshal(a.Slug, &slug) != nil {
			return accountDetails{}, errors.New("Autohand returned incomplete account details")
		}
		return accountDetails{types.StringValue(a.ID), types.StringValue(a.Name), types.StringPointerValue(slug)}, nil
	}
	return accountDetails{}, fmt.Errorf("the selected account is missing from the scoped account listing")
}

type teamSettings struct {
	AccountID types.String `tfsdk:"account_id"`
	Allowed   types.Bool   `tfsdk:"public_profiles_allowed"`
}

func newTeamSettingsResource() resource.Resource {
	return &accountConfiguration[teamSettings]{name: "_team_settings", schema: schema.Schema{Description: "Manage the team's public-profile policy. Writing requires the team owner with full access. Destroy leaves the current policy in place.", Attributes: map[string]schema.Attribute{
		"account_id": boundAccountID(), "public_profiles_allowed": schema.BoolAttribute{Required: true, Description: "Allow team members to make their profiles public."},
	}}, bind: func(s *teamSettings, id string) { s.AccountID = types.StringValue(id) }, read: func(ctx context.Context, c *autohand.Client, _ teamSettings) (teamSettings, error) {
		var reply struct {
			Settings struct {
				Allowed *bool `json:"publicProfilesAllowed"`
			}
		}
		err := c.Do(ctx, http.MethodGet, accountPath(c)+"/settings", nil, &reply)
		if err == nil && reply.Settings.Allowed == nil {
			err = errors.New("Autohand returned incomplete team settings")
		}
		return teamSettings{types.StringValue(c.AccountID), types.BoolPointerValue(reply.Settings.Allowed)}, err
	}, patch: func(ctx context.Context, c *autohand.Client, _, target teamSettings) error {
		return c.Do(ctx, http.MethodPatch, accountPath(c)+"/settings", map[string]bool{"publicProfilesAllowed": target.Allowed.ValueBool()}, nil)
	}}
}
