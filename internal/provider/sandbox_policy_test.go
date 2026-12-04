package provider

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/autohandai/autohand-code-provider/internal/autohand"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func sandboxFixture(t *testing.T, policy map[string]any, patch func(map[string]any)) *autohand.Client {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/accounts/test/sandboxes/policy" {
			http.NotFound(w, r)
			return
		}
		if r.Method == http.MethodPatch {
			if patch == nil {
				t.Error("unexpected sandbox PATCH")
				http.Error(w, "no write expected", 400)
				return
			}
			var body map[string]any
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Error(err)
				return
			}
			patch(body)
		}
		if err := json.NewEncoder(w).Encode(map[string]any{"success": true, "policy": policy}); err != nil {
			t.Error(err)
		}
	}))
	t.Cleanup(server.Close)
	client, err := autohand.NewClient(server.URL, "fixture", "test")
	if err != nil {
		t.Fatal(err)
	}
	return client
}

func sandboxReplyFixture() map[string]any {
	return map[string]any{
		"accountId": "test", "enabled": true, "plan": "team", "planConcurrentLimit": 8,
		"concurrentLimit": 8, "memberConcurrentLimit": nil, "canManage": true,
		"eligible": true, "maxSessionMinutes": 60, "members": []any{},
	}
}

func TestSandboxMemberAbsenceRequiresCompleteAuthorizedRoster(t *testing.T) {
	ctx := context.Background()
	for _, test := range []struct {
		name   string
		mutate func(map[string]any)
		absent bool
	}{
		{"active manager", func(map[string]any) {}, true},
		{"filtered roster", func(p map[string]any) { p["canManage"] = false }, false},
		{"missing roster", func(p map[string]any) { delete(p, "members") }, false},
		{"wrong account", func(p map[string]any) { p["accountId"] = "wrong" }, false},
		{"missing nullable cap", func(p map[string]any) { delete(p, "memberConcurrentLimit") }, false},
		{"partial row", func(p map[string]any) { p["members"] = []any{map[string]any{"userId": "other", "enabled": true}} }, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			p := sandboxReplyFixture()
			test.mutate(p)
			c := sandboxFixture(t, p, nil)
			_, err := readSandboxMemberPolicy(ctx, c, sandboxMemberPolicy{UserID: types.StringValue("u1")})
			if err == nil || errors.Is(err, errInactiveSandboxMember) != test.absent {
				t.Fatalf("unexpected absence classification: %v", err)
			}
		})
	}
}

func TestSandboxCapInheritance(t *testing.T) {
	ctx := context.Background()
	p := sandboxReplyFixture()
	var written map[string]any
	c := sandboxFixture(t, p, func(body map[string]any) { written = body })
	got, err := readSandboxAccountPolicy(ctx, c, sandboxAccountPolicy{})
	if err != nil || !got.Cap.IsNull() {
		t.Fatalf("expected inherited cap: %+v, %v", got, err)
	}
	explicit, err := readSandboxAccountPolicy(ctx, c, sandboxAccountPolicy{Cap: types.Int64Value(8)})
	if err != nil || explicit.Cap.ValueInt64() != 8 {
		t.Fatalf("expected explicit cap: %+v, %v", explicit, err)
	}
	if err = patchSandboxAccountPolicy(ctx, c, explicit, got); err != nil {
		t.Fatal(err)
	}
	if val, ok := written["concurrentLimit"]; !ok || val != nil {
		t.Fatal("inheritance must send explicit JSON null")
	}
	if _, ok := written["memberConcurrentLimit"]; ok {
		t.Fatal("personal account patch must omit unmanaged member limit")
	}
	explicit.DefaultCap = types.Int64Value(2)
	if err = patchSandboxAccountPolicy(ctx, c, explicit, got); err != nil {
		t.Fatal(err)
	}
	if val, ok := written["memberConcurrentLimit"]; !ok || val != nil {
		t.Fatal("clearing previous team default must send JSON null")
	}
}
