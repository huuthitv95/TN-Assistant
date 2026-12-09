package main

import (
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"errors"
	"net/http"
	"regexp"
	"strings"
	"time"
)

// Email rules are deliberately conservative: one @, non-empty local and
// domain parts, no spaces or control characters, and a bounded total length.
// Domain part requires at least one dot-separated label with a TLD.
var emailLocalPattern = regexp.MustCompile(`^[A-Za-z0-9!#$%&'*+/=?^_` + "`" + `{|}~.-]+$`)
var emailDomainPattern = regexp.MustCompile(`^[A-Za-z0-9-]+(\.[A-Za-z0-9-]+)+$`)

const maxEmailLength = 254

// normalizeEmail trims surrounding whitespace, lower-cases, and validates the
// address. It returns the normalized address for storage and lookup.
func normalizeEmail(raw string) (string, error) {
	email := strings.ToLower(strings.TrimSpace(raw))
	if email == "" {
		return "", errors.New("empty")
	}
	if len(email) > maxEmailLength {
		return "", errors.New("too long")
	}
	if strings.Count(email, "@") != 1 {
		return "", errors.New("structure")
	}
	local, domain, ok := strings.Cut(email, "@")
	if !ok || local == "" || domain == "" {
		return "", errors.New("structure")
	}
	if strings.ContainsAny(email, " \t\r\n\x00") {
		return "", errors.New("structure")
	}
	if strings.HasPrefix(local, ".") || strings.HasSuffix(local, ".") || strings.Contains(local, "..") || !emailLocalPattern.MatchString(local) {
		return "", errors.New("local part")
	}
	if !emailDomainPattern.MatchString(domain) || strings.Contains(domain, "..") || strings.HasPrefix(domain, "-") || strings.HasSuffix(domain, "-") {
		return "", errors.New("domain part")
	}
	return email, nil
}

// registrationEmail resolves the optional email field of a registration
// request against the configured policy. Empty/absent values are permitted
// only when email_required is false; whitespace-only values never bypass it.
func (s *Server) registrationEmail(m Object) (string, bool, error) {
	cfg, err := s.authConfig()
	if err != nil {
		return "", false, err
	}
	raw, supplied := m["email"]
	if !supplied {
		if cfg.Registration.TNAccount.EmailRequired {
			return "", false, problem(400, "EMAIL_REQUIRED", "An email address is required by the server configuration")
		}
		return "", false, nil
	}
	text, ok := raw.(string)
	if !ok {
		return "", false, problem(400, "INVALID_EMAIL", "email must be a string")
	}
	normalized, err := normalizeEmail(text)
	if err != nil {
		if cfg.Registration.TNAccount.EmailRequired && strings.TrimSpace(text) == "" {
			return "", false, problem(400, "EMAIL_REQUIRED", "An email address is required by the server configuration")
		}
		return "", false, problem(400, "INVALID_EMAIL", "The email address is not valid")
	}
	return normalized, cfg.Registration.TNAccount.EmailVerificationRequired, nil
}

