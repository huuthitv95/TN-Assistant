package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
)

func TestLegacyNLUPreservesProviderSessionAndClientVoiceWithAccountDeviceIsolation(t *testing.T) {
	s := testServer(t)
	t.Setenv("TEST_NLU_AUTH", "fixture-token")
	t.Setenv("TEST_NLU_DEVICE", "fixture-device-token")
	t.Setenv("TEST_NLU_DEVICE_ID", "fixture-provider-device")
	var mu sync.Mutex
	forms := []url.Values{}
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.ParseForm()
		mu.Lock()
		forms = append(forms, r.PostForm)
		mu.Unlock()
		send(w, 200, Object{"code": 0, "session_key": "fixture-server-session", "directives": []Object{{"action_id": "speech", "action_code": "SpeechSynthesizer", "required": []any{}, "payload": Object{"utter_text": "fixture speech"}}}})
	}))
	defer provider.Close()
	if err := s.saveProviders(Object{"nlu": Object{"mode": "legacy_tn", "url": provider.URL, "token_env": "TEST_NLU_AUTH", "device_token_env": "TEST_NLU_DEVICE", "uid": "42", "options": Object{"device_id_env": "TEST_NLU_DEVICE_ID", "asr_type": "KIKI", "nlu_type": "hybrid_nlu", "micro_source": "unknown", "form_fields": Object{"speaker_id": "5", "token": "legacy-protocol-token"}}}}); err != nil {
		t.Fatal(err)
	}
	first, second := guest(t, s), guest(t, s)
	firstToken, secondToken := str(first, "access_token"), str(second, "access_token")
	request := func(token, id string) {
		t.Helper()
		code, response := call(t, s, "POST", "/v1/assistant/text", token, Object{"text": "fixture command", "mode": "commands", "request_id": id, "conversation_id": "shared-label", "speaker_id": "11", "locations": []Object{{"lat": 10.1, "lon": 106.1}}})
		requireStatus(t, 200, code, response)
		if strings.Contains(jsonText(response), "fixture-server-session") || strings.Contains(jsonText(response), "provider_raw") {
			t.Fatal("assistant response exposed upstream provider fields")
		}
	}
	request(firstToken, "first-command")
	request(firstToken, "second-command")
	request(secondToken, "first-command")
	// A second authenticated device linked to the first user still starts its
	// own provider conversation despite using the same conversation label.
	uid := str(first["user"].(map[string]any), "id")
	did := str(second["device"].(map[string]any), "id")
	s.db.Exec("UPDATE devices SET user_id=? WHERE id=?", uid, did)
	s.db.Exec("UPDATE sessions SET user_id=? WHERE device_id=?", uid, did)
	request(secondToken, "second-device-command")
	code, response := call(t, s, "PUT", "/v1/settings", firstToken, Object{"private_mode": true})
	requireStatus(t, 200, code, response)
	request(firstToken, "private-command")
	mu.Lock()
	defer mu.Unlock()
	for index, form := range forms {
		expectedSession := ""
		if index == 1 {
			expectedSession = "fixture-server-session"
		}
		if form.Get("session_key") != expectedSession {
			t.Fatalf("request %d provider session mismatch %q", index, form.Get("session_key"))
		}
		if form.Get("speaker_id") != "11" || form.Get("token") != "legacy-protocol-token" || form.Get("device_id") != "fixture-provider-device" || form.Get("asr_request_id") == "" {
			t.Fatalf("request %d lost voice, bound device, or request ID", index)
		}
		var locations []Object
		if json.Unmarshal([]byte(form.Get("locations")), &locations) != nil || len(locations) != 1 {
			t.Fatal("locations was not a JSON array")
		}
	}
}

