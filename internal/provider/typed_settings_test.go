package provider

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/types"
)

func TestLegacyJSONCanReadNewServiceEnumValue(t *testing.T) {
	// An upgraded service can add a locale before the static typed schema
	// adopts it. JSON-mode users must still be able to refresh and plan.
	projection, err := typedProfileFromWire(map[string]any{"ui.locale": "new-language", "future.enabled": true})
	if err != nil {
		t.Fatal(err)
	}
	locale := projection.Attributes()["ui"].(types.Object).Attributes()["locale"].(types.String)
	if locale.ValueString() != "new-language" {
		t.Fatalf("lost service locale: %s", locale.ValueString())
	}
	if _, _, err := typedProfileValues(projection); err == nil {
		t.Error("static HCL must validate the catalog shipped with the provider")
	}
}

func TestTypedProfileRetainsDecimalFalseAndEmptyString(t *testing.T) {
	wire := map[string]any{"ui.statusLine": "", "ui.autoConfirm": false, "automode.maxCost": 0.1}
	projection, err := typedProfileFromWire(wire)
	if err != nil {
		t.Fatal(err)
	}
	vals, known, err := typedProfileValues(projection)
	if err != nil || !known {
		t.Fatal(known, err)
	}
	decoded, err := encodeProfileValues(vals)
	if err != nil {
		t.Fatal(err)
	}
	want := `{"automode.maxCost":0.1,"ui.autoConfirm":false,"ui.statusLine":""}`
	if decoded != want {
		t.Fatalf("round-trip %s want %s", decoded, want)
	}
}
