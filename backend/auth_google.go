package main

import (
	"crypto"
	cryptoRand "crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"strings"
	"sync"
	"time"
)

// googleIssuer is the only issuer accepted for Google ID tokens. Tokens
// from any other issuer are rejected before any other check runs.
const googleIssuer = "https://accounts.google.com"

// jwkCache caches the provider's published signing keys per JWKS URL so every
// sign-in does not re-fetch them. Entries expire after one hour and are
// refreshed on an unknown kid.
type jwkCache struct {
	mu       sync.Mutex
	entries  map[string]jwkCacheEntry
	validFor time.Duration
}

type jwkCacheEntry struct {
	keys      map[string]*rsa.PublicKey
	fetchedAt time.Time
}

var googleJWKS = &jwkCache{entries: map[string]jwkCacheEntry{}, validFor: time.Hour}

// fetchJWKS downloads and parses the RSA signing keys published at the JWKS
// endpoint. Malformed entries are skipped; an endpoint with no usable RSA key
// is an error.
func fetchJWKS(url string) (map[string]*rsa.PublicKey, error) {
	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Get(url)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("jwks endpoint returned status %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	var parsed struct {
		Keys []map[string]any `json:"keys"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, err
	}
	keys := map[string]*rsa.PublicKey{}
	for _, k := range parsed.Keys {
		if k["kty"] != "RSA" || k["alg"] != "RS256" {
			continue
		}
		nBytes, err1 := base64.RawURLEncoding.DecodeString(str(k, "n"))
		eBytes, err2 := base64.RawURLEncoding.DecodeString(str(k, "e"))
		if err1 != nil || err2 != nil || len(nBytes) == 0 || len(eBytes) == 0 {
			continue
		}
		pub := &rsa.PublicKey{N: new(big.Int).SetBytes(nBytes), E: int(new(big.Int).SetBytes(eBytes).Int64())}
		if pub.E <= 1 || pub.N.BitLen() < 1024 {
			continue
		}
		kid := str(k, "kid")
		if kid == "" {
			continue
		}
		keys[kid] = pub
	}
	if len(keys) == 0 {
		return nil, errors.New("jwks endpoint published no usable RS256 RSA keys")
	}
	return keys, nil
}

// jwksKey resolves the signing key for kid, refreshing the cache when the kid
// is unknown or the cache has expired.
func (c *jwkCache) key(url, kid string) (*rsa.PublicKey, error) {
	c.mu.Lock()
	entry, ok := c.entries[url]
	if ok && time.Since(entry.fetchedAt) < c.validFor {
		c.mu.Unlock()
		if pub, ok := entry.keys[kid]; ok {
			return pub, nil
		}
		keys, err := fetchJWKS(url)
		if err != nil {
			return nil, err
		}
		c.mu.Lock()
		c.entries[url] = jwkCacheEntry{keys: keys, fetchedAt: time.Now()}
		c.mu.Unlock()
		if pub, ok := keys[kid]; ok {
			return pub, nil
		}
		return nil, fmt.Errorf("unknown signing key %q", kid)
	}
	c.mu.Unlock()
	keys, err := fetchJWKS(url)
	if err != nil {
		return nil, err
	}
	c.mu.Lock()
	c.entries[url] = jwkCacheEntry{keys: keys, fetchedAt: time.Now()}
	c.mu.Unlock()
	pub, ok := keys[kid]
	if !ok {
		return nil, fmt.Errorf("unknown signing key %q", kid)
	}
	return pub, nil
}

// parseJWTHeader decodes only the JOSE header so the algorithm can be checked
// before any signature work happens.
func parseJWTHeader(token string) (Object, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return nil, errors.New("not a compact JWS")
	}
	headerJSON, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return nil, errors.New("undecodable JOSE header")
	}
	var header Object
	if err := json.Unmarshal(headerJSON, &header); err != nil {
		return nil, errors.New("undecodable JOSE header")
	}
	return header, nil
}

// verifyGoogleIDToken validates an untrusted ID token end to end: compact
// shape, RS256 only, JWKS signature, issuer, audience, expiry, and the
// required one-time challenge nonce. It returns the verified claims.
func (s *Server) verifyGoogleIDToken(token, expectedChallenge string) (Object, error) {
	if s.cfg.GoogleJWKSURL == "" || s.cfg.GoogleClientID == "" {
		return nil, problem(503, "GOOGLE_NOT_CONFIGURED", "Google sign-in is not configured on this server")
	}
	header, err := parseJWTHeader(token)
	if err != nil {
		return nil, problem(401, "GOOGLE_TOKEN_INVALID", "The Google ID token is not valid")
	}
	if str(header, "alg") != "RS256" {
		return nil, problem(401, "GOOGLE_TOKEN_INVALID", "The Google ID token must be signed with RS256")
	}
	kid := str(header, "kid")
	pub, err := googleJWKS.key(s.cfg.GoogleJWKSURL, kid)
	if err != nil {
		return nil, problem(401, "GOOGLE_TOKEN_INVALID", "The Google ID token signature could not be verified")
	}
	parts := strings.Split(token, ".")
	signingInput := parts[0] + "." + parts[1]
	sig, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		return nil, problem(401, "GOOGLE_TOKEN_INVALID", "The Google ID token is not valid")
	}
	digest := sha256.Sum256([]byte(signingInput))
	if err := rsa.VerifyPKCS1v15(pub, crypto.SHA256, digest[:], sig); err != nil {
		return nil, problem(401, "GOOGLE_TOKEN_INVALID", "The Google ID token signature could not be verified")
	}
	claimsJSON, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return nil, problem(401, "GOOGLE_TOKEN_INVALID", "The Google ID token is not valid")
	}
	var claims Object
	if err := json.Unmarshal(claimsJSON, &claims); err != nil {
		return nil, problem(401, "GOOGLE_TOKEN_INVALID", "The Google ID token is not valid")
	}
	if str(claims, "iss") != googleIssuer {
		return nil, problem(401, "GOOGLE_TOKEN_INVALID", "The Google ID token issuer is not accepted")
	}
	if !tokenAudienceMatches(claims["aud"], s.cfg.GoogleClientID) {
		return nil, problem(401, "GOOGLE_TOKEN_INVALID", "The Google ID token audience is not this application")
	}
	exp, ok := claims["exp"].(float64)
	if !ok || int64(exp) <= time.Now().Unix() {
		return nil, problem(401, "GOOGLE_TOKEN_EXPIRED", "The Google ID token has expired")
	}
	if expectedChallenge == "" || str(claims, "nonce") != expectedChallenge {
		return nil, problem(401, "GOOGLE_NONCE_MISMATCH", "The Google ID token does not carry the issued challenge")
	}
	if str(claims, "sub") == "" {
		return nil, problem(401, "GOOGLE_TOKEN_INVALID", "The Google ID token carries no subject")
	}
	return claims, nil
}

// tokenAudienceMatches accepts either a string aud or an aud array containing
// the client id, as Google documents for ID tokens issued to
// installed applications.
func tokenAudienceMatches(raw any, clientID string) bool {
	switch v := raw.(type) {
	case string:
		return v == clientID
	case []any:
		for _, item := range v {
			if s, ok := item.(string); ok && s == clientID {
				return true
			}
		}
	}
	return false
}

// googleChallenges stores the single-use nonce issued by /v1/auth/Google/start.
// Every challenge is consumed exactly once, whether completion succeeds or fails.
var googleChallenges = struct {
	sync.Mutex
	pending map[string]time.Time
}{pending: map[string]time.Time{}}

const googleChallengeTTL = 10 * time.Minute

// issueGoogleChallenge mints a fresh one-time nonce bound to a device id.
func (s *Server) issueGoogleChallenge(deviceID string) string {
	b := make([]byte, 32)
	if _, err := cryptoRand.Read(b); err != nil {
		panic(err)
	}
	challenge := base64.RawURLEncoding.EncodeToString(b)
	googleChallenges.Lock()
	googleChallenges.pending[challenge] = time.Now().Add(googleChallengeTTL)
	// Opportunistic sweep of expired challenges so the map cannot grow forever.
	for k, deadline := range googleChallenges.pending {
		if deadline.Before(time.Now()) {
			delete(googleChallenges.pending, k)
		}
	}
	googleChallenges.Unlock()
	return challenge
}

// consumeGoogleChallenge removes and validates a challenge exactly once. A
// second use of the same nonce is rejected as a replay.
func consumeGoogleChallenge(challenge string) error {
	googleChallenges.Lock()
	defer googleChallenges.Unlock()
	deadline, ok := googleChallenges.pending[challenge]
	if !ok {
		return problem(400, "GOOGLE_CHALLENGE_INVALID", "No active Google sign-in challenge exists for this request")
	}
	delete(googleChallenges.pending, challenge)
	if deadline.Before(time.Now()) {
		return problem(400, "GOOGLE_CHALLENGE_INVALID", "The Google sign-in challenge has expired")
	}
	return nil
}

// handleGoogleAuthAPI answers POST /v1/auth/Google/start and
// POST /v1/auth/Google/complete. start issues a one-time challenge the
// client must embed as the ID token nonce; complete verifies the token and
// resolves or creates the account bound to the stable Google sub.
func (s *Server) handleGoogleAuthAPI(w http.ResponseWriter, r *http.Request, p Object) error {
	if r.Method != "POST" {
		return problem(405, "METHOD_NOT_ALLOWED", "POST required")
	}
	switch p["segment"] {
	case "start":
		if e := s.requireLoginMethod("google"); e != nil {
			return e
		}
		m, err := body(r)
		if err != nil {
			return err
		}
		deviceID := str(m, "device_id")
		if deviceID == "" {
			return problem(400, "INVALID_DEVICE", "A device_id is required")
		}
		challenge := s.issueGoogleChallenge(deviceID)
		send(w, 200, Object{"challenge": challenge, "expires_in": int(googleChallengeTTL.Seconds())})
		return nil
	case "complete":
		m, err := body(r)
		if err != nil {
			return err
		}
		challenge := str(m, "challenge")
		if err := consumeGoogleChallenge(challenge); err != nil {
			return err
		}
		claims, err := s.verifyGoogleIDToken(str(m, "id_token"), challenge)
		if err != nil {
			return err
		}
		if e := s.requireRegistrationMethod("google"); e != nil {
			return e
		}
		return s.completeGoogleSignIn(w, r, claims, m)
	default:
		return problem(404, "NOT_FOUND", "Unknown Google auth segment")
	}
}

// completeGoogleSignIn resolves the account for a verified Google sub.
// Identity is the external (Google, sub) pair only: a matching email
// alone never merges accounts. An existing guest can be upgraded in place.
func (s *Server) completeGoogleSignIn(w http.ResponseWriter, r *http.Request, claims Object, m Object) error {
	sub := str(claims, "sub")
	email, emailErr := normalizeEmail(str(claims, "email"))
	if emailErr != nil {
		email = ""
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var uid string
	err = tx.QueryRow("SELECT user_id FROM external_identities WHERE provider=? AND subject=?", "google", sub).Scan(&uid)
	switch {
	case err == nil:
		// Existing identity: log in.
	case errors.Is(err, sql.ErrNoRows):
		// New identity. Upgrade the caller's guest account only when it really
		// is a guest owned by this device; otherwise create a fresh account.
		deviceID := str(m, "device_id")
		var role string
		err = tx.QueryRow("SELECT u.role FROM devices d JOIN users u ON u.id=d.user_id WHERE d.id=?", deviceID).Scan(&role)
		if err == nil && role == "guest" {
			var devUser string
			if err = tx.QueryRow("SELECT user_id FROM devices WHERE id=?", deviceID).Scan(&devUser); err != nil {
				return err
			}
			if _, err = tx.Exec("UPDATE users SET role='user', name=COALESCE(NULLIF(name,''),'Google account') WHERE id=?", devUser); err != nil {
				return err
			}
			uid = devUser
		} else {
			uid = ident()
			if _, err = tx.Exec("INSERT INTO users(id,username,name,role,password_hash,created_at) VALUES(?,?,'Google account','user','',?)", uid, "google:"+sub, now()); err != nil {
				return err
			}
			if did := str(m, "device_id"); did != "" {
				if _, err = tx.Exec("INSERT OR IGNORE INTO devices(id,user_id,name,created_at) VALUES(?,?,?,?)", did, uid, str(m, "device_name"), now()); err != nil {
					return err
				}
			}
		}
		if _, err = tx.Exec("INSERT INTO external_identities(provider,subject,user_id,email,created_at) VALUES(?,?,?,?,?)", "google", sub, uid, email, now()); err != nil {
			return err
		}
	default:
		return err
	}
	// Google accounts carry no local password and never inherit
	// Premium or Admin: the role stays what it was before this call.
	if _, e := s.bindLoginDevice(tx, uid, m); e != nil {
		return e
	}
	tokens, err := s.tokens(tx, uid, str(m, "device_id"), "")
	if err != nil {
		return err
	}
	if err = runtimeAudit(tx, uid, "login_google", Object{"user_id": uid, "provider": "Google"}); err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	send(w, 200, s.hydrateTokens(tokens))
	return nil
}

// rsaPublicKeyFingerprint is reserved for admin diagnostics of configured JWKS
// keys (SHA-256 over the DER-encoded public key).
func rsaPublicKeyFingerprint(pub *rsa.PublicKey) string {
	der, err := x509.MarshalPKIXPublicKey(pub)
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(der)
	return base64.RawURLEncoding.EncodeToString(sum[:8])
}