func TestLegacyActionIdentifierCompatibilityGrammar(t *testing.T) {
	valid := []string{
		"a" + strings.Repeat("x", 99),
		"a" + strings.Repeat("x", 100),
		"a" + strings.Repeat("x", 127),
		"provider:action.v1-01_2",
	}
	for _, value := range valid {
		if !legacyActionIdentifier.MatchString(value) {
			t.Fatalf("legacy action identifier rejected valid provider value of length %d: %q", len(value), value)
		}
	}
	for _, value := range []string{"", ".leading", ":leading", "-leading", "_leading", "a" + strings.Repeat("x", 128), "provider action", "provider/action"} {
		if legacyActionIdentifier.MatchString(value) {
			t.Fatalf("legacy action identifier accepted invalid provider value: %q", value)
		}
	}
	for _, value := range []string{"request-id", "a" + strings.Repeat("x", 99), "provider:action", "a" + strings.Repeat("x", 100)} {
		if aiIdentifier.MatchString(value) != (len(value) <= 100 && !strings.Contains(value, ":")) {
			t.Fatalf("request identifier contract changed for %q", value)
		}
	}
}

func TestLegacyActionIdentifierSurvivesNLUProjectionAndRequirements(t *testing.T) {
	actionID := "provider:action.v1_" + strings.Repeat("x", 108)
	input := Object{"code": 0, "directives": []any{
		Object{"action_code": "OpenApp", "action_id": actionID, "required": []any{"prior:action|success"}, "payload": Object{"package_name": "com.example.app"}},
	}}
	result, err := normalizeNLU(input, "legacy_tn")
	if err != nil {
		t.Fatal(err)
	}
	directives := result["directives"].([]Object)
	payload := directives[0]["payload"].(Object)
	if str(payload, "action_id") != actionID || jsonText(payload["required"]) != `["prior:action|success"]` {
		t.Fatal("provider action ID or prerequisite was not preserved")
	}
}

func TestLegacyNLURejectsPresentInvalidActionIDs(t *testing.T) {
	cases := []struct {
		name  string
		value any
	}{
		{"empty", ""},
		{"leading_punctuation", ".leading"},
		{"whitespace", "provider action"},
		{"slash", "provider/action"},
		{"pipe_suffix", "provider:action|success"},
		{"overlong", "a" + strings.Repeat("x", 128)},
		{"non_string", float64(42)},
		{"nested", Object{"action_id": "nested bad"}},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			input := Object{"code": 0, "directives": []any{Object{
				"action_code": "OpenApp", "action_id": test.value,
				"payload": Object{"package_name": "com.example.app"},
			}}}
			if test.name == "nested" {
				input["directives"] = []any{Object{"action_code": "OpenApp", "payload": Object{
					"package_name": "com.example.app", "data": test.value,
				}}}
			}
			if _, err := normalizeNLU(input, "legacy_tn"); err == nil {
				t.Fatal("invalid action ID was accepted")
			}
		})
	}
	valid := Object{"code": 0, "directives": []any{Object{"action_code": "OpenApp", "action_id": "provider:action.v1_01", "payload": Object{"package_name": "com.example.app"}}}}
	if _, err := normalizeNLU(valid, "legacy_tn"); err != nil {
		t.Fatalf("valid colon/dot/underscore action ID rejected: %v", err)
	}
}

func TestGenericNLURejectsActionIDsAtEveryProviderBoundary(t *testing.T) {
	cases := []struct {
		name  string
		input Object
	}{
		{"top_level", Object{"action_id": "provider-action", "directives": []any{Object{"type": "OpenApp", "payload": Object{"package_name": "com.example.app"}}}}},
		{"directive", Object{"directives": []any{Object{"type": "OpenApp", "action_id": "provider-action", "payload": Object{"package_name": "com.example.app"}}}}},
		{"payload", Object{"directives": []any{Object{"type": "OpenApp", "payload": Object{"package_name": "com.example.app", "action_id": "provider-action"}}}}},
		{"nested_callback", Object{"directives": []any{Object{"type": "CallApi", "payload": Object{"pathUrl": "/callback", "data": Object{"callback": Object{"action_id": "provider-action"}}}}}}},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			if _, err := normalizeNLU(test.input, "generic"); err == nil || !strings.Contains(err.Error(), "action identifiers") {
				t.Fatalf("generic action identifier was accepted: %v", err)
			}
		})
	}
	valid := Object{"directives": []any{Object{"type": "OpenApp", "payload": Object{"package_name": "com.example.app"}}}}
	if _, err := normalizeNLU(valid, "generic"); err != nil {
		t.Fatalf("generic directive without action identifier rejected: %v", err)
	}
}

