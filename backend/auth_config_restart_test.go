package main

import (
	"testing"
)

// The auth configuration must survive a server restart: an administrator who
// disables a method must not find it silently re-enabled by a process restart,
// and the audit trail must keep its recorded changes.
func TestAuthConfigPersistsAcrossRestart(t *testing.T) {
	s := independentTestServer(t)
	admin := adminToken(t, s)
	cfg, _ := s.authConfig()
	cfg.Registration.TNAccount.EmailRequired = true
	cfg.Registration.Guest.Enabled = false
	cfg.Login.TNAccount.Identifier = "email"
	cfg.Email.MaxResendPerHour = 7
	status, out := call(t, s, "PUT", "/v1/admin/settings/auth", admin, authConfigObject(cfg, 1))
	requireStatus(t, 200, status, out)

	restarted, err := openServer(s.cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer restarted.db.Close()
	loaded, err := restarted.authConfig()
	if err != nil {
		t.Fatal(err)
	}
	if !loaded.Registration.TNAccount.EmailRequired || loaded.Registration.Guest.Enabled || loaded.Login.TNAccount.Identifier != "email" || loaded.Email.MaxResendPerHour != 7 {
		t.Fatalf("auth config did not survive restart: %+v", loaded)
	}
	// The revision must keep increasing across restarts, not reset to 1.
	if loaded.Revision != 2 {
		t.Fatalf("revision after restart: %d", loaded.Revision)
	}
}
