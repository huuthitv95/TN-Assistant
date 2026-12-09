package main

import (
	"testing"
)

// --- Configuration store defaults and validation ---

func TestAuthConfigDefaultsAllowExistingBehavior(t *testing.T) {
	s := independentTestServer(t)
	cfg, err := s.authConfig()
	if err != nil {
		t.Fatal(err)
	}
	// Defaults preserve every existing auth path: TN account, Zalo, guest;
	// Google defaults off until its provider is configured.
	if !cfg.Registration.TNAccount.Enabled || !cfg.Registration.Zalo.Enabled || !cfg.Registration.Guest.Enabled {
		t.Fatalf("registration defaults must keep existing methods enabled: %+v", cfg.Registration)
	}
	if !cfg.Login.TNAccount.Enabled || !cfg.Login.Zalo.Enabled {
		t.Fatalf("login defaults must keep existing methods enabled: %+v", cfg.Login)
	}
	if cfg.Login.TNAccount.Identifier != "username_or_email" {
		t.Fatalf("default login identifier: %s", cfg.Login.TNAccount.Identifier)
	}
	if cfg.Registration.Google.Enabled {
		t.Fatal("google registration must default disabled")
	}
	if cfg.Registration.TNAccount.EmailRequired || cfg.Registration.TNAccount.EmailVerificationRequired {
		t.Fatal("email requirements must default off so existing registrations are preserved")
	}
}

func TestAuthConfigRejectsInvalidUpdates(t *testing.T) {
	s := independentTestServer(t)
	admin := adminToken(t, s)
	base, err := s.authConfig()
	if err != nil {
		t.Fatal(err)
	}
	// Empty identifier is rejected.
	bad := base
	bad.Login.TNAccount.Identifier = "phone"
	status, out := call(t, s, "PUT", "/v1/admin/settings/auth", admin, authConfigObject(bad, 1))
	requireStatus(t, 400, status, out)
	if str(out["error"].(map[string]any), "code") != "INVALID_AUTH_CONFIG" {
		t.Fatal(out)
	}
	// Unknown fields are rejected.
	status, out = call(t, s, "PUT", "/v1/admin/settings/auth", admin, Object{"revision": 1, "registration": "nope"})
	requireStatus(t, 400, status, out)
}

func TestAuthConfigRequiresAdminAndRecordsAudit(t *testing.T) {
	s := independentTestServer(t)
	g := guest(t, s)
	status, out := call(t, s, "GET", "/v1/admin/settings/auth", str(g, "access_token"), nil)
	requireStatus(t, 403, status, out)
	status, out = call(t, s, "PUT", "/v1/admin/settings/auth", str(g, "access_token"), Object{})
	requireStatus(t, 403, status, out)

	admin := adminToken(t, s)
	cfg, err := s.authConfig()
	if err != nil {
		t.Fatal(err)
	}
	cfg.Login.Zalo.Enabled = false
	status, out = call(t, s, "PUT", "/v1/admin/settings/auth", admin, authConfigObject(cfg, 1))
	requireStatus(t, 200, status, out)
	if out["config"] == nil {
		t.Fatal(out)
	}
	// The change is persisted and audited.
	stored, err := s.authConfig()
	if err != nil {
		t.Fatal(err)
	}
	if stored.Login.Zalo.Enabled {
		t.Fatal("zalo login must stay disabled after save")
	}
	if stored.Revision != 2 {
		t.Fatalf("revision: %d", stored.Revision)
	}
	tx, err := s.db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	var count int
	if err = tx.QueryRow("SELECT count(*) FROM records WHERE kind='runtime_audit' AND data LIKE '%auth.config.update%'").Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count < 1 {
		t.Fatal("auth.config.update audit event required")
	}
}

func TestAuthConfigRevisionConflict(t *testing.T) {
	s := independentTestServer(t)
	admin := adminToken(t, s)
	cfg, err := s.authConfig()
	if err != nil {
		t.Fatal(err)
	}
	cfg.Login.Google.Enabled = true
	status, out := call(t, s, "PUT", "/v1/admin/settings/auth", admin, authConfigObject(cfg, 99))
	requireStatus(t, 409, status, out)
	if str(out["error"].(map[string]any), "code") != "CONFIG_CONFLICT" {
		t.Fatal(out)
	}
}

// --- Endpoint enforcement against disabled methods ---

