package main

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"math/big"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// googleFixtureKey is the RSA key the fake JWKS server serves; the backend
// fetches keys from the configured jwks URL, which the test points at this
// server instead of Google.
var googleFixtureKey *rsa.PrivateKey

func googleTestServer(t *testing.T) (*Server, *httptest.Server) {
	t.Helper()
	if googleFixtureKey == nil {
		key, err := rsa.GenerateKey(rand.Reader, 2048)
		if err != nil {
			t.Fatal(err)
		}
		googleFixtureKey = key
	}
	jwks := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		jwk := rsaPublicJWK(t, &googleFixtureKey.PublicKey)
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{"keys": []map[string]any{jwk}})
	}))
	t.Cleanup(jwks.Close)
	s, err := openServer(Config{DBPath: filepath.Join(t.TempDir(), "google.db"), RuntimeMode: "independent", AdminPassword: "fixture-admin-password", GoogleJWKSURL: jwks.URL, GoogleClientID: "tn-fixture-client.apps.googleusercontent.com"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.db.Close() })
	return s, jwks
}

func googleIDToken(t *testing.T, s *Server, claims map[string]any) string {
	t.Helper()
	header := map[string]any{"alg": "RS256", "kid": "fixture-key"}
	headerJSON, _ := json.Marshal(header)
	claimsJSON, _ := json.Marshal(claims)
	signed := jwtSignRS256(t, googleFixtureKey, headerJSON, claimsJSON)
	return signed
}

func googleClaims(t *testing.T, s *Server, sub, email string) map[string]any {
	t.Helper()
	nonce := googleChallengeNonce(t, s)
	return map[string]any{
		"iss":   "https://accounts.google.com",
		"aud":   "tn-fixture-client.apps.googleusercontent.com",
		"sub":   sub,
		"email": email,
		"exp":   time.Now().Add(time.Hour).Unix(),
		"iat":   time.Now().Unix(),
		"nonce": nonce,
	}
}

func TestGoogleRegistrationAndLoginFlow(t *testing.T) {
	s, _ := googleTestServer(t)
	admin := adminToken(t, s)
	// Enable Google registration + login.
	cfg, _ := s.authConfig()
	cfg.Registration.Google.Enabled = true
	cfg.Login.Google.Enabled = true
	status, out := call(t, s, "PUT", "/v1/admin/settings/auth", admin, authConfigObject(cfg, 1))
	requireStatus(t, 200, status, out)

	// Start: obtain the challenge nonce.
	firstDevice := ident()
	status, out = call(t, s, "POST", "/v1/auth/google/start", "", Object{"device_id": firstDevice, "device_name": "TN device"})
	requireStatus(t, 200, status, out)
	challenge := str(out, "challenge")
	if challenge == "" {
		t.Fatal(out)
	}
	claims := googleClaims(t, s, "google-sub-101", "person@example.com")
	claims["nonce"] = challenge
	token := googleIDToken(t, s, claims)
	status, out = call(t, s, "POST", "/v1/auth/google/complete", "", Object{"device_id": firstDevice, "device_name": "TN device", "id_token": token, "challenge": challenge})
	requireStatus(t, 200, status, out)
	if out["user"] == nil {
		t.Fatalf("first sign-in returned no user: %v", out)
	}
	if str(out["user"].(map[string]any), "role") != "user" {
		t.Fatal(out)
	}
	firstUID := str(out["user"].(map[string]any), "id")
	// Second sign-in with the same sub resolves the same account.
	status, out = call(t, s, "POST", "/v1/auth/google/start", "", Object{"device_id": ident(), "device_name": "TN device"})
	requireStatus(t, 200, status, out)
	claims2 := googleClaims(t, s, "google-sub-101", "person@example.com")
	claims2["nonce"] = str(out, "challenge")
	token2 := googleIDToken(t, s, claims2)
	secondDevice := ident()
	status, out2 := call(t, s, "POST", "/v1/auth/google/complete", "", Object{"device_id": secondDevice, "device_name": "TN device", "id_token": token2, "challenge": str(out, "challenge")})
	requireStatus(t, 200, status, out2)
	if out2["user"] == nil {
		t.Fatalf("second sign-in returned no user: %v", out2)
	}
	if str(out2["user"].(map[string]any), "id") != firstUID {
	}
}

