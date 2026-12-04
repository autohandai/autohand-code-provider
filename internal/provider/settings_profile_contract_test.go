package provider

import (
	"encoding/json"
	"testing"
)

func TestProfileSettingsAllowOnlyNonemptyScalarObject(t *testing.T) {
	for _, invalid := range []string{`{}`, `null`, `[]`, `{broken`, `{"key":[]}`, `{"key":null}`, `{"key":{"child":true}}`, `{"":true}`, `{}{}`, `{"limit":9007199254740993}`, `{"limit":1e999}`} {
		if _, err := parseProfileSettings(invalid); err == nil {
			t.Errorf("accepted invalid settings %s", invalid)
		}
	}
	input := `{"ui.theme":"dark","agent.maxIterations":30,"ui.showThinking":true}`
	settings, err := parseProfileSettings(input)
	if err != nil || settings["ui.theme"] != "dark" || settings["agent.maxIterations"] != float64(30) || settings["ui.showThinking"] != true {
		t.Errorf("settings lost JSON types: %#v %v", settings, err)
	}
}

func TestProfileImportRequiresAccountUserAndProfile(t *testing.T) {
	for _, invalid := range []string{"", "person/account", "a//p", "/u/p", "a/u/..", "a/u/%2F", "a/u/p/extra"} {
		if _, err := parseProfileIdentity(invalid); err == nil {
			t.Errorf("accepted invalid import %q", invalid)
		}
	}
	id, err := parseProfileIdentity("team-1/user_1/profile-1")
	if err != nil || id.Account != "team-1" || id.User != "user_1" || id.Profile != "profile-1" {
		t.Errorf("invalid identity %#v %v", id, err)
	}
}

func TestDecodeSettingsProfileRejectsIncompleteResponse(t *testing.T) {
	for _, invalid := range []string{
		`{}`, `{"id":"p","name":"ok","isDefault":false}`, `{"id":"p","name":"ok","settings":{"ui.theme":"dark"}}`,
		`{"id":"p","name":"","settings":{"ui.theme":"dark"},"isDefault":false}`, `{"id":"..","name":"ok","settings":{"ui.theme":"dark"},"isDefault":false}`,
	} {
		var p settingsProfile
		if err := json.Unmarshal([]byte(invalid), &p); err == nil && p.validate() == nil {
			t.Errorf("accepted incomplete settings profile %s", invalid)
		}
	}
}

func TestProfileSettingsRoundTrip(t *testing.T) {
	settings, err := parseProfileSettings(`{"agent.maxIterations":3e1,"automode.maxCost":0.5}`)
	if err != nil || settings["agent.maxIterations"] != 30.0 || settings["automode.maxCost"] != 0.5 {
		t.Fatalf("valid CLI numeric settings failed round-trip validation: %#v %v", settings, err)
	}
}
