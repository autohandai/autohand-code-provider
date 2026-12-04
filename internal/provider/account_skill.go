package provider

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"unicode"
	"unicode/utf16"

	"github.com/autohandai/autohand-code-provider/internal/autohand"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type skillResource struct{ client *autohand.Client }
type skillModel struct {
	ID           types.String `tfsdk:"id"`
	AccountID    types.String `tfsdk:"account_id"`
	Name         types.String `tfsdk:"name"`
	Description  types.String `tfsdk:"description"`
	Instructions types.String `tfsdk:"instructions"`
	Source       types.String `tfsdk:"source"`
	RegistryID   types.String `tfsdk:"registry_id"`
	Enabled      types.Bool   `tfsdk:"enabled"`
}

func newSkillResource() resource.Resource { return &skillResource{} }

func (r *skillResource) Metadata(ctx context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_account_skill"
}

func (r *skillResource) Configure(ctx context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	configureClient(req.ProviderData, &r.client, &resp.Diagnostics)
}

func (r *skillResource) Schema(ctx context.Context, req resource.SchemaRequest, resp *resource.SchemaResponse) {
	identifier := []validator.String{stringvalidator.RegexMatches(autohand.Identifier, "use a lowercase skill identifier of up to 100 characters")}
	stable := []planmodifier.String{stringplanmodifier.UseStateForUnknown()}
	resp.Schema = schema.Schema{Description: "Manage one skill in the Autohand account library by its server-assigned ID.", Attributes: map[string]schema.Attribute{
		"id":           schema.StringAttribute{Computed: true, PlanModifiers: stable, Description: "Server-assigned skill ID."},
		"account_id":   schema.StringAttribute{Computed: true, PlanModifiers: stable, Description: "Account that owns the skill."},
		"name":         schema.StringAttribute{Required: true, Validators: identifier, Description: "Unique skill name within this account."},
		"description":  schema.StringAttribute{Required: true, Description: "Short description, up to 1,024 UTF-16 code units. Trim surrounding whitespace."},
		"instructions": schema.StringAttribute{Required: true, Description: "Skill instructions, up to 100,000 UTF-16 code units. Use trimspace(file(...)) for Markdown files."},
		"source":       schema.StringAttribute{Optional: true, Computed: true, Default: stringdefault.StaticString("custom"), Validators: []validator.String{stringvalidator.OneOf("custom", "registry")}, Description: "Skill provenance, custom (default) or registry."},
		"registry_id":  schema.StringAttribute{Optional: true, Validators: identifier, Description: "Registry entry ID for a registry-sourced skill."},
		"enabled":      schema.BoolAttribute{Optional: true, Computed: true, Default: booldefault.StaticBool(true), Description: "Whether clients should enable this skill. Defaults to true."},
	}}
}

func (r *skillResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var cfg skillModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &cfg)...)
	if resp.Diagnostics.HasError() {
		return
	}
	validateSkillText(cfg.Description, "description", 1024, &resp.Diagnostics)
	validateSkillText(cfg.Instructions, "instructions", 100000, &resp.Diagnostics)
	if cfg.Source.IsUnknown() || cfg.RegistryID.IsUnknown() {
		return
	}
	fromRegistry := cfg.Source.ValueString() == "registry"
	if fromRegistry == cfg.RegistryID.IsNull() {
		resp.Diagnostics.AddAttributeError(path.Root("registry_id"), "Invalid registry provenance", "Supply registry_id for a registry skill. Omit it for a custom skill.")
	}
}

func validateSkillText(value types.String, field string, limit int, diagnostics *diag.Diagnostics) {
	if value.IsNull() || value.IsUnknown() {
		return
	}
	text := value.ValueString()
	// ECMA-262 trim removes U+FEFF and excludes U+0085, which differs from strings.TrimSpace.
	trimmed := trimECMASpace(text)
	size := 0
	for _, r := range text {
		size += utf16.RuneLen(r)
	}
	if trimmed != text || size == 0 || size > limit {
		diagnostics.AddAttributeError(path.Root(field), "Invalid skill text", "Supply non-empty text within the attribute's size limit. Use trimspace(...) to remove surrounding whitespace before applying.")
	}
}

func trimECMASpace(text string) string {
	return strings.TrimFunc(text, func(r rune) bool { return r == '\uFEFF' || r != '\u0085' && unicode.IsSpace(r) })
}

func (m skillModel) skill() autohand.Skill {
	return autohand.Skill{
		ID: m.ID.ValueString(), Name: m.Name.ValueString(),
		Description: m.Description.ValueString(), Instructions: m.Instructions.ValueString(),
		Source: m.Source.ValueString(), RegistryID: m.RegistryID.ValueStringPointer(),
		Enabled: m.Enabled.ValueBoolPointer(),
	}
}

func modelFromSkill(s autohand.Skill, accountID string) skillModel {
	return skillModel{
		ID: types.StringValue(s.ID), AccountID: types.StringValue(accountID), Name: types.StringValue(s.Name),
		Description: types.StringValue(s.Description), Instructions: types.StringValue(s.Instructions),
		Source: types.StringValue(s.Source), RegistryID: types.StringPointerValue(s.RegistryID),
		Enabled: types.BoolPointerValue(s.Enabled),
	}
}

