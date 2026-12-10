package main

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
)

// AuthConfig is the backend-controlled authentication configuration. It lives
// in records(kind='config', id='auth') following the ai-providers pattern.
// Defaults preserve every pre-existing authentication path.
type AuthConfig struct {
	Revision     int               `json:"revision"`
	Registration AuthRegistration  `json:"registration"`
	Login        AuthLogin         `json:"login"`
	Email        AuthEmailSettings `json:"email"`
}

type AuthRegistration struct {
	TNAccount AuthTNAccountRegistration `json:"tn_account"`
	Google    AuthMethodToggle          `json:"google"`
	Zalo      AuthMethodToggle          `json:"zalo"`
	Guest     AuthMethodToggle          `json:"guest"`
}

type AuthLogin struct {
	TNAccount AuthTNAccountLogin `json:"tn_account"`
	Google    AuthMethodToggle   `json:"google"`
	Zalo      AuthMethodToggle   `json:"zalo"`
}

type AuthTNAccountRegistration struct {
	Enabled                   bool `json:"enabled"`
	EmailRequired             bool `json:"email_required"`
	EmailVerificationRequired bool `json:"email_verification_required"`
}

type AuthTNAccountLogin struct {
	Enabled    bool   `json:"enabled"`
	Identifier string `json:"identifier"` // username | email | username_or_email
}

type AuthMethodToggle struct {
	Enabled bool `json:"enabled"`
}

type AuthEmailSettings struct {
	VerificationExpiryMinutes int `json:"verification_expiry_minutes"`
	MaxResendPerHour          int `json:"max_resend_per_hour"`
}

func defaultAuthConfig() AuthConfig {
	return AuthConfig{
		Revision: 1,
		Registration: AuthRegistration{
			TNAccount: AuthTNAccountRegistration{Enabled: true},
			Google:    AuthMethodToggle{Enabled: false},
			Zalo:      AuthMethodToggle{Enabled: true},
			Guest:     AuthMethodToggle{Enabled: true},
		},
		Login: AuthLogin{
			TNAccount: AuthTNAccountLogin{Enabled: true, Identifier: "username_or_email"},
			Google:    AuthMethodToggle{Enabled: false},
			Zalo:      AuthMethodToggle{Enabled: true},
		},
		Email: AuthEmailSettings{VerificationExpiryMinutes: 1440, MaxResendPerHour: 3},
	}
}

// authConfig loads the persisted configuration or returns defaults. Unknown
// persisted data is discarded in favor of defaults rather than failing startup.
func (s *Server) authConfig() (AuthConfig, error) {
	cfg := defaultAuthConfig()
	row, err := s.record("config", "auth")
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return cfg, nil
		}
		return cfg, err
	}
	if row == nil {
		return cfg, nil
	}
	raw, err := json.Marshal(row)
	if err != nil {
		return cfg, err
	}
	if err = json.Unmarshal(raw, &cfg); err != nil {
		return defaultAuthConfig(), nil
	}
	if cfg.Revision < 1 {
		cfg.Revision = 1
	}
	return cfg, nil
}

// validateAuthConfig enforces the admin-update invariants. Google cannot be
// enabled for login without registration (accounts are created at registration
// time), and guest is registration-only.
func validateAuthConfig(cfg *AuthConfig) error {
	switch cfg.Login.TNAccount.Identifier {
	case "username", "email", "username_or_email":
	default:
		return problem(400, "INVALID_AUTH_CONFIG", "identifier must be username, email or username_or_email")
	}
	if cfg.Email.VerificationExpiryMinutes < 5 || cfg.Email.VerificationExpiryMinutes > 604800 {
		return problem(400, "INVALID_AUTH_CONFIG", "verification_expiry_minutes must be 5..604800")
	}
	if cfg.Email.MaxResendPerHour < 1 || cfg.Email.MaxResendPerHour > 20 {
		return problem(400, "INVALID_AUTH_CONFIG", "max_resend_per_hour must be 1..20")
	}
	if cfg.Login.Google.Enabled && !cfg.Registration.Google.Enabled {
		return problem(400, "INVALID_AUTH_CONFIG", "Google login requires Google registration (accounts are created at registration time)")
	}
	return nil
}

// publicAuthMethods renders the sanitized public view for /v1/auth/methods.
func publicAuthMethods(cfg AuthConfig) Object {
	return Object{
		"revision": cfg.Revision,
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
	}
}

// commitAuthConfig persists the next revision atomically and records the
// audit event in the same transaction.
func (s *Server) commitAuthConfig(next AuthConfig, actor string) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var raw string
	err = tx.QueryRow("SELECT data FROM records WHERE kind='config' AND id='auth'").Scan(&raw)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if raw != "" {
		var current Object
		if err = json.Unmarshal([]byte(raw), &current); err != nil {
			return err
		}
		if integer(current, "revision", 0) != next.Revision-1 {
			return problem(409, "CONFIG_CONFLICT", "Configuration changed before commit")
		}
	}
	_, err = tx.Exec("INSERT INTO records(kind,id,owner,data,created_at) VALUES('config','auth','',?,?) ON CONFLICT(kind,id) DO UPDATE SET data=excluded.data", jsonText(next), now())
	if err != nil {
		return err
	}
	if err = runtimeAudit(tx, actor, "auth.config.update", Object{"revision": next.Revision, "created_at": now()}); err != nil {
		return err
	}
	return tx.Commit()
}