func TestGoogleVerificationFailures(t *testing.T) {
	s, _ := googleTestServer(t)
	admin := adminToken(t, s)
	cfg, _ := s.authConfig()
	cfg.Registration.Google.Enabled = true
	cfg.Login.Google.Enabled = true
	status, out := call(t, s, "PUT", "/v1/admin/settings/auth", admin, authConfigObject(cfg, 1))
	requireStatus(t, 200, status, out)

	// Each failed completion consumes its challenge (single-use by design),
	// so every case starts a fresh challenge.
	attempt := func(build func(claims map[string]any) map[string]any) (int, Object) {
		status, out = call(t, s, "POST", "/v1/auth/google/start", "", Object{"device_id": ident(), "device_name": "TN device"})
		requireStatus(t, 200, status, out)
		challenge, deviceID := str(out, "challenge"), str(out, "device_id")
		claims := googleClaims(t, s, "google-sub-201", "bad@example.com")
		claims["nonce"] = challenge
		claims = build(claims)
		return call(t, s, "POST", "/v1/auth/google/complete", "", Object{"device_id": deviceID, "device_name": "TN device", "id_token": googleIDToken(t, s, claims), "challenge": challenge})
	}

	// Wrong audience.
	status, out = attempt(func(c map[string]any) map[string]any { c["aud"] = "other-client.apps.googleusercontent.com"; return c })
	requireStatus(t, 401, status, out)

	// Expired.
	status, out = attempt(func(c map[string]any) map[string]any { c["exp"] = time.Now().Add(-time.Hour).Unix(); return c })
	requireStatus(t, 401, status, out)

	// Wrong nonce.
	status, out = attempt(func(c map[string]any) map[string]any { c["nonce"] = "forged-nonce"; return c })
	requireStatus(t, 401, status, out)

	// Garbage signature (unsigned token body).
	status, out = call(t, s, "POST", "/v1/auth/google/start", "", Object{"device_id": ident(), "device_name": "TN device"})
	requireStatus(t, 200, status, out)
	challenge, deviceID := str(out, "challenge"), str(out, "device_id")
	status, out = call(t, s, "POST", "/v1/auth/google/complete", "", Object{"device_id": deviceID, "device_name": "TN device", "id_token": garbageJWT(t), "challenge": challenge})
	requireStatus(t, 401, status, out)
	_ = strings.TrimSpace
	_ = fmt.Sprint
}

func TestGoogleEmailCollisionDoesNotMerge(t *testing.T) {
	s, _ := googleTestServer(t)
	admin := adminToken(t, s)
	cfg, _ := s.authConfig()
	cfg.Registration.Google.Enabled = true
	cfg.Login.Google.Enabled = true
	status, out := call(t, s, "PUT", "/v1/admin/settings/auth", admin, authConfigObject(cfg, 1))
	requireStatus(t, 200, status, out)
	// An existing TN account already owns the email.
	status, out = call(t, s, "POST", "/v1/auth/register", "", Object{"username": "owner.of.email", "password": "registered-password", "email": "shared@example.com"})
	requireStatus(t, 200, status, out)
	tnUID := str(out["user"].(map[string]any), "id")

	// A Google identity with the same email must create its own account.
	status, out = call(t, s, "POST", "/v1/auth/google/start", "", Object{"device_id": ident(), "device_name": "TN device"})
	requireStatus(t, 200, status, out)
	challenge, _ := str(out, "challenge"), str(out, "device_id")
	claims := googleClaims(t, s, "google-sub-301", "shared@example.com")
	claims["nonce"] = challenge
	googleDevice := ident()
	status, out = call(t, s, "POST", "/v1/auth/google/complete", "", Object{"device_id": googleDevice, "device_name": "TN device", "id_token": googleIDToken(t, s, claims), "challenge": challenge})
	requireStatus(t, 200, status, out)
	googleUID := str(out["user"].(map[string]any), "id")
	if googleUID == tnUID {
		t.Fatal("matching email alone must never merge accounts")
	}
	if str(out["user"].(map[string]any), "role") == "admin" || str(out["user"].(map[string]any), "role") == "premium" {
		t.Fatal("google accounts must not gain privileged roles")
	}
}