func (r *skillResource) checkScope(m skillModel, diags *diag.Diagnostics) bool {
	if m.AccountID.ValueString() != r.client.AccountID {
		diags.AddError("Skill belongs to a different account", "Select the account associated with this resource in Terraform state.")
		return false
	}
	return true
}

type skillInput struct {
	autohand.Skill
	ExpectedRevision *int64 `json:"expectedRevision,omitempty"`
}

func (r *skillResource) write(ctx context.Context, method, endpoint string, desired autohand.Skill, revision *int64) (skillModel, error) {
	expectedID := desired.ID
	desired.ID = ""
	var reply struct {
		Skill autohand.Skill `json:"skill"`
	}
	err := r.client.Do(ctx, method, endpoint, skillInput{Skill: desired, ExpectedRevision: revision}, &reply)
	if err != nil {
		return skillModel{}, err
	}
	if err := reply.Skill.Validate(); err != nil {
		return skillModel{}, err
	}
	if expectedID != "" && reply.Skill.ID != expectedID {
		return skillModel{}, errors.New("Autohand acknowledged a different skill ID")
	}
	return modelFromSkill(reply.Skill, r.client.AccountID), nil
}

func (r *skillResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan skillModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	r.client.SkillWrites.Lock()
	defer r.client.SkillWrites.Unlock()
	state, err := r.write(ctx, http.MethodPost, autohand.LibraryPath, plan.skill(), nil)
	if err != nil {
		resp.Diagnostics.AddError("Cannot create account skill", err.Error()+" If the request outcome is uncertain, check the library and import the skill before applying again.")
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *skillResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state skillModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() || !r.checkScope(state, &resp.Diagnostics) {
		return
	}
	snapshot, err := r.client.Snapshot(ctx)
	if err != nil {
		resp.Diagnostics.AddError("Cannot refresh account skill", err.Error())
		return
	}
	s, ok := snapshot.Find(state.ID.ValueString())
	if !ok {
		resp.State.RemoveResource(ctx)
		return
	}
	state = modelFromSkill(s, r.client.AccountID)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

// Compare the target with the reviewed state before adopting a newer *library*
// revision. Another skill's update is harmless, an edit to this skill is not.
func (r *skillResource) currentRevision(ctx context.Context, state skillModel) (revision *int64, exists bool, err error) {
	snapshot, err := r.client.Snapshot(ctx)
	if err != nil {
		return nil, false, err
	}
	current, exists := snapshot.Find(state.ID.ValueString())
	if !exists {
		return snapshot.Revision, false, nil
	}
	if !reflect.DeepEqual(current, state.skill()) {
		return nil, true, errors.New("the skill changed since the plan was prepared; make a fresh plan and review the changes")
	}
	return snapshot.Revision, true, nil
}

func (r *skillResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state skillModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() || !r.checkScope(state, &resp.Diagnostics) {
		return
	}
	r.client.SkillWrites.Lock()
	defer r.client.SkillWrites.Unlock()
	revision, exists, err := r.currentRevision(ctx, state)
	if err == nil && !exists {
		err = errors.New("the skill was removed since the plan was prepared; make a fresh plan")
	}
	if err == nil {
		state, err = r.write(ctx, http.MethodPatch, autohand.LibraryPath+"/"+url.PathEscape(state.ID.ValueString()), plan.skill(), revision)
	}
	if err != nil {
		resp.Diagnostics.AddError("Cannot update account skill", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *skillResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state skillModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() || !r.checkScope(state, &resp.Diagnostics) {
		return
	}
	r.client.SkillWrites.Lock()
	defer r.client.SkillWrites.Unlock()
	revision, exists, err := r.currentRevision(ctx, state)
	if err == nil && exists {
		err = r.client.Do(ctx, http.MethodDelete, autohand.LibraryPath+"/"+url.PathEscape(state.ID.ValueString()), map[string]int64{"expectedRevision": *revision}, nil)
		if autohand.IsStatus(err, http.StatusNotFound) {
			// An account lookup can also return 404. Only a successful, scoped
			// listing can establish that a concurrent writer removed this ID.
			snapshot, readErr := r.client.Snapshot(ctx)
			if readErr != nil {
				err = readErr
			} else if _, found := snapshot.Find(state.ID.ValueString()); !found {
				err = nil
			}
		}
	}
	if err != nil {
		resp.Diagnostics.AddError("Cannot delete account skill", err.Error())
	}
}

func (r *skillResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	account, id, ok := strings.Cut(req.ID, "/")
	if !ok || account == "" || id == "" || strings.Contains(id, "/") || id == "." || id == ".." {
		resp.Diagnostics.AddError("Invalid skill import ID", "Use ACCOUNT_ID/SKILL_ID.")
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("account_id"), account)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), id)...)
}