func TestDisabledTNRegistrationRejected(t *testing.T) {
	s := independentTestServer(t)
	admin := adminToken(t, s)
	cfg, _ := s.authConfig()
	cfg.Registration.TNAccount.Enabled = false
	status, out := call(t, s, "PUT", "/v1/admin/settings/auth", admin, authConfigObject(cfg, 1))
	requireStatus(t, 200, status, out)

	status, out = call(t, s, "POST", "/v1/auth/register", "", Object{"username": "blocked.user", "password": "registered-password", "device_id": ident(), "device_name": "TN device"})
	requireStatus(t, 403, status, out)
	if str(out["error"].(map[string]any), "code") != "REGISTRATION_DISABLED" {
		t.Fatal(out)
	}
}

func TestDisabledTNLoginRejected(t *testing.T) {
	s := independentTestServer(t)
	admin := adminToken(t, s)
	cfg, _ := s.authConfig()
	cfg.Login.TNAccount.Enabled = false
	status, out := call(t, s, "PUT", "/v1/admin/settings/auth", admin, authConfigObject(cfg, 1))
	requireStatus(t, 200, status, out)

	// Direct API bypass of the Android UI must fail identically.
	reg := Object{"username": "direct.api", "password": "registered-password", "device_id": ident(), "device_name": "TN device"}
	status, out = call(t, s, "POST", "/v1/auth/register", "", reg)
	requireStatus(t, 200, status, out)
	status, out = call(t, s, "POST", "/v1/auth/login", "", Object{"username": "direct.api", "password": "registered-password", "device_id": str(out["device"].(map[string]any), "id"), "device_name": "TN device"})
	requireStatus(t, 403, status, out)
	if str(out["error"].(map[string]any), "code") != "LOGIN_DISABLED" {
		t.Fatal(out)
	}
}

func TestDisabledGuestRejected(t *testing.T) {
	s := independentTestServer(t)
	admin := adminToken(t, s)
	cfg, _ := s.authConfig()
	cfg.Registration.Guest.Enabled = false
	status, out := call(t, s, "PUT", "/v1/admin/settings/auth", admin, authConfigObject(cfg, 1))
	requireStatus(t, 200, status, out)
	status, out = call(t, s, "POST", "/v1/auth/guest", "", Object{"device_id": ident(), "device_name": "Blocked guest"})
	requireStatus(t, 403, status, out)
	if str(out["error"].(map[string]any), "code") != "GUEST_DISABLED" {
		t.Fatal(out)
	}
}

// --- Public discovery ---

func TestAuthMethodsPublicDiscoverySanitized(t *testing.T) {
	s := independentTestServer(t)
	status, out := call(t, s, "GET", "/v1/auth/methods", "", nil)
	requireStatus(t, 200, status, out)
	reg, ok := out["registration"].(map[string]any)
	if !ok {
		t.Fatal(out)
	}
	tn, ok := reg["tn_account"].(map[string]any)
	if !ok || tn["enabled"] != true {
		t.Fatal(out)
	}
	// No private material may leak through the public endpoint.
	for _, key := range []string{"secret", "token", "key", "password"} {
		if out[key] != nil {
			t.Fatalf("public discovery leaked %s", key)
		}
	}
}

// authConfigObject serializes the config with a base revision for PUT bodies.
func authConfigObject(cfg AuthConfig, revision int) Object {
	return Object{"revision": revision, "config": Object{
		"registration": Object{
			"tn_account": Object{"enabled": cfg.Registration.TNAccount.Enabled, "email_required": cfg.Registration.TNAccount.EmailRequired, "email_verification_required": cfg.Registration.TNAccount.EmailVerificationRequired},
			"google":     Object{"enabled": cfg.Registration.Google.Enabled},
			"zalo":       Object{"enabled": cfg.Registration.Zalo.Enabled},
			"guest":      Object{"enabled": cfg.Registration.Guest.Enabled},
		},
		"login": Object{
			"tn_account": Object{"enabled": cfg.Login.TNAccount.Enabled, "identifier": cfg.Login.TNAccount.Identifier},
			"google":     Object{"enabled": cfg.Login.Google.Enabled},
			"zalo":       Object{"enabled": cfg.Login.Zalo.Enabled},
		},
		"email": Object{"verification_expiry_minutes": cfg.Email.VerificationExpiryMinutes, "max_resend_per_hour": cfg.Email.MaxResendPerHour},
	}}
}
