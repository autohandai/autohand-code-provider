package provider

import (
	"encoding/json"
	"errors"
	"math/big"
	"regexp"
	"strconv"
	"strings"
)

type profileIdentity struct {
	Account string
	User    string
	Profile string
}

var profileIDPart = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

func parseProfileIdentity(raw string) (profileIdentity, error) {
	parts := strings.Split(raw, "/")
	if len(parts) != 3 || !profileIDPart.MatchString(parts[0]) || !profileIDPart.MatchString(parts[1]) || !profileIDPart.MatchString(parts[2]) {
		return profileIdentity{}, errors.New("use the import ID account_id/user_id/profile_id")
	}
	return profileIdentity{parts[0], parts[1], parts[2]}, nil
}

// The API validates supported keys and enum values against its CLI settings catalog.
func parseProfileSettings(raw string) (map[string]any, error) {
	var settings map[string]any
	decoder := json.NewDecoder(strings.NewReader(raw))
	decoder.UseNumber()
	if !json.Valid([]byte(raw)) || decoder.Decode(&settings) != nil || len(settings) == 0 {
		return nil, errors.New("settings_json must encode a nonempty JSON object")
	}
	for key, value := range settings {
		if strings.TrimSpace(key) == "" {
			return nil, errors.New("each profile setting must have a name")
		}
		switch v := value.(type) {
		case json.Number:
			number, err := v.Float64()
			if err != nil {
				return nil, errors.New("profile numbers must be finite")
			}
			// The service parses numbers as doubles. Reject values that it would
			// silently round to a different decimal on read-back.
			exact, ok := new(big.Rat).SetString(v.String())
			roundTrip, _ := new(big.Rat).SetString(strconv.FormatFloat(number, 'g', -1, 64))
			if !ok || exact.Cmp(roundTrip) != 0 {
				return nil, errors.New("profile numbers must round-trip through a JSON double without losing precision")
			}
			settings[key] = number
		case bool, string:
		default:
			return nil, errors.New("each profile setting must be a string, number, or boolean")
		}
	}
	return settings, nil
}

type settingsProfile struct {
	ID        string          `json:"id,omitempty"`
	Name      string          `json:"name"`
	Settings  json.RawMessage `json:"settings"`
	IsDefault *bool           `json:"isDefault"`
}

func (p settingsProfile) validate() error {
	if !profileIDPart.MatchString(p.ID) || strings.TrimSpace(p.Name) == "" || p.IsDefault == nil {
		return errors.New("Autohand returned an incomplete settings profile")
	}
	_, err := parseProfileSettings(string(p.Settings))
	return err
}