func TestNLUActionSpecificTransportFields(t *testing.T) {
	valid := Object{"directives": []any{Object{"type": "CallApi", "payload": Object{"pathUrl": "/callback", "wait_result": true, "timeout": float64(1000), "payload": Object{"message": "ok"}}}}}
	if _, err := normalizeNLU(valid, "generic"); err != nil {
		t.Fatalf("CallApi transport fields rejected: %v", err)
	}
	for _, typ := range []string{"OpenApp", "SpeechSynthesizer", "MapDirection"} {
		input := Object{"directives": []any{Object{"type": typ, "payload": Object{"pathUrl": "/callback", "timeout": float64(1000), "payload": Object{"secret": "should-not-cross"}}}}}
		if _, err := normalizeNLU(input, "generic"); err == nil || !strings.Contains(err.Error(), "not valid for this action") {
			t.Fatalf("callback transport field crossed into %s: %v", typ, err)
		}
	}
}

func TestNLUPayloadRequiredValidation(t *testing.T) {
	cases := []Object{
		{"required": []any{"bad reference!"}},
		{"required": []any{42}},
	}
	for _, payload := range cases {
		input := Object{"directives": []any{Object{"type": "OpenApp", "payload": payload}}}
		if _, err := normalizeNLU(input, "generic"); err == nil {
			t.Fatalf("malformed payload requirements were accepted: %#v", payload)
		}
	}
}

func TestGenericEmptyNLUIsProviderError(t *testing.T) {
	cases := []Object{
		{"directives": []any{}, "utterance": ""},
		{"directives": []any{Object{"type": "OpenApp", "payload": Object{}}}, "utterance": ""},
	}
	for _, input := range cases {
		if _, err := normalizeNLU(input, "generic"); err == nil || !strings.Contains(err.Error(), "NLU returned") {
			t.Fatalf("generic empty response was not rejected: %v", err)
		}
	}
}

func TestNLUNestedProviderFieldsAreRejected(t *testing.T) {
	input := Object{"code": 0, "directives": []any{Object{"action_code": "MapDirection", "payload": Object{"map": Object{"query": "home", "session_key": "secret"}}}}}
	if _, err := normalizeNLU(input, "legacy_tn"); err == nil {
		t.Fatal("nested provider fields were accepted")
	}
}

func TestNormalizeTrafficCheckRejectsConflictingShapes(t *testing.T) {
	if _, err := normalizeTrafficCheckResponse(Object{"violations": []any{}, "status": "ok"}); err == nil {
		t.Fatal("conflicting traffic response was accepted")
	}
	if _, err := normalizeTrafficCheckResponse(Object{"violations": "not-an-array", "status": "ok"}); err == nil {
		t.Fatal("malformed traffic response was accepted")
	}
}

func TestNLUConditionalFailureSpeechIsNotGlobalUtterance(t *testing.T) {
	var raw Object
	json.Unmarshal([]byte(`{"code":0,"directives":[{"action_code":"SpeechSynthesizerOffline","action_id":"announce","required":[],"payload":{"type":"OPEN_APP_GOOGLE_MAPS"}},{"action_code":"OpenApp","action_id":"open-map","required":[],"payload":{"package_name":"com.google.android.apps.maps"}},{"action_code":"SpeechSynthesizer","action_id":"failed","required":["open-map|fail"],"payload":{"utter_text":"Opening Maps failed"}},{"action_code":"SpeedLimitControl","action_id":"traffic","required":["open-map|success"],"payload":{"package_name":"com.google.android.apps.maps","data":{"enabled":true}}}]}`), &raw)
	result, err := normalizeNLU(raw, "legacy_tn")
	if err != nil {
		t.Fatal(err)
	}
	if str(result, "utterance") != "" {
		t.Fatal("conditional failure was shown as unconditional answer")
	}
	directives := result["directives"].([]Object)
	if len(directives) != 4 || str(directives[2]["payload"].(map[string]any), "utter_text") != "Opening Maps failed" || jsonText(directives[2]["payload"].(map[string]any)["required"]) != `["open-map|fail"]` {
		t.Fatal("conditional speech/order/required metadata was removed")
	}
}

