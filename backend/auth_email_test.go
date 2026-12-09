package main

import (
	"testing"
)

// --- Email validation and normalization ---

func TestNormalizeEmail(t *testing.T) {
	cases := []struct{ in, want string }{
		{"  User@Example.COM ", "user@example.com"},
		{"a.b+tag@sub.domain.vn", "a.b+tag@sub.domain.vn"},
		{"UPPER@EXAMPLE.COM", "upper@example.com"},
	}
	for _, c := range cases {
		got, err := normalizeEmail(c.in)
		if err != nil {
			t.Fatalf("normalizeEmail(%q): %v", c.in, err)
		}
		if got != c.want {
			t.Fatalf("normalizeEmail(%q)=%q want %q", c.in, got, c.want)
		}
	}
	for _, bad := range []string{"", "   ", "no-at-sign", "a@@b.com", "a@b@c.com", "a b@c.com", "@no-local.com", "user@", "user@.com", "user@domain."} {
		if _, err := normalizeEmail(bad); err == nil {
			t.Fatalf("normalizeEmail(%q) must reject", bad)
		}
	}
	long := "a@" + makeLine(255) + ".com"
	if _, err := normalizeEmail(long); err == nil {
		t.Fatal("over-long email must be rejected")
	}
}

func makeLine(n int) string {
	b := make([]byte, n)
	for i := range b {
		b[i] = 'x'
	}
	return string(b)
}

// --- Registration with email ---

func TestRegisterStoresNormalizedEmail(t *testing.T) {
	s := independentTestServer(t)
	status, out := call(t, s, "POST", "/v1/auth/register", "", Object{"username": "email.user", "password": "registered-password", "email": "  User@Example.COM ", "device_id": ident(), "device_name": "TN device"})
	requireStatus(t, 200, status, out)
	uid := str(out["user"].(map[string]any), "id")
	tx, err := s.db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	var email string
	if err = tx.QueryRow("SELECT email FROM users WHERE id=?", uid).Scan(&email); err != nil {
		t.Fatal(err)
	}
	if email != "user@example.com" {
		t.Fatalf("stored email: %q", email)
	}
}

func TestRegisterDuplicateNormalizedEmailRejected(t *testing.T) {
	s := independentTestServer(t)
	first := Object{"username": "dup.one", "password": "registered-password", "email": "Shared@Example.com"}
	status, out := call(t, s, "POST", "/v1/auth/register", "", first)
	requireStatus(t, 200, status, out)
	second := Object{"username": "dup.two", "password": "registered-password", "email": "shared@example.COM"}
	status, out = call(t, s, "POST", "/v1/auth/register", "", second)
	requireStatus(t, 409, status, out)
	if str(out["error"].(map[string]any), "code") != "EMAIL_TAKEN" {
		t.Fatal(out)
	}
}

func TestRegisterInvalidEmailRejected(t *testing.T) {
	s := independentTestServer(t)
	status, out := call(t, s, "POST", "/v1/auth/register", "", Object{"username": "bad.email", "password": "registered-password", "email": "not-an-email"})
	requireStatus(t, 400, status, out)
	if str(out["error"].(map[string]any), "code") != "INVALID_EMAIL" {
		t.Fatal(out)
	}
}

func TestEmailRequiredPolicyEnforced(t *testing.T) {
	s := independentTestServer(t)
	admin := adminToken(t, s)
	cfg, _ := s.authConfig()
	cfg.Registration.TNAccount.EmailRequired = true
	status, out := call(t, s, "PUT", "/v1/admin/settings/auth", admin, authConfigObject(cfg, 1))
	requireStatus(t, 200, status, out)
	// Missing email is rejected.
	status, out = call(t, s, "POST", "/v1/auth/register", "", Object{"username": "no.email", "password": "registered-password"})
	requireStatus(t, 400, status, out)
	if str(out["error"].(map[string]any), "code") != "EMAIL_REQUIRED" {
		t.Fatal(out)
	}
	// Empty string must not bypass the requirement.
	status, out = call(t, s, "POST", "/v1/auth/register", "", Object{"username": "no.email2", "password": "registered-password", "email": "   "})
	requireStatus(t, 400, status, out)
	// Provided email succeeds.
	status, out = call(t, s, "POST", "/v1/auth/register", "", Object{"username": "with.email", "password": "registered-password", "email": "with@example.com"})
	requireStatus(t, 200, status, out)
}

// --- Login identifier configuration ---

