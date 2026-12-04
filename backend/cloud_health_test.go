package main

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type noHealthNetworkTransport struct{ t *testing.T }

func (transport noHealthNetworkTransport) RoundTrip(*http.Request) (*http.Response, error) {
	transport.t.Error("process health must not make an outbound request")
	return nil, problem(503, "TEST_NETWORK_DISABLED", "network disabled")
}

func TestCloudHealthReportsConfigurationWithoutProbingOrExposingCredentials(t *testing.T) {
	s := independentTestServer(t)
	tnInstallDefaultTransport(t, noHealthNetworkTransport{t})
	t.Setenv("TN_ASR_PROVIDER", "deepgram")
	t.Setenv("TN_TTS_PROVIDER", "azure")
	t.Setenv("TN_DEEPGRAM_API_KEY", "fixture-deepgram-key")
	t.Setenv("TN_AZURE_SPEECH_KEY", "fixture-azure-key")
	t.Setenv("TN_AZURE_SPEECH_REGION", "southeastasia")
	t.Setenv("TN_DEEPGRAM_ENABLED", "false")

	status, response := call(t, s, "GET", "/v1/health", "", nil)
	requireStatus(t, http.StatusOK, status, response)
	providers := response["providers"].(map[string]any)
	asr := providers["asr"].(map[string]any)
	if asr["configured"] != true || asr["provider"] != "deepgram" || asr["enabled"] != false {
		t.Fatalf("ASR configuration must be distinct from activation: %v", asr)
	}
	tts := providers["tts"].(map[string]any)
	if tts["configured"] != true || tts["provider"] != "azure" {
		t.Fatalf("Azure credentials should be configured without inference: %v", tts)
	}
	for _, secret := range []string{"fixture-deepgram-key", "fixture-azure-key", "southeastasia"} {
		if strings.Contains(jsonText(response), secret) {
			t.Fatal("public health exposed provider configuration")
		}
	}
	if response["status"] != "ok" {
		t.Fatalf("process health must remain independent of provider readiness: %v", response)
	}

	t.Setenv("TN_DEEPGRAM_ENABLED", "true")
	t.Setenv("TN_DEEPGRAM_API_KEY", " \t")
	t.Setenv("TN_AZURE_SPEECH_REGION", "invalid/region")
	status, response = call(t, s, "GET", "/v1/health", "", nil)
	requireStatus(t, http.StatusOK, status, response)
	providers = response["providers"].(map[string]any)
	asr = providers["asr"].(map[string]any)
	if asr["configured"] != false || asr["enabled"] != true {
		t.Fatalf("blank key must not be configured even when enabled: %v", asr)
	}
	if providers["tts"].(map[string]any)["configured"] != false {
		t.Fatal("invalid Azure region must not be configured")
	}

	t.Setenv("TN_TTS_PROVIDER", "disabled")
	status, response = call(t, s, "GET", "/v1/health", "", nil)
	requireStatus(t, http.StatusOK, status, response)
	tts = response["providers"].(map[string]any)["tts"].(map[string]any)
	if tts["configured"] != false || tts["provider"] != "disabled" {
		t.Fatalf("disabled TTS must not advertise configured credentials: %v", tts)
	}
}