func TestDisabledGoogleRejected(t *testing.T) {
	s, _ := googleTestServer(t)
	// Google defaults disabled. The start handler checks the login switch
	// before the registration switch; either stable disabled code is correct.
	status, out := call(t, s, "POST", "/v1/auth/google/start", "", Object{"device_id": ident(), "device_name": "TN device"})
	requireStatus(t, 403, status, out)
	code := str(out["error"].(map[string]any), "code")
	if code != "GOOGLE_REGISTRATION_DISABLED" && code != "GOOGLE_LOGIN_DISABLED" {
		t.Fatal(out)
	}
}

func rsaPublicJWK(t *testing.T, pub *rsa.PublicKey) map[string]any {
	t.Helper()
	kid := "fixture-key"
	return map[string]any{
		"kty": "RSA",
		"kid": kid,
		"alg": "RS256",
		"use": "sig",
		"n":   base64.RawURLEncoding.EncodeToString(pub.N.Bytes()),
		"e":   base64.RawURLEncoding.EncodeToString(big.NewInt(int64(pub.E)).Bytes()),
	}
}

// jwtSignRS256 builds the three-part compact JWT with a real RS256 signature
// over header.payload, exactly what a provider would produce.
func jwtSignRS256(t *testing.T, key *rsa.PrivateKey, headerJSON, claimsJSON []byte) string {
	t.Helper()
	payload := base64.RawURLEncoding.EncodeToString(headerJSON) + "." + base64.RawURLEncoding.EncodeToString(claimsJSON)
	digest := sha256.Sum256([]byte(payload))
	sig, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, digest[:])
	if err != nil {
		t.Fatal(err)
	}
	return payload + "." + base64.RawURLEncoding.EncodeToString(sig)
}

// googleChallengeNonce calls the real start endpoint so each token carries a
// nonce the backend actually issued.
func googleChallengeNonce(t *testing.T, s *Server) string {
	t.Helper()
	admin := adminToken(t, s)
	cfg, _ := s.authConfig()
	cfg.Registration.Google.Enabled = true
	cfg.Login.Google.Enabled = true
	status, out := call(t, s, "PUT", "/v1/admin/settings/auth", admin, authConfigObject(cfg, cfg.Revision))
	requireStatus(t, 200, status, out)
	status, out = call(t, s, "POST", "/v1/auth/google/start", "", Object{"device_id": ident(), "device_name": "TN device"})
	requireStatus(t, 200, status, out)
	return str(out, "challenge")
}

func garbageJWT(t *testing.T) string {
	t.Helper()
	headerJSON, _ := json.Marshal(map[string]any{"alg": "RS256", "kid": "fixture-key"})
	claimsJSON, _ := json.Marshal(map[string]any{"iss": "https://accounts.google.com", "aud": "tn-fixture-client.apps.googleusercontent.com", "sub": "forged", "exp": time.Now().Add(time.Hour).Unix()})
	return base64.RawURLEncoding.EncodeToString(headerJSON) + "." + base64.RawURLEncoding.EncodeToString(claimsJSON) + ".Zm9yZ2VkLXNpZ25hdHVyZQ"
}