func TestGenericMalformedNLUIsProviderErrorAndLeavesFailedReservation(t *testing.T) {
	cases := []struct {
		name string
		body string
	}{
		{"empty_directives", `{"directives":[]}`},
		{"missing_directives", `{}`},
		{"non_array_directives", `{"directives":"bad"}`},
		{"non_object_directive", `{"directives":[42]}`},
		{"unsupported_type", `{"directives":[{"type":"Unknown","payload":{"text":"x"}}]}`},
		{"malformed_payload", `{"directives":[{"type":"OpenApp","payload":{"required":[42]}}]}`},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			s := testServer(t)
			provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(http.StatusOK)
				_, _ = w.Write([]byte(test.body))
			}))
			t.Cleanup(provider.Close)
			if err := s.saveProviders(Object{"nlu": Object{"mode": "generic", "url": provider.URL}}); err != nil {
				t.Fatal(err)
			}
			account := guest(t, s)
			requestID := "generic-malformed-" + test.name
			status, response := call(t, s, "POST", "/v1/assistant/text", str(account, "access_token"), Object{"text": "fixture malformed generic", "mode": "commands", "request_id": requestID})
			requireStatus(t, 502, status, response)
			if str(response["error"].(map[string]any), "code") == "" {
				t.Fatal("malformed generic response lacked error code")
			}
			var successfulHistory, conversations, failedReservations int
			uid := str(account["user"].(map[string]any), "id")
			if err := s.db.QueryRow("SELECT count(*) FROM records WHERE kind='history' AND owner=?", uid).Scan(&successfulHistory); err != nil {
				t.Fatal(err)
			}
			if err := s.db.QueryRow("SELECT count(*) FROM records WHERE kind='ai_conversation' AND owner=?", uid).Scan(&conversations); err != nil {
				t.Fatal(err)
			}
			if err := s.db.QueryRow("SELECT count(*) FROM records WHERE kind='assistant_request' AND owner=? AND json_extract(data,'$.status')='failed'", uid).Scan(&failedReservations); err != nil {
				t.Fatal(err)
			}
			if successfulHistory != 0 || conversations != 0 || failedReservations != 1 {
				t.Fatalf("malformed generic response persisted unexpected records: history=%d conversations=%d failed=%d", successfulHistory, conversations, failedReservations)
			}
		})
	}
}

func TestLegacyEmptyNLUIsProviderErrorAndCannotBecomeSuccessfulHistory(t *testing.T) {
	s := testServer(t)
	t.Setenv("TEST_NLU_AUTH", "fixture-token")
	t.Setenv("TEST_NLU_DEVICE", "fixture-device-token")
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		send(w, 200, Object{"code": 0, "directives": []Object{}})
	}))
	defer provider.Close()
	s.saveProviders(Object{"nlu": Object{"mode": "legacy_tn", "url": provider.URL, "token_env": "TEST_NLU_AUTH", "device_token_env": "TEST_NLU_DEVICE", "uid": "42"}})
	account := guest(t, s)
	code, response := call(t, s, "POST", "/v1/assistant/text", str(account, "access_token"), Object{"text": "fixture empty reply", "request_id": "empty-response", "mode": "commands"})
	requireStatus(t, 502, code, response)
	if str(response["error"].(map[string]any), "code") != "PROVIDER_EMPTY_RESPONSE" {
		t.Fatal("empty provider response was not identified")
	}
	var count int
	s.db.QueryRow("SELECT count(*) FROM records WHERE kind='history'").Scan(&count)
	if count != 0 {
		t.Fatal("empty provider response was retained as successful history")
	}
}
