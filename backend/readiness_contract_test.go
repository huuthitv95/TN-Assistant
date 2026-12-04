package main

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

type readinessHealthTransport struct {
	t      *testing.T
	mu     sync.Mutex
	calls  map[string]int
	failed string
}

func (rt *readinessHealthTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	rt.t.Helper()
	if req.Method != http.MethodGet || req.URL.Path != "/health" {
		rt.t.Errorf("unexpected readiness worker request: %s %s", req.Method, req.URL)
		return nil, errors.New("unexpected readiness worker request")
	}
	if req.URL.Host != "127.0.0.1:8091" && req.URL.Host != "127.0.0.1:8092" {
		rt.t.Errorf("unexpected readiness worker host: %s", req.URL.Host)
		return nil, errors.New("unexpected readiness worker host")
	}
	rt.mu.Lock()
	rt.calls[req.URL.Host]++
	rt.mu.Unlock()
	if req.URL.Host == rt.failed {
		return nil, errors.New("fixture worker unavailable")
	}
	return &http.Response{
		StatusCode: http.StatusOK,
		Header:     make(http.Header),
		Body:       io.NopCloser(strings.NewReader(`{"ready":true,"model_loaded":true}`)),
		Request:    req,
	}, nil
}

func installReadinessHealthTransport(t *testing.T, failedHost string) *readinessHealthTransport {
	t.Helper()
	fixture := &readinessHealthTransport{t: t, calls: map[string]int{}, failed: failedHost}
	tnInstallDefaultTransport(t, fixture)
	return fixture
}

func readyResponse(t *testing.T, s *Server) (int, Object, http.Header, string) {
	t.Helper()
	r := httptest.NewRequest(http.MethodGet, "/v1/ready", nil)
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, r)
	var response Object
	if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
		t.Fatalf("readiness response is not JSON: %v; body=%s", err, w.Body.String())
	}
	return w.Code, response, w.Header(), w.Body.String()
}

func assertReadinessHeaders(t *testing.T, headers http.Header) {
	t.Helper()
	if got := headers.Get("Content-Type"); got != "application/json; charset=utf-8" {
		t.Fatalf("Content-Type = %q, want application/json; charset=utf-8", got)
	}
	for _, expected := range []struct{ name, value string }{
		{"Cache-Control", "no-store"},
		{"X-Content-Type-Options", "nosniff"},
		{"Referrer-Policy", "no-referrer"},
	} {
		if got := headers.Get(expected.name); got != expected.value {
			t.Fatalf("%s = %q, want %q", expected.name, got, expected.value)
		}
	}
}

func readinessCheck(t *testing.T, checks Object, kind string) Object {
	t.Helper()
	check, ok := checks[kind].(map[string]any)
	if !ok {
		t.Fatalf("missing %s readiness check: %v", kind, checks)
	}
	return Object(check)
}

func TestIndependentReadinessReadyWithRecentCloudVerification(t *testing.T) {
	s := independentTestServer(t)
	t.Setenv("TN_ASR_PROVIDER", "deepgram")
	t.Setenv("TN_DEEPGRAM_ENABLED", "true")
	t.Setenv("TN_DEEPGRAM_API_KEY", "fixture-deepgram-key")
	t.Setenv("TN_TTS_PROVIDER", "azure")
	t.Setenv("TN_AZURE_SPEECH_KEY", "fixture-azure-key")
	t.Setenv("TN_AZURE_SPEECH_REGION", "southeastasia")
	s.markSpeechProviderSuccess("asr", "deepgram")
	s.markSpeechProviderSuccess("tts", "azure")

	// Cloud verification is persisted; this proves cached readiness aggregation, not live provider inference.
	status, response, headers, _ := readyResponse(t, s)
	requireStatus(t, http.StatusOK, status, response)
	assertReadinessHeaders(t, headers)
	if response["ready"] != true || response["status"] != "ready" {
		t.Fatalf("expected ready response, got %v", response)
	}
	if response["revision"] != float64(1) || response["generation"] != float64(1) {
		t.Fatalf("missing readiness revision/generation: %v", response)
	}
	if dependencies, ok := response["external_dependencies"].([]any); !ok || len(dependencies) != 0 {
		t.Fatalf("unexpected external dependencies: %v", response["external_dependencies"])
	}
	checks, ok := response["checks"].(map[string]any)
	if !ok {
		t.Fatalf("missing readiness checks: %v", response)
	}
	checksObject := Object(checks)
	for _, kind := range []string{"runtime", "database"} {
		check := readinessCheck(t, checksObject, kind)
		if check["healthy"] != true {
			t.Fatalf("expected healthy %s check: %v", kind, check)
		}
	}
	if readinessCheck(t, checksObject, "runtime")["status"] != "independent" {
		t.Fatalf("unexpected runtime check: %v", checksObject["runtime"])
	}
	for _, expected := range []struct {
		kind     string
		provider string
	}{
		{"asr", "deepgram"},
		{"tts", "azure"},
	} {
		check := readinessCheck(t, checksObject, expected.kind)
		if check["healthy"] != true || check["provider"] != expected.provider {
			t.Fatalf("unexpected %s readiness check: %v", expected.kind, check)
		}
	}
}