func TestAdminProvidersRejectsMalformedPersistedConfigurationAndDefaultsWhenMissing(t *testing.T) {
	s := independentTestServer(t)
	admin := adminToken(t, s)
	tnInstallDefaultTransport(t, noHealthNetworkTransport{t})

	const sentinel = "provider-config-secret-sentinel"
	malformed := `{"asr":{"mode":"generic","url":"https://provider.invalid","api_key_env":"` + sentinel + `"}`
	if _, err := s.db.Exec("INSERT INTO records(kind,id,owner,data,created_at) VALUES('config','providers','',?,?) ON CONFLICT(kind,id) DO UPDATE SET data=excluded.data", malformed, now()); err != nil {
		t.Fatal(err)
	}
	status, response := call(t, s, "GET", "/v1/admin/providers", admin, nil)
	requireStatus(t, http.StatusServiceUnavailable, status, response)
	raw := jsonText(response)
	if str(response["error"].(map[string]any), "code") != "PROVIDER_CONFIG_INVALID" {
		t.Fatalf("unexpected provider configuration error: %v", response)
	}
	for _, forbidden := range []string{sentinel, "invalid character", "unexpected end of JSON input", "provider.invalid"} {
		if strings.Contains(raw, forbidden) {
			t.Fatalf("provider configuration response leaked %q: %s", forbidden, raw)
		}
	}

	if _, err := s.db.Exec("DELETE FROM records WHERE kind='config' AND id='providers'"); err != nil {
		t.Fatal(err)
	}
	status, response = call(t, s, "GET", "/v1/admin/providers", admin, nil)
	requireStatus(t, http.StatusOK, status, response)
	for _, kind := range []string{"asr", "nlu", "tts"} {
		provider, ok := response[kind].(map[string]any)
		if !ok || provider["mode"] != "legacy_tn" || provider["configured"] != false {
			t.Fatalf("missing persisted configuration must use the default %s provider: %v", kind, response[kind])
		}
	}
}

func TestProviderCredentialKeyFilteringCoversDatabaseAndFileModes(t *testing.T) {
	admin := ""
	for _, source := range []string{"database", "file"} {
		t.Run(source, func(t *testing.T) {
			s := independentTestServer(t)
			admin = adminToken(t, s)
			if source == "file" {
				s.cfg.ProviderFile = filepath.Join(t.TempDir(), "providers.json")
			}

			for _, key := range []string{"client_secret", "clientSecret", "private_key", "privateKey", "credential", "credentials", "apiToken", "api_token"} {
				sentinel := "provider-secret-" + normalizeProviderKey(key)
				invalid := Object{"nlu": Object{"mode": "generic", "url": "https://provider.invalid/event", "options": Object{"nested": []any{Object{key: sentinel}}}}}
				if source == "file" {
					if err := os.WriteFile(s.cfg.ProviderFile, []byte(jsonText(invalid)), 0600); err != nil {
						t.Fatal(err)
					}
				} else {
					status, response := call(t, s, "PUT", "/v1/admin/providers", admin, invalid)
					requireStatus(t, http.StatusBadRequest, status, response)
					if str(response["error"].(map[string]any), "code") != "SECRET_LITERAL_REJECTED" {
						t.Fatalf("literal credential key %q did not use the write-path rejection: %v", key, response)
					}
					if _, err := s.db.Exec("INSERT INTO records(kind,id,owner,data,created_at) VALUES('config','providers','',?,?) ON CONFLICT(kind,id) DO UPDATE SET data=excluded.data", jsonText(invalid), now()); err != nil {
						t.Fatal(err)
					}
				}
				status, response := call(t, s, "GET", "/v1/admin/providers", admin, nil)
				requireStatus(t, http.StatusServiceUnavailable, status, response)
				if str(response["error"].(map[string]any), "code") != "PROVIDER_CONFIG_INVALID" || strings.Contains(jsonText(response), sentinel) {
					t.Fatalf("literal credential key %q was not safely rejected: %v", key, response)
				}
			}

			valid := Object{"nlu": Object{"mode": "legacy_tn", "url": "https://provider.invalid/event", "token_env": "TN_TEST_PROVIDER_TOKEN", "options": Object{"form_fields": Object{"token": "protocol-value", "header_env": "TN_TEST_PROVIDER_HEADER"}}}}
			t.Setenv("TN_TEST_PROVIDER_TOKEN", "environment-token-sentinel")
			t.Setenv("TN_TEST_PROVIDER_HEADER", "environment-header-sentinel")
			if source == "file" {
				if err := os.WriteFile(s.cfg.ProviderFile, []byte(jsonText(valid)), 0600); err != nil {
					t.Fatal(err)
				}
			} else if _, err := s.db.Exec("INSERT INTO records(kind,id,owner,data,created_at) VALUES('config','providers','',?,?) ON CONFLICT(kind,id) DO UPDATE SET data=excluded.data", jsonText(valid), now()); err != nil {
				t.Fatal(err)
			}
			status, response := call(t, s, "GET", "/v1/admin/providers", admin, nil)
			requireStatus(t, http.StatusOK, status, response)
			raw := jsonText(response)
			if !strings.Contains(raw, "TN_TEST_PROVIDER_TOKEN") || strings.Contains(raw, "environment-token-sentinel") || strings.Contains(raw, "environment-header-sentinel") {
				t.Fatalf("environment references were not preserved safely: %s", raw)
			}
		})
	}
}

