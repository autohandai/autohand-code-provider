package provider

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"unicode/utf16"

	"github.com/autohandai/autohand-code-provider/internal/autohand"
)

const connectorPath = "/v1/coding-agent/connectors"

var connectorEnvName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

type connectorPublic struct {
	ID             string   `json:"id"`
	Name           string   `json:"name"`
	Transport      string   `json:"transport"`
	URL            *string  `json:"url"`
	Command        *string  `json:"command"`
	Args           []string `json:"args"`
	Enabled        *bool    `json:"enabled"`
	HasCredentials *bool    `json:"hasCredentials"`
	Revision       *int64   `json:"revision"`
}

func connectorURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" || u.User != nil || raw != strings.TrimSpace(raw) {
		return false
	}
	host := strings.ToLower(u.Hostname())
	return u.Scheme == "https" || u.Scheme == "http" && (host == "localhost" || host == "127.0.0.1" || host == "::1")
}

func (c connectorPublic) validate() error {
	if !profileIDPart.MatchString(c.ID) || c.Name == "" || c.Enabled == nil || c.HasCredentials == nil || c.Revision == nil || *c.Revision < 1 {
		return errors.New("Autohand returned incomplete connector metadata")
	}
	switch c.Transport {
	case "http":
		if c.URL == nil || !connectorURL(*c.URL) || c.Command != nil || c.Args != nil {
			return errors.New("Autohand returned invalid HTTP connector metadata")
		}
	case "stdio":
		if c.Command == nil || *c.Command == "" || c.URL != nil || c.Args == nil {
			return errors.New("Autohand returned invalid stdio connector metadata")
		}
	default:
		return errors.New("Autohand returned an unknown connector transport")
	}
	return nil
}

type connectorInventory struct {
	Connectors []connectorPublic `json:"connectors"`
	Revision   *int64            `json:"revision"`
	Sync       struct {
		DeviceCount   *int64  `json:"deviceCount"`
		LastAppliedAt *string `json:"lastAppliedAt"`
	} `json:"sync"`
}

func readConnectorInventory(ctx context.Context, c *autohand.Client) (connectorInventory, error) {
	var out connectorInventory
	if err := c.Do(ctx, http.MethodGet, connectorPath, nil, &out); err != nil {
		return out, err
	}
	if out.Connectors == nil || out.Revision == nil || *out.Revision < 0 || out.Sync.DeviceCount == nil || *out.Sync.DeviceCount < 0 {
		return out, errors.New("Autohand returned an incomplete connectors inventory")
	}
	seen := make(map[string]bool, len(out.Connectors))
	for _, row := range out.Connectors {
		if err := row.validate(); err != nil {
			return out, err
		}
		if seen[row.ID] {
			return out, errors.New("Autohand returned duplicate connector IDs")
		}
		seen[row.ID] = true
	}
	return out, nil
}

func connectorCredentials(env string) (map[string]string, error) {
	raw, ok := os.LookupEnv(env)
	if !ok || raw == "" {
		return nil, errors.New("set the named credential_env variable in the Terraform execution environment")
	}
	// Decode each JSON value separately: unmarshalling null into a Go string would
	// silently send an empty token. Never include raw JSON parser errors in diagnostics.
	var object map[string]json.RawMessage
	if json.Unmarshal([]byte(raw), &object) != nil || len(object) == 0 {
		return nil, errors.New("credential_env must hold a nonempty JSON object of string values")
	}
	out := make(map[string]string, len(object))
	for key, value := range object {
		var entry *string
		if key == "" || connectorTextSize(key) > 120 || json.Unmarshal(value, &entry) != nil || entry == nil || connectorTextSize(*entry) > 8192 {
			return nil, errors.New("credential_env entries require names of 1–120 and string values of at most 8,192 UTF-16 code units")
		}
		out[key] = *entry
	}
	return out, nil
}

func connectorTextSize(s string) int {
	size := 0
	for _, r := range s {
		size += utf16.RuneLen(r)
	}
	return size
}
