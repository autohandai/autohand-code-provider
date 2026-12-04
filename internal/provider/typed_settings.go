package provider

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"regexp"
	"slices"
	"strings"
	"unicode/utf16"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// settings_catalog.json is the published snapshot of the settings-profiles API
// catalog used to construct Terraform's static, offline-validatable schema.
// The catalog data source reads the selected account's current API response.
//
//go:embed settings_catalog.json
var bundledCatalog []byte

type settingDefinition struct {
	Key          string            `json:"key"`
	Label        string            `json:"label"`
	Description  string            `json:"description"`
	Category     string            `json:"category"`
	Type         string            `json:"type"`
	Options      []string          `json:"options"`
	OptionLabels map[string]string `json:"optionLabels"`
	Custom       bool              `json:"allowCustomValue"`
	Default      json.RawMessage   `json:"defaultValue"`
}

var capitalLetter = regexp.MustCompile("[A-Z]")

func hclName(name string) string {
	return capitalLetter.ReplaceAllStringFunc(name, func(s string) string { return "_" + strings.ToLower(s) })
}

// Each entry is addressable both by its HCL group+attribute and by its API key.
var profileSections = func() map[string]map[string]settingDefinition {
	var entries []settingDefinition
	if err := json.Unmarshal(bundledCatalog, &entries); err != nil {
		panic(err)
	}
	groups := map[string]map[string]settingDefinition{}
	for _, e := range entries {
		group, field, ok := strings.Cut(e.Key, ".")
		if !ok {
			panic("invalid bundled settings catalog key")
		}
		group, field = hclName(group), hclName(field)
		if groups[group] == nil {
			groups[group] = map[string]settingDefinition{}
		}
		if _, found := groups[group][field]; found {
			panic("duplicate bundled settings catalog key")
		}
		groups[group][field] = e
	}
	return groups
}()

func typedProfileSchema() schema.SingleNestedAttribute {
	groups := map[string]schema.Attribute{}
	for group, fields := range profileSections {
		attrs := map[string]schema.Attribute{}
		for name, e := range fields {
			switch e.Type {
			case "boolean":
				attrs[name] = schema.BoolAttribute{Optional: true, Description: e.Description}
			case "number":
				attrs[name] = schema.NumberAttribute{Optional: true, Description: e.Description}
			case "enum", "string":
				attrs[name] = schema.StringAttribute{Optional: true, Description: e.Description}
			default:
				panic("invalid bundled settings type")
			}
		}
		groups[group] = schema.SingleNestedAttribute{Optional: true, Attributes: attrs, Description: "Preferences in the " + group + " CLI configuration section."}
	}
	return schema.SingleNestedAttribute{Optional: true, Computed: true, Attributes: groups, Description: "Typed portable CLI settings. Configure this object or settings_json. Each field corresponds to one key in the Coding Agent catalog."}
}

func (s settingDefinition) acceptsType(value any) bool {
	switch value.(type) {
	case bool:
		return s.Type == "boolean"
	case json.Number, float64:
		return s.Type == "number"
	case string:
		return s.Type == "enum" || s.Type == "string"
	default:
		return false
	}
}

func (s settingDefinition) validate(value any) error {
	if !s.acceptsType(value) {
		return fmt.Errorf("%s requires a %s value", s.Key, s.Type)
	}
	text, ok := value.(string)
	if !ok {
		return nil
	}
	units := 0
	for _, r := range text {
		units += utf16.RuneLen(r)
	}
	if s.Type == "string" && units <= 8192 {
		return nil
	}
	if s.Type == "enum" {
		if slices.Contains(s.Options, text) {
			return nil
		}
		if s.Custom && units > 0 && units <= 256 && trimECMASpace(text) == text && strings.IndexFunc(text, func(r rune) bool { return r < 32 }) < 0 {
			return nil
		}
	}
	return fmt.Errorf("%s does not accept this string; check its length and the catalog options", s.Key)
}

// Return known=false when an expression depends on an as-yet unknown value.
// Validate all other fields so unrelated input errors remain visible in plan.
func typedProfileValues(object types.Object) (map[string]any, bool, error) {
	values := map[string]any{}
	known := !object.IsUnknown()
	for group, rawGroup := range object.Attributes() {
		if rawGroup.IsNull() {
			continue
		}
		if rawGroup.IsUnknown() {
			known = false
			continue
		}
		populated := false
		for field, value := range rawGroup.(types.Object).Attributes() {
			if value.IsNull() {
				continue
			}
			populated = true
			if value.IsUnknown() {
				known = false
				continue
			}
			definition := profileSections[group][field]
			var wire any
			switch v := value.(type) {
			case types.Bool:
				wire = v.ValueBool()
			case types.String:
				wire = v.ValueString()
			case types.Number:
				wire = json.Number(v.ValueBigFloat().Text('g', -1))
			default:
				return nil, false, fmt.Errorf("unsupported attribute type for %s", definition.Key)
			}
			if err := definition.validate(wire); err != nil {
				return nil, false, err
			}
			values[definition.Key] = wire
		}
		if !populated {
			return nil, false, fmt.Errorf("supply at least one setting in %s or omit the group", group)
		}
	}
	if known && len(values) == 0 {
		return nil, false, errors.New("settings must contain at least one CLI preference")
	}
	return values, known, nil
}

// Preserve Terraform's number precision by converting the shortest decimal
// form back to the same 512-bit representation Terraform uses to parse HCL.
func typedProfileFromWire(values map[string]any) (types.Object, error) {
	groups := map[string]attr.Value{}
	groupTypes := map[string]attr.Type{}
	for group, definitions := range profileSections {
		fields := map[string]attr.Value{}
		fieldTypes := map[string]attr.Type{}
		hasValues := false
		for name, e := range definitions {
			raw, found := values[e.Key]
			if found {
				hasValues = true
				if !e.acceptsType(raw) {
					return types.Object{}, fmt.Errorf("%s has an unexpected API type; expected %s", e.Key, e.Type)
				}
			}
			switch e.Type {
			case "boolean":
				fieldTypes[name] = types.BoolType
				v := types.BoolNull()
				if found {
					v = types.BoolValue(raw.(bool))
				}
				fields[name] = v
			case "string", "enum":
				fieldTypes[name] = types.StringType
				v := types.StringNull()
				if found {
					v = types.StringValue(raw.(string))
				}
				fields[name] = v
			case "number":
				fieldTypes[name] = types.NumberType
				v := types.NumberNull()
				if found {
					f, _, err := big.ParseFloat(fmt.Sprint(raw), 10, 512, big.ToNearestEven)
					if err != nil {
						return types.Object{}, err
					}
					v = types.NumberValue(f)
				}
				fields[name] = v
			}
		}
		groupTypes[group] = types.ObjectType{AttrTypes: fieldTypes}
		if hasValues {
			groups[group] = types.ObjectValueMust(fieldTypes, fields)
		} else {
			groups[group] = types.ObjectNull(fieldTypes)
		}
	}
	return types.ObjectValueMust(groupTypes, groups), nil
}
