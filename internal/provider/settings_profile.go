package provider

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"strings"

	"github.com/autohandai/autohand-code-provider/internal/autohand"
	"github.com/hashicorp/terraform-plugin-framework-jsontypes/jsontypes"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

const settingsProfilesPath = "/v1/coding-agent/settings-profiles"

type settingsProfileResource struct {
	client *autohand.Client
}

type settingsProfileState struct {
	ID        types.String         `tfsdk:"id"`
	AccountID types.String         `tfsdk:"account_id"`
	UserID    types.String         `tfsdk:"user_id"`
	Name      types.String         `tfsdk:"name"`
	Settings  jsontypes.Normalized `tfsdk:"settings_json"`
	IsDefault types.Bool           `tfsdk:"is_default"`
}

func newSettingsProfileResource() resource.Resource { return &settingsProfileResource{} }

func (*settingsProfileResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_coding_agent_settings_profile"
}

func (*settingsProfileResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	stable := []planmodifier.String{stringplanmodifier.UseStateForUnknown()}
	resp.Schema = schema.Schema{
		Description: "A named Coding Agent settings profile for the authenticated user in the configured account.",
		Attributes: map[string]schema.Attribute{
			"id":         schema.StringAttribute{Computed: true, PlanModifiers: stable, Description: "Server-assigned profile ID."},
			"account_id": schema.StringAttribute{Computed: true, PlanModifiers: stable, Description: "Account that owns the profile."},
			"user_id":    schema.StringAttribute{Computed: true, PlanModifiers: stable, Description: "Authenticated user who owns the profile."},
			"name":       schema.StringAttribute{Required: true, Validators: []validator.String{stringvalidator.LengthBetween(1, 80)}, Description: "Profile name, unique for this user and account."},
			"settings_json": schema.StringAttribute{Required: true, CustomType: jsontypes.NormalizedType{},
				Description: "A JSON object of supported, non-secret CLI settings. Use jsonencode to preserve boolean, number, and string values."},
			"is_default": schema.BoolAttribute{Optional: true, Computed: true, Default: booldefault.StaticBool(false),
				Description: "Set this profile as the user's default. Selecting a default clears the previous default in the same account."},
		},
	}
}

func (r *settingsProfileResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	configureClient(req.ProviderData, &r.client, &resp.Diagnostics)
}