func TestIndependentReadinessReportsUnavailableWorkers(t *testing.T) {
	s := independentTestServer(t)
	t.Setenv("TN_ASR_PROVIDER", "local")
	t.Setenv("TN_TTS_PROVIDER", "local")
	transport := installReadinessHealthTransport(t, "127.0.0.1:8092")

	status, response, headers, _ := readyResponse(t, s)
	requireStatus(t, http.StatusServiceUnavailable, status, response)
	assertReadinessHeaders(t, headers)
	if response["ready"] != false || response["status"] != "not_ready" {
		t.Fatalf("expected not-ready response, got %v", response)
	}
	if response["revision"] != float64(1) || response["generation"] != float64(1) {
		t.Fatalf("missing readiness revision/generation: %v", response)
	}
	if dependencies, ok := response["external_dependencies"].([]any); !ok || len(dependencies) != 0 {
		t.Fatalf("unexpected external dependencies: %v", response["external_dependencies"])
	}
	checks, ok := response["checks"].(map[string]any)
	if !ok {
		t.Fatalf("missing readiness checks: %v", response)
	}
	checksObject := Object(checks)
	for _, kind := range []string{"runtime", "database"} {
		check := readinessCheck(t, checksObject, kind)
		if check["healthy"] != true {
			t.Fatalf("expected healthy %s check: %v", kind, check)
		}
	}
	for _, kind := range []string{"asr", "tts"} {
		readinessCheck(t, checksObject, kind)
	}
	asr := readinessCheck(t, checksObject, "asr")
	if asr["healthy"] != true || asr["provider"] != "local" || asr["status"] != "ready" {
		t.Fatalf("expected healthy local asr worker: %v", asr)
	}
	tts := readinessCheck(t, checksObject, "tts")
	if tts["healthy"] != false || tts["provider"] != "local" || tts["status"] != "unavailable" {
		t.Fatalf("expected unavailable local tts worker: %v", tts)
	}
	transport.mu.Lock()
	defer transport.mu.Unlock()
	if transport.calls["127.0.0.1:8091"] != 1 || transport.calls["127.0.0.1:8092"] != 1 {
		t.Fatalf("expected one intercepted request per worker, got %v", transport.calls)
	}
}

func TestIndependentReadinessSanitizesPersistedRuntimeConfigError(t *testing.T) {
	s := independentTestServer(t)
	const sentinel = "fixture-runtime-secret"
	raw := `{"runtime_mode":"independent","cost_policy":"free_only","secret":"` + sentinel
	if _, err := s.db.Exec("UPDATE records SET data=? WHERE kind='config' AND id='runtime'", raw); err != nil {
		t.Fatal(err)
	}

	status, response, headers, serialized := readyResponse(t, s)
	requireStatus(t, http.StatusServiceUnavailable, status, response)
	assertReadinessHeaders(t, headers)
	if response["ready"] != false || response["status"] != "not_ready" {
		t.Fatalf("expected sanitized not-ready response, got %v", response)
	}
	checks, ok := response["checks"].(map[string]any)
	if !ok {
		t.Fatalf("missing partial readiness checks: %v", response)
	}
	checksObject := Object(checks)
	runtime := readinessCheck(t, checksObject, "runtime")
	if runtime["healthy"] != true || runtime["status"] != "independent" {
		t.Fatalf("unexpected runtime check: %v", runtime)
	}
	database := readinessCheck(t, checksObject, "database")
	if database["healthy"] != true {
		t.Fatalf("unexpected database check: %v", database)
	}
	for _, field := range []string{"asr", "tts", "revision", "generation", "external_dependencies"} {
		if _, ok := response[field]; ok {
			t.Fatalf("runtime config failure leaked %s field: %v", field, response)
		}
	}
	for _, leaked := range []string{sentinel, "invalid character", "unexpected end of JSON input"} {
		if strings.Contains(serialized, leaked) {
			t.Fatalf("readiness response leaked persisted config error %q: %s", leaked, serialized)
		}
	}
}
