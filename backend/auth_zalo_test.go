package main

import (
	"testing"
)

// The auth configuration controls the Zalo flows the same way it controls
// TN-account and claude-opus-5 sign-in: disabled methods must be rejected at
// every Zalo endpoint, not just hidden from the login screen.
func TestDisabledZaloRejected(t *testing.T) {
	s := independentTestServer(t)
	// Zalo is enabled by default; disable registration only.
	admin := adminToken(t, s)
	cfg, _ := s.authConfig()
	cfg.Registration.Zalo.Enabled = false
	status, out := call(t, s, "PUT", "/v1/admin/settings/auth", admin, authConfigObject(cfg, 1))
	requireStatus(t, 200, status, out)
	status, out = call(t, s, "POST", "/v1/auth/zalo/start", "", Object{"device_id": ident(), "device_name": "TN device"})
	requireStatus(t, 403, status, out)
	if str(out["error"].(map[string]any), "code") != "ZALO_REGISTRATION_DISABLED" {
		t.Fatal(out)
	}
	// Re-enable registration, then disable login: the login switch alone must
	// now govern the rejection.
	cfg.Registration.Zalo.Enabled = true
	cfg.Login.Zalo.Enabled = false
	status, out = call(t, s, "PUT", "/v1/admin/settings/auth", admin, authConfigObject(cfg, 2))
	requireStatus(t, 200, status, out)
	status, out = call(t, s, "GET", "/v1/auth/zalo/start?device_id="+ident()+"&device_name=TN+device", "", nil)
	requireStatus(t, 403, status, out)
	if str(out["error"].(map[string]any), "code") != "ZALO_LOGIN_DISABLED" {
		t.Fatal(out)
	}
}
