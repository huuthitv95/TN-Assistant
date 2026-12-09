package main

import (
	"testing"
)

// Disabling every login method must not lock the owner out of their own
// server: the admin account must keep working so the configuration can be
// corrected through the admin API.
func TestDisabledMethodsKeepAdminRecovery(t *testing.T) {
	s := independentTestServer(t)
	admin := adminToken(t, s)
	cfg, _ := s.authConfig()
	cfg.Registration.TNAccount.Enabled = false
	cfg.Registration.Guest.Enabled = false
	cfg.Registration.Zalo.Enabled = false
	cfg.Registration.Google.Enabled = false
	cfg.Login.TNAccount.Enabled = false
	cfg.Login.Zalo.Enabled = false
	cfg.Login.Google.Enabled = false
	status, out := call(t, s, "PUT", "/v1/admin/settings/auth", admin, authConfigObject(cfg, 1))
	requireStatus(t, 200, status, out)
	// Every public auth path is refused.
	status, _ = call(t, s, "POST", "/v1/auth/login", "", Object{"username": "someone", "password": "registered-password"})
	if status != 403 {
		t.Fatalf("disabled login must 403, got %d", status)
	}
	// But the admin session still works and the config API stays reachable.
	status, out = call(t, s, "GET", "/v1/admin/settings/auth", admin, nil)
	requireStatus(t, 200, status, out)
	// And the owner can re-enable a method to restore public access.
	cfg.Login.TNAccount.Enabled = true
	status, out = call(t, s, "PUT", "/v1/admin/settings/auth", admin, authConfigObject(cfg, 2))
	requireStatus(t, 200, status, out)
	status, _ = call(t, s, "POST", "/v1/auth/login", "", Object{"username": "someone", "password": "registered-password"})
	if status == 403 {
		t.Fatal("re-enabled login method must no longer be refused as disabled")
	}
}
