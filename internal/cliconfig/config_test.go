// Copyright Autohand. SPDX-License-Identifier: Apache-2.0
package cliconfig

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestRenderPreservesConfiguration(t *testing.T) {
	input := map[string]any{
		"provider": "autohandai", "autohandai": map[string]any{"model": "fantail"},
		"shell":    map[string]any{"env": map[string]any{"inherit": "essential", "set": map[string]any{"NOTE": "hello, 世界"}}},
		"profiles": map[string]any{"ci": map[string]any{"ui": map[string]any{"autoConfirm": false}}},
		"mcp":      map[string]any{"servers": []any{map[string]any{"name": "docs", "transport": "http", "url": "https://example.org/mcp"}}},
	}
	got, err := RenderScope(input, User)
	if err != nil {
		t.Fatal(err)
	}
	var roundtrip any
	if err := json.Unmarshal([]byte(got), &roundtrip); err != nil {
		t.Fatal(err)
	}
	before, _ := json.Marshal(input)
	after, _ := json.Marshal(roundtrip)
	if string(before) != string(after) {
		t.Fatalf("configuration changed during render")
	}
}

func TestRenderRejectsInvalidSettingsWithoutLeakingValues(t *testing.T) {
	tests := []map[string]any{
		{"network": map[string]any{"timeout": "sensitive-test-value"}},
		{"network": map[string]any{"typo": 23}},
		{"mcp": map[string]any{"servers": []any{map[string]any{"name": "remote", "transport": "http"}}}},
		{"shell": map[string]any{"dialect": "fish"}},
		{"permissions": map[string]any{"workspaceScopes": []any{}}},
		{"features": map[string]any{"multi_agent_v2": map[string]any{"max_concurrent_threads_per_session": 65}}},
	}
	for _, configuration := range tests {
		_, err := RenderScope(configuration, User)
		if err == nil || strings.Contains(err.Error(), "sensitive-test-value") {
			t.Errorf("wanted an error without the value; got %v", err)
		}
	}
}

func TestProjectScopes(t *testing.T) {
	personal := map[string]any{
		"version": 1, "model": "moa", "permissions": map[string]any{"denyPatterns": []any{map[string]any{"kind": "example"}}},
	}
	if _, err := RenderScope(personal, ProjectLocal); err != nil {
		t.Fatal(err)
	}
	if _, err := RenderScope(personal, Workspace); err == nil {
		t.Fatal("workspace file cannot apply personal settings")
	}
	if _, err := RenderScope(map[string]any{"hooks": map[string]any{"on_file_change": []any{"echo example"}}}, Workspace); err != nil {
		t.Fatal(err)
	}
	if _, err := RenderScope(map[string]any{"ui": map[string]any{"theme": "dark"}}, ProjectLocal); err == nil {
		t.Fatal("UI is not a project override")
	}
}

func TestLoadedProfilesMatchCLILoader(t *testing.T) {
	config := map[string]any{
		"pluginDir": "/path/to/local/tools",
		"profiles":  map[string]any{"ci": map[string]any{"pluginDir": "/other/tools"}},
	}
	if _, err := RenderScope(config, User); err != nil {
		t.Fatal(err)
	}
	base := map[string]any{"env": map[string]any{"inherit": "all"}}
	merged := merge(base, map[string]any{"env": map[string]any{}})
	if len(merged["env"].(map[string]any)) != 0 {
		t.Fatal("the CLI replaces an explicit empty object")
	}
	config["profiles"] = map[string]any{"ci": map[string]any{"auth": map[string]any{}}}
	if _, err := RenderScope(config, User); err == nil {
		t.Fatal("profile-owned auth was accepted")
	}
	config["profiles"] = map[string]any{"ci": map[string]any{"shell": map[string]any{"env": map[string]any{"set": map[string]any{"constructor": "x"}}}}}
	if _, err := RenderScope(config, User); err == nil {
		t.Fatal("CLI-rejected profile property accepted")
	}
}

func TestModernFileWithHistoricalFlatKey(t *testing.T) {
	config := map[string]any{"api_key": "stale", "openrouter": map[string]any{"model": "example"}}
	if _, err := RenderScope(config, User); err != nil {
		t.Fatal(err)
	}
}
