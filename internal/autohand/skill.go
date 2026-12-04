package autohand

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"
)

const LibraryPath = "/v1/skill-library"

// Identifier follows the name grammar shared by account and registry skills.
var Identifier = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,99}$`)

// Skill is the managed part of an account skill. All fields except RegistryID
// are required on the wire. A nil Enabled detects incomplete service replies.
type Skill struct {
	ID           string  `json:"id,omitempty"`
	Name         string  `json:"name"`
	Description  string  `json:"description"`
	Instructions string  `json:"instructions"`
	Source       string  `json:"source"`
	RegistryID   *string `json:"registryId,omitempty"`
	Enabled      *bool   `json:"enabled"`
}

// Validate checks required fields before Terraform may change state.
func (s Skill) Validate() error {
	if s.ID == "" || !Identifier.MatchString(s.Name) || s.Description == "" || s.Instructions == "" || (s.Source != "custom" && s.Source != "registry") || s.Enabled == nil {
		return errors.New("incomplete skill in Autohand response")
	}
	return nil
}

// LibrarySnapshot is an atomic account library listing and its compare-and-set revision.
type LibrarySnapshot struct {
	AccountID string  `json:"accountId"`
	Revision  *int64  `json:"revision"`
	Skills    []Skill `json:"skills"`
}

// Snapshot rejects incomplete lists to prevent accidental removal from state.
func (c *Client) Snapshot(ctx context.Context) (LibrarySnapshot, error) {
	var out LibrarySnapshot
	if err := c.Do(ctx, http.MethodGet, LibraryPath, nil, &out); err != nil {
		return out, err
	}
	if out.AccountID != c.AccountID || out.Revision == nil || *out.Revision < 0 || out.Skills == nil {
		return out, errors.New("missing or mismatched account skill snapshot")
	}
	seen := make(map[string]bool, len(out.Skills))
	for _, s := range out.Skills {
		if err := s.Validate(); err != nil {
			return out, err
		}
		if seen[s.ID] {
			return out, fmt.Errorf("duplicate skill ID in Autohand response")
		}
		seen[s.ID] = true
	}
	return out, nil
}

// Find returns the skill with a stable server-assigned ID.
func (s LibrarySnapshot) Find(id string) (Skill, bool) {
	for _, skill := range s.Skills {
		if skill.ID == id {
			return skill, true
		}
	}
	return Skill{}, false
}