func TestProviderConfigurationValidationCoversFilesDatabaseAndAdminWrites(t *testing.T) {
	const querySentinel = "provider-query-secret-sentinel"
	const userinfoSentinel = "provider-userinfo-secret-sentinel"
	invalidURLs := []string{
		"https://provider.invalid/event?api_key=" + querySentinel,
		"https://user:" + userinfoSentinel + "@provider.invalid/event",
		"https://provider.invalid/event#" + querySentinel,
	}
	for _, source := range []string{"database", "file"} {
		t.Run(source, func(t *testing.T) {
			s := independentTestServer(t)
			admin := adminToken(t, s)
			if source == "file" {
				s.cfg.ProviderFile = filepath.Join(t.TempDir(), "providers.json")
			}
			for _, endpoint := range invalidURLs {
				config := Object{"nlu": Object{"mode": "generic", "url": endpoint}}
				if source == "file" {
					if err := os.WriteFile(s.cfg.ProviderFile, []byte(jsonText(config)), 0600); err != nil {
						t.Fatal(err)
					}
				} else if _, err := s.db.Exec("INSERT INTO records(kind,id,owner,data,created_at) VALUES('config','providers','',?,?) ON CONFLICT(kind,id) DO UPDATE SET data=excluded.data", jsonText(config), now()); err != nil {
					t.Fatal(err)
				}
				status, response := call(t, s, "GET", "/v1/admin/providers", admin, nil)
				requireStatus(t, http.StatusServiceUnavailable, status, response)
				raw := jsonText(response)
				if str(response["error"].(map[string]any), "code") != "PROVIDER_CONFIG_INVALID" || strings.Contains(raw, querySentinel) || strings.Contains(raw, userinfoSentinel) || strings.Contains(raw, "provider.invalid") {
					t.Fatalf("unsafe endpoint was accepted or echoed: %s", raw)
				}
			}
		})
	}

	s := independentTestServer(t)
	admin := adminToken(t, s)
	for _, invalid := range []Object{
		{"nlu": Object{"mode": "generic", "url": "https://provider.invalid/event", "token_env": "bad-name"}},
		{"nlu": Object{"mode": "generic", "url": "https://provider.invalid/event", "header_env": Object{"X-Test": ""}}},
		{"nlu": Object{"mode": "generic", "url": "https://provider.invalid/event", "options": Object{"device_id_env": []any{"TOKEN"}}}},
		{"nlu": Object{"mode": "generic", "url": "https://provider.invalid/event", "options": Object{"form-fields": Object{"password": "form-alias-secret"}}}},
		{"nlu": Object{"mode": "generic", "url": "https://provider.invalid/event", "options": Object{"form_fields": Object{"nested": Object{"password": "nested-form-secret"}}}}},
	} {
		status, response := call(t, s, "PUT", "/v1/admin/providers", admin, invalid)
		requireStatus(t, http.StatusBadRequest, status, response)
		raw := jsonText(response)
		if strings.Contains(raw, "bad-name") || strings.Contains(raw, "form-alias-secret") || strings.Contains(raw, "nested-form-secret") || strings.Contains(raw, "password") {
			t.Fatalf("invalid provider details leaked: %s", raw)
		}
	}

	for _, key := range []string{"token", "headers", "header", "client_secret", "private_key", "password"} {
		invalid := Object{"nlu": Object{"mode": "generic", "url": "https://provider.invalid/event", "options": Object{"form_fields": Object{key: "literal-secret"}}}}
		status, response := call(t, s, "PUT", "/v1/admin/providers", admin, invalid)
		requireStatus(t, http.StatusBadRequest, status, response)
		if str(response["error"].(map[string]any), "code") != "SECRET_LITERAL_REJECTED" || strings.Contains(jsonText(response), "literal-secret") {
			t.Fatalf("direct credential form field was accepted or echoed for %s: %s", key, jsonText(response))
		}
	}

	valid := Object{"nlu": Object{"mode": "legacy_tn", "url": "https://provider.invalid/event", "token_env": "TEST_VALID_PROVIDER_TOKEN", "header_env": Object{"X-Test": "TEST_VALID_PROVIDER_HEADER"}, "options": Object{"device_id_env": "TEST_VALID_PROVIDER_DEVICE", "form_fields": Object{"speaker_id": 5, "enabled": true, "empty": nil, "token": "legacy-protocol-token"}}}}
	for _, name := range []string{"TEST_VALID_PROVIDER_TOKEN", "TEST_VALID_PROVIDER_HEADER", "TEST_VALID_PROVIDER_DEVICE"} {
		t.Setenv(name, "environment-secret-sentinel")
	}
	status, response := call(t, s, "PUT", "/v1/admin/providers", admin, valid)
	requireStatus(t, http.StatusOK, status, response)
	raw := jsonText(response)
	if strings.Contains(raw, "environment-secret-sentinel") || !strings.Contains(raw, "TEST_VALID_PROVIDER_TOKEN") {
		t.Fatalf("valid references were not safely preserved: %s", raw)
	}
	for _, secret := range []string{"legacy-protocol-token", "protocol-value", "header-protocol-value", "client-secret-value", "private-key-value"} {
		if strings.Contains(raw, secret) {
			t.Fatalf("sensitive form field was exposed in admin projection: %s", raw)
		}
	}
	if !strings.Contains(raw, providerRedactedValue) || !strings.Contains(raw, "speaker_id") || !strings.Contains(raw, "enabled") {
		t.Fatalf("admin projection did not preserve safe options while masking sensitive fields: %s", raw)
	}
}