// storeRegistrationEmail writes the normalized email inside the caller's
// transaction and enforces uniqueness against the partial unique index. It
// returns EMAIL_TAKEN on a conflicting address.
func storeRegistrationEmail(tx *sql.Tx, uid, email string) error {
	if email == "" {
		return nil
	}
	var existing string
	err := tx.QueryRow("SELECT id FROM users WHERE lower(email)=lower(?) AND id<>?", email, uid).Scan(&existing)
	if err == nil {
		return problem(409, "EMAIL_TAKEN", "Another account already uses this email address")
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if _, err = tx.Exec("UPDATE users SET email=? WHERE id=?", email, uid); err != nil {
		return err
	}
	return nil
}

// authEmailExpiry returns the configured verification-token expiry in minutes.
func (s *Server) authEmailExpiry() int {
	cfg, err := s.authConfig()
	if err != nil {
		return 1440
	}
	return cfg.Email.VerificationExpiryMinutes
}

// verificationTokenCapture is the transactional email-delivery seam. In
// production no provider is configured yet and the hook stays nil, so the
// honest state ("not_configured") is reported instead of pretending delivery.
// A configured provider implementation sets this (or replaces this call site)
// without changing storage or verification logic. Tests use it to receive the
// minted token the way a provider would.
var verificationTokenCapture func(uid, email, token string)

// beginEmailVerification stores only the SHA-256 hash of a cryptographically
// random one-time token with the configured expiry. The plaintext token is
// returned for the delivery step; it is never persisted.
func (s *Server) beginEmailVerification(tx *sql.Tx, uid, email string, expiryMinutes int) (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	token := base64.RawURLEncoding.EncodeToString(buf)
	_, err := tx.Exec("INSERT INTO email_verifications(user_id,email,token_hash,expires_at,attempts,created_at) VALUES(?,?,?,?,0,?) ON CONFLICT(user_id) DO UPDATE SET email=excluded.email,token_hash=excluded.token_hash,expires_at=excluded.expires_at,attempts=0,created_at=excluded.created_at", uid, email, hash(token), time.Now().Add(time.Duration(expiryMinutes)*time.Minute).Unix(), now())
	if err != nil {
		return "", err
	}
	if verificationTokenCapture != nil {
		verificationTokenCapture(uid, email, token)
	}
	return token, nil
}

// resendEmailVerification answers POST /v1/auth/resend-verification. It
// requires a pending verification, enforces the configured hourly resend
// limit through email_send_log, and mints a fresh one-time token only when a
// delivery provider is actually available; without one the honest
// not_configured state is reported rather than pretending delivery.
func (s *Server) resendEmailVerification(w http.ResponseWriter, r *http.Request) error {
	if r.Method != "POST" {
		return problem(405, "METHOD_NOT_ALLOWED", "POST required")
	}
	m, err := body(r)
	if err != nil {
		return err
	}
	uid := str(m, "user_id")
	if uid == "" {
		return problem(400, "INVALID_VERIFICATION", "A user id is required")
	}
	cfg, err := s.authConfig()
	if err != nil {
		return err
	}
	authCfg := cfg
	if verificationTokenCapture == nil {
		// Without a delivery provider a resend cannot actually reach the user.
		return problem(503, "EMAIL_DELIVERY_NOT_CONFIGURED", "No email delivery provider is configured on this server")
	}
	emailExpiryMinutes := authCfg.Email.VerificationExpiryMinutes
	maxPerHour := authCfg.Email.MaxResendPerHour
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var email string
	err = tx.QueryRow("SELECT email FROM email_verifications WHERE user_id=?", uid).Scan(&email)
	if errors.Is(err, sql.ErrNoRows) {
		return problem(410, "VERIFICATION_EXPIRED", "No pending email verification exists for this account")
	}
	if err != nil {
		return err
	}
	var sent int
	err = tx.QueryRow("SELECT count(*) FROM email_send_log WHERE user_id=? AND purpose='verification' AND created_at>?", uid, time.Now().Add(-time.Hour).UnixMilli()).Scan(&sent)
	if err != nil {
		return err
	}
	if sent >= maxPerHour {
		return problem(429, "RESEND_LIMIT", "Too many verification emails requested; try again later")
	}
	if _, err = s.beginEmailVerification(tx, uid, email, emailExpiryMinutes); err != nil {
		return err
	}
	if _, err = tx.Exec("INSERT INTO email_send_log(user_id,purpose,created_at) VALUES(?,?,?)", uid, "verification", time.Now().UnixMilli()); err != nil {
		return err
	}
	if err = runtimeAudit(tx, uid, "verification_resent", Object{"user_id": uid}); err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	send(w, 200, Object{"ok": true, "resent": true})
	return nil
}

// verifyEmailCompletion answers POST /v1/auth/verify-email. It validates the
// token hash and expiry, caps brute-force attempts, marks the address as
// verified only after server-side validation, and deletes the token so replay
// is impossible.
func (s *Server) verifyEmailCompletion(w http.ResponseWriter, r *http.Request) error {
	if r.Method != "POST" {
		return problem(405, "METHOD_NOT_ALLOWED", "POST required")
	}
	m, err := body(r)
	if err != nil {
		return err
	}
	uid, token := str(m, "user_id"), str(m, "token")
	if uid == "" || token == "" || len(token) > 256 {
		return problem(400, "INVALID_VERIFICATION", "A user id and verification token are required")
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var storedHash, email string
	var expiresAt, attempts int64
	err = tx.QueryRow("SELECT token_hash,email,expires_at,attempts FROM email_verifications WHERE user_id=?", uid).Scan(&storedHash, &email, &expiresAt, &attempts)
	if errors.Is(err, sql.ErrNoRows) {
		return problem(410, "VERIFICATION_EXPIRED", "No pending email verification exists for this account")
	}
	if err != nil {
		return err
	}
	if attempts >= 10 {
		return problem(429, "VERIFICATION_ATTEMPTS_EXCEEDED", "Too many verification attempts; request a new email")
	}
	if hash(token) != storedHash {
		if _, err = tx.Exec("UPDATE email_verifications SET attempts=attempts+1 WHERE user_id=?", uid); err != nil {
			return err
		}
		if err = tx.Commit(); err != nil {
			return err
		}
		return problem(400, "INVALID_VERIFICATION", "The verification token is not valid")
	}
	if expiresAt <= time.Now().Unix() {
		if _, err = tx.Exec("DELETE FROM email_verifications WHERE user_id=?", uid); err != nil {
			return err
		}
		if err = tx.Commit(); err != nil {
			return err
		}
		return problem(410, "VERIFICATION_EXPIRED", "The verification link expired; request a new email")
	}
	if _, err = tx.Exec("UPDATE users SET email_verified=1 WHERE id=?", uid); err != nil {
		return err
	}
	if _, err = tx.Exec("DELETE FROM email_verifications WHERE user_id=?", uid); err != nil {
		return err
	}
	if err = runtimeAudit(tx, uid, "email_verified", Object{"user_id": uid}); err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	send(w, 200, Object{"ok": true, "email_verified": true})
	return nil
}