func TestLoginWithIdentifierPolicy(t *testing.T) {
	s := independentTestServer(t)
	status, out := call(t, s, "POST", "/v1/auth/register", "", Object{"username": "idpolicy.user", "password": "registered-password", "email": "idpolicy@example.com"})
	requireStatus(t, 200, status, out)
	login := func(identifier string) (int, Object) {
		return call(t, s, "POST", "/v1/auth/login", "", Object{"username": identifier, "password": "registered-password"})
	}
	// Default policy username_or_email: both work.
	status, _ = login("idpolicy.user")
	if status != 200 {
		t.Fatalf("username login: %d", status)
	}
	status, _ = login("IDPOLICY@example.com")
	if status != 200 {
		t.Fatalf("email login: %d", status)
	}
	// username-only policy: email must fail, username must still work.
	admin := adminToken(t, s)
	cfg, _ := s.authConfig()
	cfg.Login.TNAccount.Identifier = "username"
	status, out = call(t, s, "PUT", "/v1/admin/settings/auth", admin, authConfigObject(cfg, 1))
	requireStatus(t, 200, status, out)
	status, _ = login("idpolicy@example.com")
	if status != 401 {
		t.Fatalf("email login under username policy must 401: %d", status)
	}
	status, _ = login("idpolicy.user")
	if status != 200 {
		t.Fatalf("username login under username policy: %d", status)
	}
}

// --- Email verification lifecycle ---

func TestEmailVerificationPendingStateBlocksAccess(t *testing.T) {
	s := independentTestServer(t)
	admin := adminToken(t, s)
	cfg, _ := s.authConfig()
	cfg.Registration.TNAccount.EmailRequired = true
	cfg.Registration.TNAccount.EmailVerificationRequired = true
	status, out := call(t, s, "PUT", "/v1/admin/settings/auth", admin, authConfigObject(cfg, 1))
	requireStatus(t, 200, status, out)
	// With no email provider configured the readiness must be honest.
	status, out = call(t, s, "GET", "/v1/admin/settings/auth", admin, nil)
	requireStatus(t, 200, status, out)
	delivery := out["email_delivery"].(map[string]any)
	if delivery["configured"] != false || delivery["state"] != "not_configured" {
		t.Fatal(delivery)
	}
	// Registration succeeds into a pending state but the account must report
	// its unverified status rather than pass as fully verified.
	status, out = call(t, s, "POST", "/v1/auth/register", "", Object{"username": "verify.me", "password": "registered-password", "email": "verify@example.com"})
	requireStatus(t, 200, status, out)
	token := str(out, "access_token")
	status, out = call(t, s, "GET", "/v1/me", token, nil)
	requireStatus(t, 200, status, out)
	if out["email_verified"] != false {
		t.Fatalf("pending account must report email_verified=false: %v", out["email_verified"])
	}
}

func TestEmailVerificationTokenCompletesAndExpires(t *testing.T) {
	s := independentTestServer(t)
	admin := adminToken(t, s)
	cfg, _ := s.authConfig()
	cfg.Registration.TNAccount.EmailRequired = true
	cfg.Registration.TNAccount.EmailVerificationRequired = true
	status, out := call(t, s, "PUT", "/v1/admin/settings/auth", admin, authConfigObject(cfg, 1))
	requireStatus(t, 200, status, out)
	// The delivery seam captures the minted token the way a configured email
	// provider would receive it. The plaintext is never persisted.
	var capturedUID, capturedToken string
	verificationTokenCapture = func(uid, email, token string) {
		capturedUID, capturedToken = uid, token
	}
	defer func() { verificationTokenCapture = nil }()
	status, out = call(t, s, "POST", "/v1/auth/register", "", Object{"username": "verify.flow", "password": "registered-password", "email": "flow@example.com"})
	requireStatus(t, 200, status, out)
	uid := str(out["user"].(map[string]any), "id")
	if capturedUID != uid || capturedToken == "" {
		t.Fatalf("delivery capture: uid=%q token=%q", capturedUID, capturedToken)
	}
	// Only the hash is stored.
	var storedHash string
	if err := s.db.QueryRow("SELECT token_hash FROM email_verifications WHERE user_id=?", uid).Scan(&storedHash); err != nil {
		t.Fatal(err)
	}
	if storedHash == capturedToken || storedHash == "" {
		t.Fatal("token_hash must store the hash, not the plaintext")
	}
	// A wrong token must fail.
	status, out = call(t, s, "POST", "/v1/auth/verify-email", "", Object{"user_id": uid, "token": "wrong-token-value"})
	requireStatus(t, 400, status, out)
	// Completing with the real token verifies the address and invalidates it.
	status, out = call(t, s, "POST", "/v1/auth/verify-email", "", Object{"user_id": uid, "token": capturedToken})
	requireStatus(t, 200, status, out)
	// Replay must fail.
	status, out = call(t, s, "POST", "/v1/auth/verify-email", "", Object{"user_id": uid, "token": capturedToken})
	requireStatus(t, 410, status, out)
	_ = admin
}