func TestCloudHealthPreservesOtherProvidersAndLegacyRuntime(t *testing.T) {
	s := independentTestServer(t)
	t.Setenv("TN_ASR_PROVIDER", "deepgram")
	t.Setenv("TN_DEEPGRAM_API_KEY", "fixture-deepgram-key")
	t.Setenv("TN_TTS_PROVIDER", "disabled")
	t.Setenv("TN_TEST_ZALO_SECRET", "fixture-zalo-secret")
	if err := s.put("config", "providers", "", Object{
		"asr":  Object{"mode": "generic", "url": "https://provider.invalid/asr"},
		"tts":  Object{"mode": "generic", "url": "https://provider.invalid/tts"},
		"nlu":  Object{"mode": "generic", "url": "https://provider.invalid/nlu"},
		"zalo": Object{"mode": "generic", "secret_env": "TN_TEST_ZALO_SECRET", "options": Object{"app_id": "fixture-app", "redirect_uri": "https://tn.invalid/callback"}},
	}); err != nil {
		t.Fatal(err)
	}
	status, response := call(t, s, "GET", "/v1/health", "", nil)
	requireStatus(t, http.StatusOK, status, response)
	providers := response["providers"].(map[string]any)
	for _, kind := range []string{"nlu", "zalo"} {
		if jsonText(providers[kind]) != `{"configured":true}` {
			t.Fatalf("unrelated %s provider changed: %v", kind, providers[kind])
		}
	}
	for _, kind := range []string{"driving", "action_log", "welcome"} {
		if jsonText(providers[kind]) != `{"configured":false}` {
			t.Fatalf("unrelated %s provider changed: %v", kind, providers[kind])
		}
	}

	s.cfg.RuntimeMode = ""
	if _, err := s.db.Exec("DELETE FROM records WHERE kind='config' AND id='runtime'"); err != nil {
		t.Fatal(err)
	}
	status, response = call(t, s, "GET", "/v1/health", "", nil)
	requireStatus(t, http.StatusOK, status, response)
	providers = response["providers"].(map[string]any)
	for _, kind := range []string{"asr", "tts"} {
		if jsonText(providers[kind]) != `{"configured":true}` {
			t.Fatalf("legacy %s provider must keep its prior state: %v", kind, providers[kind])
		}
	}
}
