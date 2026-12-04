// Package cliconfig validates and renders the persisted Autohand CLI configuration.
// It does not load the user's environment, open their config, or execute configured commands.
package cliconfig

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"sort"
	"strings"
	"sync"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"github.com/santhosh-tekuri/jsonschema/v6/kind"
)

//go:embed config.schema.json
var schemaJSON string

// Scope selects the CLI loader that will consume the rendered file.
type Scope string

const (
	User         Scope = "AutohandConfig"
	Workspace    Scope = "WorkspaceConfig"
	ProjectLocal Scope = "LocalProjectSettings"
	legacy       Scope = "legacy"
)

var loadSchemas = sync.OnceValues(func() (map[Scope]*jsonschema.Schema, error) {
	var doc any
	if err := json.Unmarshal([]byte(schemaJSON), &doc); err != nil {
		return nil, err
	}
	const id = "urn:autohand:cli-config"
	compiler := jsonschema.NewCompiler()
	if err := compiler.AddResource(id, doc); err != nil {
		return nil, err
	}
	result := make(map[Scope]*jsonschema.Schema)
	for _, scope := range []Scope{User, Workspace, ProjectLocal, legacy} {
		ref := "#/definitions/" + string(scope)
		if scope == legacy {
			ref = "#/anyOf/1"
		}
		schema, err := compiler.Compile(id + ref)
		if err != nil {
			return nil, err
		}
		result[scope] = schema
	}
	return result, nil
})

// RenderScope validates settings for the chosen CLI file and returns newline-terminated JSON.
func RenderScope(value any, scope Scope) (string, error) {
	config, ok := value.(map[string]any)
	if !ok {
		return "", errors.New("configuration must be an object containing CLI settings")
	}
	schemas, err := loadSchemas()
	if err != nil {
		return "", fmt.Errorf("cannot load embedded Autohand CLI schema: %w", err)
	}
	if _, flat := config["api_key"]; scope == User && flat {
		scope = legacy
	}
	schema, validScope := schemas[scope]
	if !validScope {
		return "", errors.New("unknown CLI file scope")
	}
	if err = validate(config, schema); err != nil {
		return "", err
	}
	profiles, _ := config["profiles"].(map[string]any)
	for _, name := range sortedKeys(profiles) {
		overlay := profiles[name].(map[string]any) // checked by the schema
		if err := validateProfilePaths(overlay); err != nil {
			return "", fmt.Errorf("profiles.%s: %w", name, err)
		}
		// The base is already valid. Recheck only top-level sections changed by this profile.
		base := make(map[string]any, len(overlay))
		for key := range overlay {
			base[key] = config[key]
		}
		if err := validate(merge(base, overlay), schemas[User]); err != nil {
			return "", fmt.Errorf("profiles.%s: %w", name, err)
		}
	}
	encoded, err := json.MarshalIndent(config, "", "  ")
	if err != nil {
		return "", errors.New("configuration contains a value that cannot be represented as JSON")
	}
	return string(encoded) + "\n", nil
}

func sortedKeys(values map[string]any) []string {
	keys := make([]string, 0, len(values))
	for k := range values {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// Apply the CLI's runConfigOverlay path rules. Arrays are whole values rather
// than a path segment, including arrays of user-defined maps.
func validateProfilePaths(object map[string]any) error {
	for key, value := range object {
		if key == "" || key == "__proto__" || key == "prototype" || key == "constructor" {
			return errors.New("contains an unsupported CLI overlay path segment")
		}
		if child, ok := value.(map[string]any); ok {
			if err := validateProfilePaths(child); err != nil {
				return err
			}
		}
	}
	return nil
}

// Profiles overlay object leaves. Arrays replace their base value as a unit.
func merge(base, overlay map[string]any) map[string]any {
	out := make(map[string]any, len(base)+len(overlay))
	for k, v := range base {
		out[k] = v
	}
	for k, v := range overlay {
		if next, ok := v.(map[string]any); ok && len(next) > 0 {
			prior, _ := base[k].(map[string]any)
			out[k] = merge(prior, next)
		} else {
			out[k] = v
		}
	}
	return out
}

func validate(config map[string]any, schema *jsonschema.Schema) error {
	if err := schema.Validate(config); err != nil {
		var reason *jsonschema.ValidationError
		if !errors.As(err, &reason) {
			return errors.New("expected JSON-compatible CLI settings")
		}
		return validationDiagnostic(reason)
	}
	custom, _ := config["customProviders"].(map[string]any)
	for _, name := range sortedKeys(custom) {
		entry := custom[name].(map[string]any)
		if entry["id"] != name {
			return fmt.Errorf("customProviders.%s.id must match its configuration key", name)
		}
	}
	traces, _ := config["traces"].(map[string]any)
	if raw, ok := traces["apiBaseUrl"].(string); ok {
		endpoint, err := url.Parse(raw)
		if err != nil || !validTraceEndpoint(endpoint) {
			return errors.New("traces.apiBaseUrl must be HTTPS or loopback HTTP without credentials, query, or fragment")
		}
	}
	ui, _ := config["ui"].(map[string]any)
	status, _ := ui["statusBar"].(map[string]any)
	sections, _ := status["sections"].([]any)
	seen := map[string]bool{}
	for i, section := range sections {
		id := section.(map[string]any)["id"].(string)
		if seen[id] {
			return fmt.Errorf("ui.statusBar.sections[%d].id must be unique", i)
		}
		seen[id] = true
	}
	return nil
}

func validTraceEndpoint(endpoint *url.URL) bool {
	if endpoint.Hostname() == "" || endpoint.User != nil || endpoint.RawQuery != "" || endpoint.Fragment != "" {
		return false
	}
	if endpoint.Scheme == "https" {
		return true
	}
	host := strings.ToLower(endpoint.Hostname())
	return endpoint.Scheme == "http" && (host == "localhost" || host == "127.0.0.1" || host == "::1")
}

// The upstream error message includes the received value. Expose only field names
// and the failed constraint so an invalid key or command argument stays private.
func validationDiagnostic(problem *jsonschema.ValidationError) error {
	leaves := []string{}
	var walk func(*jsonschema.ValidationError)
	walk = func(v *jsonschema.ValidationError) {
		if len(v.Causes) > 0 {
			for _, cause := range v.Causes {
				walk(cause)
			}
			return
		}
		at := strings.Join(append([]string{"configuration"}, v.InstanceLocation...), ".")
		switch constraint := v.ErrorKind.(type) {
		case *kind.AdditionalProperties:
			for _, key := range constraint.Properties {
				leaves = append(leaves, at+"."+key+" is not a supported CLI field")
			}
		case *kind.Required:
			for _, key := range constraint.Missing {
				leaves = append(leaves, at+"."+key+" is required")
			}
		default:
			leaves = append(leaves, at+" does not satisfy "+strings.Join(v.ErrorKind.KeywordPath(), "."))
		}
	}
	walk(problem)
	sort.Strings(leaves)
	return errors.New(strings.Join(leaves, "; "))
}