func (*settingsProfileResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var cfg settingsProfileState
	resp.Diagnostics.Append(req.Config.Get(ctx, &cfg)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if !cfg.Name.IsNull() && !cfg.Name.IsUnknown() && cfg.Name.ValueString() != strings.TrimSpace(cfg.Name.ValueString()) {
		resp.Diagnostics.AddAttributeError(path.Root("name"), "Invalid profile name", "Remove leading or trailing whitespace from the profile name.")
	}
	if !cfg.Settings.IsNull() && !cfg.Settings.IsUnknown() {
		if _, err := parseProfileSettings(cfg.Settings.ValueString()); err != nil {
			resp.Diagnostics.AddAttributeError(path.Root("settings_json"), "Invalid CLI settings", err.Error())
		}
	}
}

// A successful, empty profile list describes only the credential owner's profiles.
// Check the persisted user before interpreting absence as a remote deletion.
func (r *settingsProfileResource) owner(ctx context.Context, state settingsProfileState) (string, error) {
	if !state.AccountID.IsNull() && !state.AccountID.IsUnknown() && state.AccountID.ValueString() != r.client.AccountID {
		return "", errors.New("the stored profile account differs from the provider account")
	}
	var identity struct {
		Profile struct {
			ID string `json:"id"`
		} `json:"profile"`
	}
	if err := r.client.Do(ctx, http.MethodGet, "/v1/profile", nil, &identity); err != nil {
		return "", err
	}
	if !profileIDPart.MatchString(identity.Profile.ID) {
		return "", errors.New("Autohand returned an invalid user ID")
	}
	if !state.UserID.IsNull() && !state.UserID.IsUnknown() && state.UserID.ValueString() != identity.Profile.ID {
		return "", errors.New("the authenticated user differs from the profile owner; use the original user's API key")
	}
	return identity.Profile.ID, nil
}

func (r *settingsProfileResource) lookup(ctx context.Context, id string) (*settingsProfile, error) {
	var listing struct {
		Profiles *[]settingsProfile `json:"profiles"`
	}
	if err := r.client.Do(ctx, http.MethodGet, settingsProfilesPath, nil, &listing); err != nil {
		return nil, err
	}
	if listing.Profiles == nil {
		return nil, errors.New("Autohand omitted the profiles array")
	}
	var found *settingsProfile
	for i := range *listing.Profiles {
		profile := &(*listing.Profiles)[i]
		if err := profile.validate(); err != nil {
			return nil, err
		}
		if profile.ID == id {
			if found != nil {
				return nil, errors.New("Autohand returned duplicate profile IDs")
			}
			found = profile
		}
	}
	return found, nil
}

func (s *settingsProfileState) setProfile(p settingsProfile, accountID, userID string) {
	s.ID = types.StringValue(p.ID)
	s.AccountID = types.StringValue(accountID)
	s.UserID = types.StringValue(userID)
	s.Name = types.StringValue(p.Name)
	prior, priorErr := parseProfileSettings(s.Settings.ValueString())
	current, _ := parseProfileSettings(string(p.Settings)) // Validated when decoding the API response.
	if priorErr != nil || !reflect.DeepEqual(prior, current) {
		s.Settings = jsontypes.NewNormalizedValue(string(p.Settings))
	}
	s.IsDefault = types.BoolValue(*p.IsDefault)
}

func (r *settingsProfileResource) save(ctx context.Context, method, id string, state *settingsProfileState, user string) error {
	input := settingsProfile{Name: state.Name.ValueString(), Settings: json.RawMessage(state.Settings.ValueString()), IsDefault: state.IsDefault.ValueBoolPointer()}
	endpoint := settingsProfilesPath
	if id != "" {
		endpoint += "/" + id
	}
	var result struct {
		Profile settingsProfile `json:"profile"`
	}
	if err := r.client.Do(ctx, method, endpoint, input, &result); err != nil {
		return fmt.Errorf("%w. If the outcome is uncertain, inspect the profile in the Console before reapplying and import it if it exists", err)
	}
	if err := result.Profile.validate(); err != nil {
		return err
	}
	if id != "" && result.Profile.ID != id {
		return errors.New("Autohand returned a different profile ID")
	}
	state.setProfile(result.Profile, r.client.AccountID, user)
	return nil
}

func (r *settingsProfileResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan settingsProfileState
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	user, err := r.owner(ctx, plan)
	if err == nil {
		err = r.save(ctx, http.MethodPost, "", &plan, user)
	}
	if err != nil {
		resp.Diagnostics.AddError("Cannot create settings profile", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, plan)...)
}

func (r *settingsProfileResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state settingsProfileState
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	user, err := r.owner(ctx, state)
	if err != nil {
		resp.Diagnostics.AddError("Cannot read settings profile", err.Error())
		return
	}
	remote, err := r.lookup(ctx, state.ID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Cannot read settings profile", err.Error())
		return
	}
	if remote == nil {
		resp.State.RemoveResource(ctx)
		return
	}
	state.setProfile(*remote, r.client.AccountID, user)
	resp.Diagnostics.Append(resp.State.Set(ctx, state)...)
}

// This endpoint has no compare-and-swap option. Detect changes already visible at
// preflight; two clients writing between the read and PATCH are last-writer-wins.
func (r *settingsProfileResource) current(ctx context.Context, state settingsProfileState, diags *diag.Diagnostics) *settingsProfile {
	if _, err := r.owner(ctx, state); err != nil {
		diags.AddError("Cannot verify settings profile owner", err.Error())
		return nil
	}
	remote, err := r.lookup(ctx, state.ID.ValueString())
	if err != nil {
		diags.AddError("Cannot read settings profile", err.Error())
		return nil
	}
	if remote == nil {
		return nil
	}
	stored, err := parseProfileSettings(state.Settings.ValueString())
	if err != nil {
		diags.AddError("Invalid settings profile in state", err.Error())
		return nil
	}
	live, err := parseProfileSettings(string(remote.Settings))
	if err != nil {
		diags.AddError("Invalid remote settings profile", err.Error())
		return nil
	}
	if remote.Name != state.Name.ValueString() || *remote.IsDefault != state.IsDefault.ValueBool() || !reflect.DeepEqual(stored, live) {
		diags.AddError("Settings profile changed", "The profile changed after Terraform refreshed it. Run a new plan and review the change.")
		return nil
	}
	return remote
}

func (r *settingsProfileResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state settingsProfileState
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	remote := r.current(ctx, state, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	if remote == nil {
		resp.Diagnostics.AddError("Settings profile disappeared", "Run a new plan to review recreation.")
		return
	}
	if err := r.save(ctx, http.MethodPatch, remote.ID, &plan, state.UserID.ValueString()); err != nil {
		resp.Diagnostics.AddError("Cannot update settings profile", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, plan)...)
}

func (r *settingsProfileResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state settingsProfileState
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	remote := r.current(ctx, state, &resp.Diagnostics)
	if remote == nil {
		return
	}
	err := r.client.Do(ctx, http.MethodDelete, settingsProfilesPath+"/"+remote.ID, nil, nil)
	if err == nil {
		return
	}
	if autohand.IsStatus(err, http.StatusNotFound) {
		// A missing account can also return 404. Confirm the profile's absence
		// through the same account- and user-scoped list before releasing state.
		check, readErr := r.lookup(ctx, remote.ID)
		if readErr != nil {
			resp.Diagnostics.AddError("Cannot confirm settings profile deletion", readErr.Error())
			return
		}
		if check == nil {
			return
		}
	}
	resp.Diagnostics.AddError("Cannot delete settings profile", err.Error())
}

func (*settingsProfileResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	id, err := parseProfileIdentity(req.ID)
	if err != nil {
		resp.Diagnostics.AddError("Invalid profile import ID", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("account_id"), id.Account)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("user_id"), id.User)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), id.Profile)...)
}
