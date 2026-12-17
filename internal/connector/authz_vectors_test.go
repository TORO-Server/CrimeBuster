package connector

import (
	"context"
	"crime-buster/internal/config"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
)

// 認可判定の試験ベクタ (testdata/authz-shared.json) との照合。
// ベクタは TORO-Auth の spec/authz (Lean の仕様) が作る。TORO-Auth の docs/authz-spec.md を参照。
func TestAuthzMatchesTheSpec(t *testing.T) {
	raw, err := os.ReadFile("testdata/authz-shared.json")
	if err != nil {
		t.Fatal(err)
	}
	var v struct {
		AdminRoles []string `json:"admin_roles"`
		Authz      []struct {
			Claims json.RawMessage `json:"claims"`
			Expect struct {
				RequireLive string `json:"connector_require_live"`
				AnySource   string `json:"connector_any_source"`
			} `json:"expect"`
		} `json:"authz"`
	}
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatal(err)
	}
	if len(v.Authz) < 100 {
		t.Fatalf("ベクタが少なすぎる: %d", len(v.Authz))
	}
	var claims json.RawMessage
	auth := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"active":true,"claims":` + string(claims) + `}`))
	}))
	defer auth.Close()
	names := map[authResult]string{authOK: "ok", authForbidden: "forbidden", authUnavailable: "unavailable", authInvalid: "invalid"}
	for _, requireLive := range []bool{true, false} {
		a := NewAuthz(&config.Config{ConnectorConfig: config.ConnectorConfig{AuthInternalURL: auth.URL, AdminRoles: v.AdminRoles, RequireLiveRoles: requireLive}})
		for _, c := range v.Authz {
			claims = c.Claims
			want := c.Expect.AnySource
			if requireLive {
				want = c.Expect.RequireLive
			}
			_, res, _ := a.Check(context.Background(), "tok")
			if names[res] != want {
				t.Errorf("requireLive=%v claims %s: %s (仕様は %s)", requireLive, c.Claims, names[res], want)
			}
		}
	}
}