// handleAuthConfigAPI answers GET/PUT /v1/admin/settings/auth (admin-gated by
// the caller in admin.go).
func (s *Server) handleAuthConfigAPI(w http.ResponseWriter, r *http.Request, p *Principal) error {
	switch r.Method {
	case "GET":
		cfg, err := s.authConfig()
		if err != nil {
			return err
		}
		// publicAuthMethods nests revision inside config; expose it at the top
		// level as well because CONTRACT.md documents the revision as part of
		// the GET response and the admin page sends it back on PUT.
		send(w, 200, Object{"revision": cfg.Revision, "config": publicAuthMethods(cfg), "email_delivery": s.emailDeliveryReadiness()})
		return nil
	case "PUT":
		m, err := body(r)
		if err != nil {
			return err
		}
		if len(m) != 2 || m["revision"] == nil || m["config"] == nil {
			return problem(400, "INVALID_AUTH_CONFIG", "Provide exactly revision and config")
		}
		cfgRaw, ok := m["config"].(map[string]any)
		if !ok {
			return problem(400, "INVALID_AUTH_CONFIG", "config must be an object")
		}
		supplied, ok := m["revision"].(float64)
		if !ok || supplied != float64(int(supplied)) || supplied < 1 {
			return problem(400, "INVALID_AUTH_CONFIG", "revision must be a positive integer")
		}
		current, err := s.authConfig()
		if err != nil {
			return err
		}
		if int(supplied) != current.Revision {
			return problem(409, "CONFIG_CONFLICT", "Configuration changed; reload before saving")
		}
		// Start from the current configuration so a partial update keeps
		// existing values instead of zeroing absent groups.
		next := current
		raw, err := json.Marshal(cfgRaw)
		if err != nil {
			return err
		}
		if err = json.Unmarshal(raw, &next); err != nil {
			return problem(400, "INVALID_AUTH_CONFIG", "Unrecognized configuration fields")
		}
		next.Revision = current.Revision + 1
		if err = validateAuthConfig(&next); err != nil {
			return err
		}
		if err = s.commitAuthConfig(next, str(p.User, "id")); err != nil {
			return err
		}
		send(w, 200, Object{"revision": next.Revision, "config": publicAuthMethods(next)})
		return nil
	}
	return problem(405, "METHOD_NOT_ALLOWED", "GET/PUT required")
}

// emailDeliveryReadiness reports the honest state of the verification-email
// provider. It is a stub until a provider is configured; it must never claim
// delivery capability that does not exist.
func (s *Server) emailDeliveryReadiness() Object {
	return Object{"configured": false, "state": "not_configured"}
}

// requireRegistrationMethod enforces the registration configuration for a
// method. Disabled methods must be rejected even for direct API calls.
func (s *Server) requireRegistrationMethod(method string) error {
	cfg, err := s.authConfig()
	if err != nil {
		return err
	}
	return requireRegistrationMethodCfg(cfg, method)
}

// requireRegistrationMethodCfg checks enablement against an already-loaded
// configuration snapshot. It exists because the database pool has a single
// connection: no s.db query may run while a transaction is open.
func requireRegistrationMethodCfg(cfg AuthConfig, method string) error {
	var enabled bool
	switch method {
	case "tn_account":
		enabled = cfg.Registration.TNAccount.Enabled
	case "google":
		enabled = cfg.Registration.Google.Enabled
	case "zalo":
		enabled = cfg.Registration.Zalo.Enabled
	case "guest":
		enabled = cfg.Registration.Guest.Enabled
	default:
		return problem(400, "INVALID_AUTH_METHOD", "Unknown registration method")
	}
	if !enabled {
		return problem(403, methodDisabledCode(method, "REGISTRATION_DISABLED"), "This registration method is disabled by the server configuration")
	}
	return nil
}

// requireLoginMethod enforces the login configuration for a method.
func (s *Server) requireLoginMethod(method string) error {
	cfg, err := s.authConfig()
	if err != nil {
		return err
	}
	return requireLoginMethodCfg(cfg, method)
}

// requireLoginMethodCfg is the transaction-safe variant of requireLoginMethod.
func requireLoginMethodCfg(cfg AuthConfig, method string) error {
	var enabled bool
	switch method {
	case "tn_account":
		enabled = cfg.Login.TNAccount.Enabled
	case "google":
		enabled = cfg.Login.Google.Enabled
	case "zalo":
		enabled = cfg.Login.Zalo.Enabled
	default:
		return problem(400, "INVALID_AUTH_METHOD", "Unknown login method")
	}
	if !enabled {
		return problem(403, methodDisabledCode(method, "LOGIN_DISABLED"), "This login method is disabled by the server configuration")
	}
	return nil
}

// methodDisabledCode gives each disabled method a stable, specific error code
// while keeping the generic fallback codes for unknown methods.
func methodDisabledCode(method, fallback string) string {
	switch method {
	case "tn_account":
		return fallback
	case "google":
		if fallback == "REGISTRATION_DISABLED" {
			return "GOOGLE_REGISTRATION_DISABLED"
		}
		return "GOOGLE_LOGIN_DISABLED"
	case "zalo":
		if fallback == "REGISTRATION_DISABLED" {
			return "ZALO_REGISTRATION_DISABLED"
		}
		return "ZALO_LOGIN_DISABLED"
	case "guest":
		return "GUEST_DISABLED"
	}
	return fallback
}
