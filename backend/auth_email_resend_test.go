package main

import (
	"testing"
)

// Resending a verification email must be rate-limited by the configured
// MaxResendPerHour value using the email_send_log table, and the endpoint must
// be honest about delivery not being configured.
func TestEmailVerificationResendRateLimited(t *testing.T) {
	s := independentTestServer(t)
	admin := adminToken(t, s)
	cfg, _ := s.authConfig()
	cfg.Registration.TNAccount.EmailRequired = true
	cfg.Registration.TNAccount.EmailVerificationRequired = true
	cfg.Email.MaxResendPerHour = 2
	status, out := call(t, s, "PUT", "/v1/admin/settings/auth", admin, authConfigObject(cfg, 1))
	requireStatus(t, 200, status, out)
	var captured int
	verificationTokenCapture = func(uid, email, token string) { captured++ }
	defer func() { verificationTokenCapture = nil }()
	status, out = call(t, s, "POST", "/v1/auth/register", "", Object{"username": "resend.user", "password": "registered-password", "email": "resend@example.com"})
	requireStatus(t, 200, status, out)
	uid := str(out["user"].(map[string]any), "id")
	if captured != 1 {
		t.Fatalf("initial verification must send one email, sent %d", captured)
	}
	// Two resends succeed (the configured hourly limit), the third is refused.
	for i := 0; i < 2; i++ {
		status, out = call(t, s, "POST", "/v1/auth/resend-verification", "", Object{"user_id": uid})
		requireStatus(t, 200, status, out)
	}
	status, out = call(t, s, "POST", "/v1/auth/resend-verification", "", Object{"user_id": uid})
	requireStatus(t, 429, status, out)
	if str(out["error"].(map[string]any), "code") != "RESEND_LIMIT" {
		t.Fatal(out)
	}
	if captured != 3 {
		t.Fatalf("expected exactly 3 deliveries, got %d", captured)
	}
	// The resend endpoint must never pretend delivery happened without a
	// provider: it reports the honest not_configured state.
	adminStatus, adminOut := call(t, s, "GET", "/v1/admin/settings/auth", admin, nil)
	requireStatus(t, 200, adminStatus, adminOut)
	delivery := adminOut["email_delivery"].(map[string]any)
	if delivery["configured"] != false || delivery["state"] != "not_configured" {
		t.Fatal(delivery)
	}
}
