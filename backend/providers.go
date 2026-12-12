package main

import (
	"bytes"
	"context"
	"crypto/md5"
	"database/sql"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/coder/websocket"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

type Provider struct {
	Mode           string            `json:"mode"`
	URL            string            `json:"url"`
	StreamURL      string            `json:"stream_url,omitempty"`
	TokenEnv       string            `json:"token_env,omitempty"`
	DeviceTokenEnv string            `json:"device_token_env,omitempty"`
	APIKeyEnv      string            `json:"api_key_env,omitempty"`
	SecretEnv      string            `json:"secret_env,omitempty"`
	UID            string            `json:"uid,omitempty"`
	UIDEnv         string            `json:"uid_env,omitempty"`
	ClientAppType  string            `json:"client_app_type,omitempty"`
	Version        string            `json:"version,omitempty"`
	HeaderEnv      map[string]string `json:"header_env,omitempty"`
	Options        Object            `json:"options,omitempty"`
}
type Providers map[string]Provider

func (p Provider) userID() string {
	if p.UIDEnv != "" {
		return os.Getenv(p.UIDEnv)
	}
	return p.UID
}

func (p Provider) configured(kind string) bool {
	if kind == "zalo" {
		return p.Mode == "generic" && strings.TrimSpace(str(p.Options, "app_id")) != "" && str(p.Options, "redirect_uri") != "" && p.SecretEnv != "" && os.Getenv(p.SecretEnv) != ""
	}
	if (kind == "driving" || kind == "action_log" || kind == "welcome") && p.Mode != "legacy_tn" {
		return false
	}
	if p.Mode != "generic" && p.Mode != "legacy_tn" {
		return false
	}
	if p.URL == "" && p.StreamURL == "" {
		return false
	}
	for _, ref := range p.HeaderEnv {
		if os.Getenv(ref) == "" {
			return false
		}
	}
	for _, ref := range []string{p.TokenEnv, p.DeviceTokenEnv, p.APIKeyEnv, p.SecretEnv, p.UIDEnv} {
		if ref != "" && os.Getenv(ref) == "" {
			return false
		}
	}
	if p.Mode == "legacy_tn" {
		switch kind {
		case "asr":
			if p.userID() == "" || p.TokenEnv == "" || os.Getenv(p.TokenEnv) == "" {
				return false
			}
			if p.StreamURL != "" && (p.SecretEnv == "" || os.Getenv(p.SecretEnv) == "") {
				return false
			}
		case "tts":
			if p.APIKeyEnv == "" || p.SecretEnv == "" || os.Getenv(p.APIKeyEnv) == "" || os.Getenv(p.SecretEnv) == "" {
				return false
			}
		case "nlu":
			if p.TokenEnv == "" || p.DeviceTokenEnv == "" || p.userID() == "" {
				return false
			}
		case "driving":
			if p.TokenEnv == "" || p.DeviceTokenEnv == "" || p.SecretEnv == "" || p.userID() == "" || p.ClientAppType == "" || p.Version == "" || os.Getenv(str(p.Options, "device_id_env")) == "" {
				return false
			}
		case "action_log", "welcome":
			if p.TokenEnv == "" || p.DeviceTokenEnv == "" || p.SecretEnv == "" || p.ClientAppType == "" || p.Version == "" || p.userID() == "" || str(p.Options, "owner_user_id") == "" || os.Getenv(str(p.Options, "device_id_env")) == "" {
				return false
			}
		case "zalo":
			return false
		}
	}
	return true
}
func decodeProviderConfig(b []byte) (Providers, error) {
	var rawConfig Object
	if json.Unmarshal(b, &rawConfig) != nil || rawConfig == nil {
		return nil, problem(503, "PROVIDER_CONFIG_INVALID", "Invalid provider configuration JSON")
	}
	if rejectSecrets(rawConfig) {
		return nil, problem(503, "PROVIDER_CONFIG_INVALID", "Provider configuration must use credential environment references, never literal secrets")
	}
	for _, rawProvider := range rawConfig {
		item, ok := rawProvider.(map[string]any)
		if !ok {
			return nil, problem(503, "PROVIDER_CONFIG_INVALID", "Provider configuration entries must be objects")
		}
		if validateProviderObject(item) != nil {
			return nil, problem(503, "PROVIDER_CONFIG_INVALID", "Invalid provider configuration")
		}
	}
	var providers Providers
	if json.Unmarshal(b, &providers) != nil || providers == nil {
		return nil, problem(503, "PROVIDER_CONFIG_INVALID", "Invalid provider configuration JSON")
	}
	return providers, nil
}

// validateProviderEndpoint is shared by persisted/file loading and admin writes.
// Empty endpoints remain valid because configured() supplies the existing
// missing-provider behavior for example and partially configured records.
func validateProviderEndpoint(endpoint string) bool {
	if endpoint == "" {
		return true
	}
	u, err := url.Parse(endpoint)
	if err != nil || u.Opaque != "" || u.Host == "" || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return false
	}
	if u.Scheme == "https" || u.Scheme == "wss" {
		return true
	}
	return (u.Scheme == "http" || u.Scheme == "ws") && providerLocalHost(u.Hostname())
}

func validProviderEnvReference(reference string, allowEmpty bool) bool {
	if reference == "" {
		return allowEmpty
	}
	if reference[0] != '_' && (reference[0] < 'A' || reference[0] > 'Z') && (reference[0] < 'a' || reference[0] > 'z') {
		return false
	}
	for _, r := range reference[1:] {
		if r != '_' && (r < 'A' || r > 'Z') && (r < 'a' || r > 'z') && (r < '0' || r > '9') {
			return false
		}
	}
	return true
}

func validateProviderObject(item map[string]any) error {
	for _, key := range []string{"url", "stream_url"} {
		if value, present := item[key]; present {
			endpoint, ok := value.(string)
			if !ok || !validateProviderEndpoint(endpoint) {
				return errors.New("endpoint")
			}
		}
	}
	for _, key := range []string{"token_env", "device_token_env", "api_key_env", "secret_env", "uid_env"} {
		if value, present := item[key]; present {
			reference, ok := value.(string)
			if !ok || !validProviderEnvReference(reference, true) {
				return errors.New("environment reference")
			}
		}
	}
	if raw, present := item["header_env"]; present {
		headers, ok := raw.(map[string]any)
		if !ok {
			return errors.New("header environment")
		}
		for name, rawReference := range headers {
			reference, ok := rawReference.(string)
			if name == "" || !ok || !validProviderEnvReference(reference, false) {
				return errors.New("header environment")
			}
		}
	}
	if rawOptions, present := item["options"]; present {
		options, ok := rawOptions.(map[string]any)
		if !ok {
			return errors.New("options")
		}
		for _, key := range []string{"device_id_env", "http_uid_env", "http_token_env"} {
			if value, exists := options[key]; exists {
				reference, valid := value.(string)
				if !valid || !validProviderEnvReference(reference, true) {
					return errors.New("option environment reference")
				}
			}
		}
		if rawFields, exists := options["form_fields"]; exists {
			fields, valid := rawFields.(map[string]any)
			if !valid {
				return errors.New("form fields")
			}
			for name, value := range fields {
				if name == "" || strings.ContainsAny(name, "\r\n\x00") {
					return errors.New("form fields")
				}
				switch value.(type) {
				case nil, string, bool, float64:
				default:
					return errors.New("form fields")
				}
			}
		}
	}
	return nil
}

func (s *Server) providers() (Providers, error) {
	p := Providers{}
	if s.cfg.ProviderFile != "" {
		b, e := os.ReadFile(s.cfg.ProviderFile)
		if e != nil {
			return nil, problem(503, "PROVIDER_CONFIG_INVALID", "Cannot read provider configuration file")
		}
		p, e = decodeProviderConfig(b)
		if e != nil {
			return nil, e
		}
	} else {
		m, e := s.record("config", "providers")
		if e != nil {
			if !errors.Is(e, sql.ErrNoRows) {
				return nil, problem(503, "PROVIDER_CONFIG_INVALID", "Invalid persisted provider configuration")
			}
		} else {
			delete(m, "id")
			b, _ := json.Marshal(m)
			p, e = decodeProviderConfig(b)
			if e != nil {
				return nil, e
			}
		}
	}
	// Existing persisted provider files/databases are upgraded in memory before use.
	// New writes accept only the canonical mode.
	for kind, provider := range p {
		if provider.Mode == "legacy_kiki" {
			provider.Mode = "legacy_tn"
			p[kind] = provider
		}
	}
	for _, k := range []string{"asr", "nlu", "tts", "zalo", "traffic", "wake_word", "driving", "action_log", "welcome"} {
		if _, ok := p[k]; !ok {
			p[k] = Provider{Mode: "legacy_tn", URL: "", HeaderEnv: map[string]string{}, Options: Object{}}
		}
	}
	return p, nil
}
func (p Providers) redacted() Object {
	out := Object{}
	for k, v := range p {
		b, _ := json.Marshal(v)
		var m Object
		json.Unmarshal(b, &m)
		redactProviderFormFields(m)
		m["configured"] = v.configured(k)
		out[k] = m
	}
	return out
}

const providerRedactedValue = "[REDACTED]"

// Form fields are a legacy protocol escape hatch and therefore remain
// persisted and forwarded unchanged. Only the administrative read projection
// masks fields whose names can carry credentials or protocol authentication.
func redactProviderFormFields(provider Object) {
	options, ok := provider["options"].(map[string]any)
	if !ok {
		return
	}
	fields, ok := options["form_fields"].(map[string]any)
	if !ok {
		return
	}
	for key, value := range fields {
		normalized := normalizeProviderKey(key)
		if nonEmptyProviderValue(value) && (providerCredentialKey(normalized) || providerProtocolCredentialKey(normalized) || normalized == "header" || providerEnvironmentReferenceKey(normalized) || strings.HasSuffix(normalized, "env")) {
			fields[key] = providerRedactedValue
		}
	}
}
func rejectSecrets(v any) bool {
	return rejectSecretsAt(v, false)
}

func rejectSecretsAt(v any, inFormFields bool) bool {
	return rejectSecretsAtPath(v, inFormFields, false, false)
}

func rejectSecretsAtPath(v any, inFormFields bool, inOptions bool, allowLegacyProtocol bool) bool {
	switch m := v.(type) {
	case map[string]any:
		legacyProtocol := allowLegacyProtocol || strings.EqualFold(str(m, "mode"), "legacy_tn")
		for k, x := range m {
			normalized := normalizeProviderKey(k)
			if providerEnvironmentReferenceKey(k) && !inFormFields {
				continue
			}
			if !inFormFields && providerCredentialKey(normalized) && nonEmptyProviderValue(x) {
				return true
			}
			if !inFormFields && providerProtocolCredentialKey(normalized) && nonEmptyProviderValue(x) {
				return true
			}
			if inFormFields && !isProviderMapOrArray(x) && nonEmptyProviderValue(x) &&
				(providerCredentialKey(normalized) || (!legacyProtocol && providerProtocolCredentialKey(normalized)) || normalized == "header" || (!legacyProtocol && (providerEnvironmentReferenceKey(normalized) || strings.HasSuffix(normalized, "env")))) {
				return true
			}
			childFormFields := (inOptions && k == "form_fields") || (inFormFields && !isProviderMapOrArray(x))
			childOptions := k == "options"
			// Exempt only direct scalar form fields. Nested objects and arrays
			// must be scanned with the normal credential-key rules.
			if rejectSecretsAtPath(x, childFormFields, childOptions, legacyProtocol) {
				return true
			}
		}
	case []any:
		for _, x := range m {
			if rejectSecretsAtPath(x, false, false, allowLegacyProtocol) {
				return true
			}
		}
	}
	return false
}

func isProviderMapOrArray(value any) bool {
	switch value.(type) {
	case map[string]any, []any:
		return true
	default:
		return false
	}
}

func providerEnvironmentReferenceKey(key string) bool {
	switch normalizeProviderKey(key) {
	case "tokenenv", "devicetokenenv", "apikeyenv", "secretenv", "uidenv", "headerenv", "deviceidenv", "httpuidenv", "httptokenenv":
		return true
	default:
		return false
	}
}

func normalizeProviderKey(key string) string {
	var normalized strings.Builder
	for _, r := range strings.ToLower(key) {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			normalized.WriteRune(r)
		}
	}
	return normalized.String()
}

func providerCredentialKey(key string) bool {
	switch key {
	case "secret", "secretkey", "password", "clientsecret", "privatekey", "credential", "credentials", "apikey", "accesstoken", "refreshtoken", "authorization", "authheader", "apitoken":
		return true
	default:
		return false
	}
}

func providerProtocolCredentialKey(key string) bool {
	return key == "token" || key == "devicetoken" || key == "headers"
}

func nonEmptyProviderValue(value any) bool {
	switch value := value.(type) {
	case nil:
		return false
	case string:
		return strings.TrimSpace(value) != ""
	case map[string]any:
		return len(value) > 0
	case []any:
		return len(value) > 0
	default:
		return true
	}
}
func (s *Server) saveProviders(m Object) error {
	if s.cfg.ProviderFile != "" {
		return problem(409, "PROVIDER_FILE_MANAGED", "Providers are managed by TN_PROVIDER_FILE; edit that file locally")
	}
	if rejectSecrets(m) {
		return problem(400, "SECRET_LITERAL_REJECTED", "Use *_env or header_env references; never send literal credentials")
	}
	delete(m, "id")
	allowed := map[string]bool{"asr": true, "nlu": true, "tts": true, "zalo": true, "traffic": true, "wake_word": true, "driving": true, "action_log": true, "welcome": true}
	for k, v := range m {
		if !allowed[k] {
			return problem(400, "INVALID_PROVIDER", "Unknown provider "+k)
		}
		item, ok := v.(map[string]any)
		if !ok {
			return problem(400, "INVALID_PROVIDER", "Provider must be object")
		}
		delete(item, "configured")
		if validateProviderObject(item) != nil {
			return problem(400, "INVALID_PROVIDER", "Invalid provider configuration")
		}
		mode := str(item, "mode")
		if mode != "legacy_tn" && mode != "generic" {
			return problem(400, "INVALID_PROVIDER_MODE", "mode must be legacy_tn or generic")
		}
		for _, key := range []string{"url", "stream_url"} {
			endpoint := str(item, key)
			if endpoint != "" {
				u, e := url.Parse(endpoint)
				if e != nil || u.Host == "" || u.User != nil || (u.Scheme != "https" && u.Scheme != "wss" && !(u.Hostname() == "127.0.0.1" || u.Hostname() == "localhost")) {
					return problem(400, "INVALID_ENDPOINT", "Use HTTPS/WSS provider endpoints; localhost HTTP/WS allowed for fixtures")
				}
				if u.RawQuery != "" || u.Fragment != "" || u.Opaque != "" {
					return problem(400, "ENDPOINT_QUERY_REJECTED", "Configure parameters separately to avoid persisting credential-bearing URLs")
				}
			}
		}
	}
	b, _ := json.Marshal(m)
	var p Providers
	if json.Unmarshal(b, &p) != nil {
		return problem(400, "INVALID_PROVIDER", "Invalid provider shape")
	}
	return s.put("config", "providers", "", m)
}
func (s *Server) requireProvider(kind string) (Provider, error) {
	if s.independentRuntime() && kind != "zalo" {
		return Provider{}, problem(503, "TN_CAPABILITY_UNAVAILABLE", kind+" has no enabled TN-owned implementation")
	}
	p, e := s.providers()
	if e != nil {
		return Provider{}, e
	}
	v := p[kind]
	if !v.configured(kind) {
		return v, problem(503, "PROVIDER_NOT_CONFIGURED", "Configure your own "+kind+" endpoint, protocol, and credential environment references")
	}
	return v, nil
}
func (p Provider) headers() http.Header {
	h := http.Header{}
	for k, ref := range p.HeaderEnv {
		h.Set(k, os.Getenv(ref))
	}
	if p.Mode == "generic" && p.TokenEnv != "" {
		h.Set("Authorization", "Bearer "+os.Getenv(p.TokenEnv))
	}
	return h
}
func providerRequest(ctx context.Context, p Provider, contentType string, data []byte) ([]byte, string, error) {
	req, e := http.NewRequestWithContext(ctx, "POST", p.URL, bytes.NewReader(data))
	if e != nil {
		return nil, "", problem(503, "PROVIDER_CONFIG_INVALID", "Invalid provider endpoint")
	}
	req.Header = p.headers()
	if p.Mode == "legacy_tn" && p.DeviceTokenEnv != "" {
		req.Header.Set("Authorization", "Token "+os.Getenv(p.TokenEnv)+" UID "+p.userID())
	}
	req.Header.Set("Content-Type", contentType)
	res, e := client().Do(req)
	if e != nil {
		return nil, "", problem(502, "PROVIDER_UNAVAILABLE", "Provider connection failed")
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return nil, "", problem(502, "PROVIDER_HTTP_ERROR", fmt.Sprintf("Provider returned HTTP %d", res.StatusCode))
	}
	const maxProviderResponseBytes = 8 << 20
	raw, e := io.ReadAll(io.LimitReader(res.Body, maxProviderResponseBytes+1))
	if e != nil {
		return nil, "", problem(502, "PROVIDER_INVALID_RESPONSE", "Cannot read provider response")
	}
	if len(raw) > maxProviderResponseBytes {
		return nil, "", problem(502, "PROVIDER_INVALID_RESPONSE", "Provider response is too large")
	}
	return raw, res.Header.Get("Content-Type"), nil
}
func (s *Server) providerJSON(ctx context.Context, kind string, m Object) (Object, error) {
	p, e := s.requireProvider(kind)
	if e != nil {
		return nil, e
	}
	raw, _, e := providerRequest(ctx, p, "application/json", []byte(jsonText(m)))
	if e != nil {
		return nil, e
	}
	var out Object
	if json.Unmarshal(raw, &out) != nil {
		return nil, problem(502, "PROVIDER_INVALID_RESPONSE", "Provider must return JSON object")
	}
	return out, nil
}

// Shared by the NLU writer and action-log resolver; the storage binding is
// unchanged and never substitutes a local conversation label for an upstream key.
func legacyNLUSessionRecordID(principal *Principal, conversation string, p Provider, device string) string {
	return hash(str(principal.User, "id") + "\x00" + str(principal.Device, "id") + "\x00" + conversation + "\x00" + p.URL + "\x00" + p.userID() + "\x00" + device)
}

func (s *Server) commandAssistant(r *http.Request, principal *Principal, m Object) (Object, error) {
	if s.independentRuntime() {
		return s.tnCommandAssistant(m)
	}
	text := str(m, "text")
	if text == "" || len(text) > 16000 {
		return nil, problem(400, "INVALID_TEXT", "text must contain 1..16000 bytes")
	}
	session := str(m, "session_id")
	if session == "" {
		session = ident()
	}
	m["session_id"] = session
	p, e := s.requireProvider("nlu")
	if e != nil {
		return nil, e
	}
	data := []byte(jsonText(m))
	ct := "application/json"
	nluSessionKey := ""
	private := s.aiSettings(str(principal.User, "id"))["private_mode"] == true
	if p.Mode == "legacy_tn" {
		form := url.Values{"event": {text}, "device_token": {os.Getenv(p.DeviceTokenEnv)}, "asr": {str(p.Options, "asr_type")}, "nlu_type": {str(p.Options, "nlu_type")}, "micro_source": {str(p.Options, "micro_source")}, "lat": {"-1"}, "lon": {"-1"}, "session_key": {session}, "session_state": {"session.chat"}, "asr_request_id": {str(m, "asr_request_id")}, "device_id": {str(m, "device_id")}, "car_model_code": {str(p.Options, "car_model_code")}, "locations": {"[]"}}
		form.Set("event", jsonText(Object{"event": "MessageInput", "payload": Object{"message": text}}))
		if extra, ok := p.Options["form_fields"].(map[string]any); ok {
			for key, value := range extra {
				converted, ok := legacyFormValue(value)
				if !ok {
					return nil, problem(502, "PROVIDER_INVALID_RESPONSE", "Unsupported legacy form field value")
				}
				form.Set(key, converted)
			}
		}
		// Configured defaults must not override the authenticated client's
		// current voice or location. Arrays use JSON, matching JSONArray.toString
		// in the original NLPAnalyzerService rather than Go's diagnostic format.
		for _, key := range []string{"lat", "lon", "session_state", "locations", "speaker_id"} {
			if value, ok := m[key]; ok {
				if key == "locations" {
					if text, ok := value.(string); ok {
						form.Set(key, text)
					} else {
						form.Set(key, jsonText(value))
					}
				} else {
					converted, ok := legacyFormValue(value)
					if !ok {
						return nil, problem(502, "PROVIDER_INVALID_RESPONSE", "Unsupported legacy form field value")
					}
					form.Set(key, converted)
				}
			}
		}
		if ref := str(p.Options, "device_id_env"); ref != "" {
			form.Set("device_id", os.Getenv(ref))
		}
		// The original starts with an empty provider session and updates it
		// from each response. Android's conversation ID belongs to our API;
		// passing it as an upstream session loses the provider's follow-up state.
		nluSessionKey = legacyNLUSessionRecordID(principal, session, p, form.Get("device_id"))
		form.Set("session_key", "")
		if !private {
			if saved, err := s.record("nlu_session", nluSessionKey); err == nil && str(saved, "expires_at") > now() {
				form.Set("session_key", str(saved, "session_key"))
			}
		}
		if form.Get("asr_request_id") == "" {
			form.Set("asr_request_id", str(m, "request_id"))
		}
		if p.SecretEnv != "" {
			timestamp := strconv.FormatInt(time.Now().UnixMilli(), 10)
			sum := md5.Sum([]byte(p.ClientAppType + timestamp))
			signed := md5.Sum([]byte(os.Getenv(p.SecretEnv) + hex.EncodeToString(sum[:])))
			form.Set("client_app_type", p.ClientAppType)
			form.Set("version_code", p.Version)
			form.Set("timestamp", timestamp)
			form.Set("hash", hex.EncodeToString(signed[:]))
		}
		if p.HeaderEnv == nil {
			p.HeaderEnv = map[string]string{}
		}
		data = []byte(form.Encode())
		ct = "application/x-www-form-urlencoded"
	}
	start := time.Now()
	raw, _, e := providerRequest(r.Context(), p, ct, data)
	if e != nil {
		return nil, e
	}
	var response Object
	if json.Unmarshal(raw, &response) != nil {
		return nil, problem(502, "PROVIDER_INVALID_RESPONSE", "NLU response is not JSON")
	}
	out, e := normalizeNLU(response, p.Mode)
	if e != nil {
		return nil, e
	}
	if nluSessionKey != "" && !private && str(response, "session_key") != "" {
		uid := str(principal.User, "id")
		if e = s.put("nlu_session", nluSessionKey, uid, Object{"session_key": str(response, "session_key"), "expires_at": time.Now().UTC().Add(30 * time.Minute).Format(time.RFC3339Nano)}); e != nil {
			return nil, e
		}
		s.db.Exec(`DELETE FROM records WHERE kind='nlu_session' AND (json_extract(data,'$.expires_at')<? OR (owner=? AND id NOT IN (SELECT id FROM records WHERE kind='nlu_session' AND owner=? ORDER BY created_at DESC LIMIT 20)))`, now(), uid, uid)
	}
	out["session_id"] = session
	out["text"] = text
	out["provider_latency_ms"] = time.Since(start).Milliseconds()
	if p.Mode == "legacy_tn" {
		out["_nlu_provider_binding"] = locationProviderBinding(p)
	}
	return out, nil
}
func legacyFormValue(value any) (string, bool) {
	switch value := value.(type) {
	case nil:
		return "", true
	case string:
		return value, true
	case bool:
		return strconv.FormatBool(value), true
	case float64:
		if value != value || value > 1.7976931348623157e308 || value < -1.7976931348623157e308 {
			return "", false
		}
		return strconv.FormatFloat(value, 'g', -1, 64), true
	default:
		return "", false
	}
}

var nluActionReference = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.:-]{0,127}(\|(success|fail))?$`)

func normalizeNLU(m Object, mode string) (Object, error) {
	if mode == "generic" {
		if err := rejectGenericNLUActionIDs(m); err != nil {
			return nil, err
		}
	}
	if mode == "legacy_tn" && (m["code"] == nil || integer(m, "code", -1) != 0) {
		return nil, problem(502, "PROVIDER_REJECTED", "Provider NLU response code is not zero")
	}
	values, ok := m["directives"].([]any)
	if !ok {
		return nil, problem(502, "PROVIDER_INVALID_RESPONSE", "NLU response lacks ordered directives array")
	}
	out := []Object{}
	utterance := boundedText(m["utterance"], 16000)
	for _, value := range values {
		d, ok := value.(map[string]any)
		if !ok {
			return nil, problem(502, "PROVIDER_INVALID_RESPONSE", "Directive must be object")
		}
		typ := str(d, "type")
		if mode == "legacy_tn" && str(d, "action_code") != "" {
			typ = str(d, "action_code")
		}
		if !allowedNLUActionType(typ) {
			return nil, problem(502, "PROVIDER_INVALID_RESPONSE", "Unsupported NLU directive type")
		}
		if mode == "legacy_tn" {
			if err := validateLegacyNLUActionIDs(d); err != nil {
				return nil, err
			}
		}
		payload, err := projectNLUPayload(typ, d)
		if err != nil {
			return nil, err
		}
		if mode == "legacy_tn" {
			if actionID, present := d["action_id"]; present {
				value, valid := actionID.(string)
				if !valid || !legacyActionIdentifier.MatchString(value) {
					return nil, problem(502, "PROVIDER_INVALID_RESPONSE", "Invalid legacy NLU action identifier")
				}
				payload["action_id"] = value
			}
		}
		if req, present := d["required"]; present {
			clean, valid := projectRequired(req)
			if !valid {
				return nil, problem(502, "PROVIDER_INVALID_RESPONSE", "Invalid NLU directive requirements")
			}
			payload["required"] = clean
		}
		if !hasDirectiveContent(payload) {
			return nil, problem(502, "PROVIDER_EMPTY_RESPONSE", "NLU returned a directive without speech or executable action data")
		}
		out = append(out, Object{"type": typ, "payload": payload})
		if utterance == "" && !hasDirectiveRequirements(payload) && isSpeechDirective(typ) {
			for _, key := range []string{"utter_text", "text", "speech"} {
				if text := boundedText(payload[key], 16000); text != "" {
					utterance = text
					break
				}
			}
		}
	}
	if len(out) == 0 && strings.TrimSpace(utterance) == "" {
		return nil, problem(502, "PROVIDER_EMPTY_RESPONSE", "NLU returned no speech or actions; retry later")
	}
	return Object{"utterance": utterance, "directives": out}, nil
}

var allowedNLUActions = map[string]bool{
	"SpeechSynthesizer": true, "Speech": true, "TextToSpeech": true, "SpeechSynthesizerOffline": true, "Volume": true,
	"MapDirection": true, "MapDirectionGGParser": true, "MapDirectionOpenApp": true, "OpenApp": true,
	"PhoneCall": true, "PlayMusicApp": true, "PlayRadioApp": true, "PlayTVApp": true, "PlayVideoApp": true,
	"YouTube": true, "PlayerMP3": true, "PlayerVolume": true, "Alerts": true, "Delay": true,
	"CheckTrafficViolation": true, "SpeedLimitControl": true, "CompoundCommand": true, "CallApi": true,
}

func allowedNLUActionType(typ string) bool { return allowedNLUActions[typ] }
func isSpeechDirective(typ string) bool {
	return typ == "Speech" || typ == "TextToSpeech" || typ == "SpeechSynthesizer" || typ == "SpeechSynthesizerOffline"
}
func boundedText(value any, max int) string {
	text, ok := value.(string)
	if !ok || len(text) > max {
		return ""
	}
	return text
}

func projectRequired(value any) ([]string, bool) {
	items, ok := value.([]any)
	if !ok || len(items) > 100 {
		return nil, false
	}
	out := make([]string, 0, len(items))
	for _, item := range items {
		text, ok := item.(string)
		if !ok || !nluActionReference.MatchString(text) {
			return nil, false
		}
		out = append(out, text)
	}
	return out, true
}

func rejectGenericNLUActionIDs(value any) error {
	var walk func(any) error
	walk = func(current any) error {
		switch item := current.(type) {
		case map[string]any:
			for key, child := range item {
				if key == "action_id" {
					return problem(502, "PROVIDER_INVALID_RESPONSE", "Generic NLU responses cannot contain action identifiers")
				}
				if err := walk(child); err != nil {
					return err
				}
			}
		case []any:
			for _, child := range item {
				if err := walk(child); err != nil {
					return err
				}
			}
		}
		return nil
	}
	return walk(value)
}

func validateLegacyNLUActionIDs(value any) error {
	var walk func(any) error
	walk = func(current any) error {
		switch item := current.(type) {
		case map[string]any:
			for key, child := range item {
				if key == "action_id" {
					text, ok := child.(string)
					if !ok || !legacyActionIdentifier.MatchString(text) {
						return problem(502, "PROVIDER_INVALID_RESPONSE", "Invalid legacy NLU action identifier")
					}
				}
				if err := walk(child); err != nil {
					return err
				}
			}
		case []any:
			for _, child := range item {
				if err := walk(child); err != nil {
					return err
				}
			}
		}
		return nil
	}
	return walk(value)
}

func projectNLUPayload(typ string, directive map[string]any) (Object, error) {
	input, ok := directive["payload"].(map[string]any)
	if !ok {
		input = directive
	}
	if err := rejectNLUFieldsOutsideAction(typ, input); err != nil {
		return nil, err
	}
	keys := map[string]bool{"required": true, "action_id": true}
	for _, key := range nluPayloadKeys(typ) {
		keys[key] = true
	}
	out := Object{}
	for key := range keys {
		if value, present := input[key]; present {
			if !projectNLUValue(out, key, value) {
				return nil, problem(502, "PROVIDER_INVALID_RESPONSE", "Invalid NLU directive payload")
			}
		}
	}
	return out, nil
}

func rejectNLUFieldsOutsideAction(typ string, input map[string]any) error {
	allowed := map[string]bool{}
	for _, key := range nluPayloadKeys(typ) {
		allowed[key] = true
	}
	for key := range input {
		if key == "required" || key == "action_id" || allowed[key] {
			continue
		}
		return problem(502, "PROVIDER_INVALID_RESPONSE", "NLU directive field is not valid for this action")
	}
	return nil
}

func nluPayloadKeys(typ string) []string {
	common := []string{"utter_text", "text", "speech", "url", "query", "package_name", "phone_number", "contact_name", "command", "operator", "adjust_level", "adjust_percentage", "volume", "value", "duration", "delay", "registrationNumber", "queryEnabled", "map", "data", "nested", "type", "date", "time", "repeat", "task", "message", "app", "media_type", "song", "artist", "album", "video", "channel", "items", "nearby", "echo", "searchLocationRequest", "ggParserApiRequest", "status_case", "private"}
	// These fields describe the callback transport, not a device directive.
	// Keep them available only to the one action that owns that protocol.
	if typ == "CallApi" {
		common = append(common, "pathUrl", "wait_result", "timeout", "payload", "options")
	}
	if typ == "CompoundCommand" {
		common = append(common, "execute_apps", "options")
	}
	return common
}

var allowedNLUNestedKeys = func() map[string]bool {
	keys := map[string]bool{"required": true, "enabled": true, "lat": true, "lon": true, "name": true, "address": true, "fullAddress": true, "is_closed": true, "rating": true, "message": true}
	for _, key := range nluPayloadKeys("") {
		keys[key] = true
	}
	for _, key := range []string{"pathUrl", "wait_result", "timeout", "payload", "options", "execute_apps"} {
		keys[key] = true
	}
	return keys
}()

func projectNLUValue(out Object, key string, value any) bool {
	if key == "required" {
		clean, valid := projectRequired(value)
		if !valid {
			return false
		}
		out[key] = clean
		return true
	}
	switch value := value.(type) {
	case string:
		if len(value) > 4096 {
			return false
		}
		out[key] = value
	case bool:
		out[key] = value
	case float64:
		if value != value || value < -1e9 || value > 1e9 {
			return false
		}
		out[key] = value
	case []any:
		if len(value) > 100 {
			return false
		}
		items := make([]any, 0, len(value))
		for _, item := range value {
			clean := Object{}
			if object, ok := item.(map[string]any); ok {
				for childKey, child := range object {
					if !allowedNLUNestedKeys[childKey] || !projectNLUValue(clean, childKey, child) {
						return false
					}
				}
				items = append(items, clean)
			} else if text, ok := item.(string); ok && len(text) <= 4096 {
				items = append(items, text)
			} else if number, ok := item.(float64); ok && number == number && number >= -1e9 && number <= 1e9 {
				items = append(items, number)
			} else {
				return false
			}
		}
		out[key] = items
	case map[string]any:
		if key != "payload" && key != "data" && key != "map" && key != "nested" && key != "options" && key != "searchLocationRequest" && key != "ggParserApiRequest" {
			return false
		}
		if len(jsonText(value)) > 32768 {
			return false
		}
		clean := Object{}
		for childKey, child := range value {
			if !allowedNLUNestedKeys[childKey] || !projectNLUValue(clean, childKey, child) {
				return false
			}
		}
		out[key] = clean
	default:
		return false
	}
	return true
}

func hasDirectiveContent(payload Object) bool {
	for key, value := range payload {
		if key == "required" || key == "action_id" {
			continue
		}
		if hasNLUValueContent(value) {
			return true
		}
	}
	return false
}

func hasNLUValueContent(value any) bool {
	switch value := value.(type) {
	case string:
		return strings.TrimSpace(value) != ""
	case bool, float64:
		return true
	case []any:
		for _, item := range value {
			if hasNLUValueContent(item) {
				return true
			}
		}
	case []string:
		for _, item := range value {
			if strings.TrimSpace(item) != "" {
				return true
			}
		}
	case map[string]any:
		for _, item := range value {
			if hasNLUValueContent(item) {
				return true
			}
		}
	}
	return false
}

func hasDirectiveRequirements(payload Object) bool {
	switch required := payload["required"].(type) {
	case []any:
		return len(required) > 0
	case []string:
		return len(required) > 0
	}
	return false
}
func legacyTTSSign(form url.Values, secret string) string {
	keys := []string{}
	for k := range form {
		if k != "sig" {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	var b strings.Builder
	for _, k := range keys {
		b.WriteString(k)
		b.WriteByte('=')
		b.WriteString(form.Get(k))
	}
	b.WriteString(secret)
	sum := md5.Sum([]byte(b.String()))
	return hex.EncodeToString(sum[:])
}

// Original TTS playlists contain protocol-relative, extensionless MP3 chunks.
// Fetch only the observed HTTPS service hosts, without any app/session headers.
func legacyTTSChunks(endpoint string, playlist []byte) ([]string, error) {
	base, e := url.Parse(endpoint)
	if e != nil || base.Scheme != "https" || base.Host != "audiostream-ailab.tts.zalo.ai" || base.User != nil {
		return nil, problem(502, "PROVIDER_INVALID_RESPONSE", "Unexpected Original TTS playlist host")
	}
	if len(playlist) > 128<<10 || !bytes.HasPrefix(playlist, []byte("#EXTM3U")) || bytes.Contains(playlist, []byte("#EXT-X-KEY")) {
		return nil, problem(502, "PROVIDER_INVALID_RESPONSE", "Unsupported Original TTS playlist")
	}
	chunks := []string{}
	for _, line := range strings.Split(string(playlist), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		ref, e := url.Parse(line)
		if e != nil {
			return nil, problem(502, "PROVIDER_INVALID_RESPONSE", "Invalid Original TTS chunk")
		}
		chunk := base.ResolveReference(ref)
		if chunk.Scheme != "https" || chunk.Host != "chunk-ailab.tts.zalo.ai" || chunk.User != nil {
			return nil, problem(502, "PROVIDER_INVALID_RESPONSE", "Unexpected Original TTS chunk host")
		}
		chunks = append(chunks, chunk.String())
	}
	if len(chunks) == 0 || len(chunks) > 32 {
		return nil, problem(502, "PROVIDER_INVALID_RESPONSE", "Invalid Original TTS chunk count")
	}
	return chunks, nil
}
func legacyTTSAudio(ctx context.Context, endpoint string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	get := func(endpoint string, limit int64) ([]byte, error) {
		for attempt := 0; attempt < 5; attempt++ {
			req, e := http.NewRequestWithContext(ctx, "GET", endpoint, nil)
			if e != nil {
				return nil, problem(502, "PROVIDER_INVALID_RESPONSE", "Invalid Original TTS audio endpoint")
			}
			res, e := client().Do(req)
			if e != nil {
				return nil, problem(502, "PROVIDER_UNAVAILABLE", "Original TTS audio connection failed")
			}
			defer res.Body.Close()
			if res.StatusCode != 200 {
				res.Body.Close()
				if (res.StatusCode == 404 || res.StatusCode == 503) && attempt < 4 {
					select {
					case <-ctx.Done():
						return nil, problem(502, "PROVIDER_UNAVAILABLE", "Original TTS audio timed out")
					case <-time.After(250 * time.Millisecond):
						continue
					}
				}
				return nil, problem(502, "PROVIDER_HTTP_ERROR", fmt.Sprintf("Original TTS audio unavailable (HTTP %d)", res.StatusCode))
			}
			data, e := io.ReadAll(io.LimitReader(res.Body, limit+1))
			if e != nil || len(data) == 0 || int64(len(data)) > limit {
				return nil, problem(502, "PROVIDER_INVALID_RESPONSE", "Invalid Original TTS audio size")
			}
			return data, nil
		}
		return nil, problem(502, "PROVIDER_UNAVAILABLE", "Original TTS audio timed out")
	}
	// Validate the playlist URL before the first outbound fetch.
	if _, e := legacyTTSChunks(endpoint, []byte("#EXTM3U\nhttps://chunk-ailab.tts.zalo.ai/validation")); e != nil {
		return nil, e
	}
	playlist, e := get(endpoint, 128<<10)
	if e != nil {
		return nil, e
	}
	chunks, e := legacyTTSChunks(endpoint, playlist)
	if e != nil {
		return nil, e
	}
	var audio []byte
	for _, chunk := range chunks {
		data, e := get(chunk, int64(8<<20-len(audio)))
		if e != nil {
			return nil, e
		}
		audio = append(audio, data...)
	}
	return audio, nil
}
func (s *Server) storeTTSAudio(w http.ResponseWriter, principal *Principal, data []byte, mime string, start time.Time) error {
	id := ident()
	if e := s.put("tts_audio", id, str(principal.User, "id"), Object{"owner": str(principal.User, "id"), "mime_type": mime, "data": hex.EncodeToString(data), "created_at": now(), "expires_at": time.Now().Add(10 * time.Minute).UTC().Format(time.RFC3339Nano)}); e != nil {
		return e
	}
	// Keep authenticated media on the client's API origin, including adb reverse.
	send(w, 200, Object{"url": "/v1/tts/audio/" + id, "mime_type": mime, "provider_latency_ms": time.Since(start).Milliseconds()})
	return nil
}
func (s *Server) tts(w http.ResponseWriter, r *http.Request, principal *Principal) error {
	m, e := body(r)
	if e != nil {
		return e
	}
	if str(m, "text") == "" {
		return problem(400, "INVALID_TEXT", "text required")
	}
	if s.independentRuntime() {
		if len([]rune(str(m, "text"))) > 500 {
			return problem(400, "INVALID_TEXT", "text must contain at most 500 characters")
		}
		cfg, err := s.runtimeConfig()
		if err != nil {
			return err
		}
		// The assistant always pronounces its own name "Ti En (Assistant)",
		// never "Tê Nờ"; "Tê Nờ" remains a user wake-word spelling only.
		spoken := managedSpokenText(str(m, "text"))
		start := time.Now()
		var raw []byte
		var mime string
		if originalTTSSelected() {
			voice := str(s.aiSettings(str(principal.User, "id")), "agent_voice")
			raw, mime, err = s.originalTTSSpeechWithVoice(r.Context(), spoken, voice)
		} else {
			raw, mime, err = s.ttsSpeech(r.Context(), spoken, cfg.TTSURL, cfg.TTSVoice)
		}
		if err != nil {
			return err
		}
		if mime == "audio/mpeg" && originalTTSSelected() && originalTTSValidMP3(raw) {
			return s.storeTTSAudio(w, principal, raw, mime, start)
		}
		if !strings.HasPrefix(mime, "audio/wav") || len(raw) < 44 {
			return problem(502, "SPEECH_RESPONSE_INVALID", "TTS provider did not return supported audio")
		}
		return s.storeTTSAudio(w, principal, raw, "audio/wav", start)
	}
	p, e := s.requireProvider("tts")
	if e != nil {
		return e
	}
	data := []byte(jsonText(m))
	ct := "application/json"
	if p.Mode == "legacy_tn" {
		speaker := str(m, "speaker_id")
		if speaker == "" {
			speaker = str(p.Options, "speaker_id")
		}
		form := url.Values{"input": {str(m, "text")}, "apikey": {os.Getenv(p.APIKeyEnv)}, "encodeType": {str(p.Options, "encode_type")}, "speakerId": {speaker}, "appSrc": {str(p.Options, "app_src")}, "isAndroidBox": {str(p.Options, "is_android_box")}}
		if form.Get("encodeType") == "" {
			form.Set("encodeType", "2")
		}
		if form.Get("isAndroidBox") == "" {
			form.Set("isAndroidBox", "false")
		}
		form.Set("sig", legacyTTSSign(form, os.Getenv(p.SecretEnv)))
		data = []byte(form.Encode())
		ct = "application/x-www-form-urlencoded"
	}
	start := time.Now()
	raw, mime, e := providerRequest(r.Context(), p, ct, data)
	if e != nil {
		return e
	}
	if strings.HasPrefix(mime, "audio/") {
		return s.storeTTSAudio(w, principal, raw, mime, start)
	}
	var out Object
	if json.Unmarshal(raw, &out) != nil {
		return problem(502, "PROVIDER_INVALID_RESPONSE", "TTS response is not JSON or audio")
	}
	if p.Mode == "legacy_tn" {
		if integer(out, "error_code", -1) != 0 {
			return problem(502, "PROVIDER_REJECTED", "Provider TTS reported a non-zero error code")
		}
		nested, _ := out["data"].(map[string]any)
		if p.Options["proxy_hls_audio"] == true {
			audio, e := legacyTTSAudio(r.Context(), str(nested, "url"))
			if e != nil {
				return e
			}
			return s.storeTTSAudio(w, principal, audio, "audio/mpeg", start)
		}
		out = Object{"url": str(nested, "url"), "mime_type": "application/vnd.apple.mpegurl"}
	} else {
		out = Object{"url": str(out, "url"), "mime_type": str(out, "mime_type")}
	}
	if str(out, "url") == "" {
		return problem(502, "PROVIDER_INVALID_RESPONSE", "TTS response lacks url")
	}
	out["provider_latency_ms"] = time.Since(start).Milliseconds()
	send(w, 200, out)
	return nil
}
func (s *Server) decode(w http.ResponseWriter, r *http.Request) error {
	if s.independentRuntime() {
		if deepgramSelected() {
			ct := strings.Split(r.Header.Get("Content-Type"), ";")[0]
			if ct != "audio/wav" && ct != "audio/pcm" && ct != "application/octet-stream" {
				return problem(415, "INVALID_AUDIO", "audio/wav or audio/pcm required")
			}
			if v := r.URL.Query().Get("sample_rate"); v != "" && v != "16000" {
				return problem(400, "INVALID_AUDIO_FORMAT", "Only 16000 Hz mono supported")
			}
			if v := r.URL.Query().Get("channels"); v != "" && v != "1" {
				return problem(400, "INVALID_AUDIO_FORMAT", "Only mono supported")
			}
			audio, err := io.ReadAll(io.LimitReader(r.Body, maxDeepgramAudioBytes+1025))
			if err != nil {
				return err
			}
			if len(audio) == 0 || len(audio) > maxDeepgramAudioBytes+1024 {
				return problem(413, "INVALID_AUDIO_SIZE", "Audio must contain at most 15 seconds of PCM16 mono")
			}
			result, err := s.deepgramDecode(r.Context(), ct, audio)
			if err != nil {
				return err
			}
			result["request_id"] = str(result, "request_id")
			if result["request_id"] == "" {
				result["request_id"] = ident()
			}
			send(w, 200, result)
			return nil
		}
		ct := strings.Split(r.Header.Get("Content-Type"), ";")[0]
		if ct != "audio/wav" && ct != "audio/pcm" && ct != "application/octet-stream" {
			return problem(415, "INVALID_AUDIO", "audio/wav or audio/pcm required")
		}
		if v := r.URL.Query().Get("sample_rate"); v != "" && v != "16000" {
			return problem(400, "INVALID_AUDIO_FORMAT", "Only 16000 Hz mono supported")
		}
		if v := r.URL.Query().Get("channels"); v != "" && v != "1" {
			return problem(400, "INVALID_AUDIO_FORMAT", "Only mono supported")
		}
		audio, err := io.ReadAll(io.LimitReader(r.Body, 481025))
		if err != nil {
			return err
		}
		if len(audio) == 0 || len(audio) > 481024 {
			return problem(413, "INVALID_AUDIO_SIZE", "Audio must contain at most 15 seconds of PCM16 mono")
		}
		cfg, err := s.runtimeConfig()
		if err != nil {
			return err
		}
		result, err := localSpeechDecode(r.Context(), cfg.ASRURL, ct, audio)
		if err != nil {
			return err
		}
		if strings.TrimSpace(str(result, "text")) == "" {
			return problem(422, "NO_SPEECH", "No speech was recognized")
		}
		result["request_id"] = ident()
		result["source"] = "tn_asr"
		send(w, 200, result)
		return nil
	}
	p, e := s.requireProvider("asr")
	if e != nil {
		return e
	}
	if p.URL == "" {
		return problem(503, "PROVIDER_NOT_CONFIGURED", "Non-streaming ASR URL not configured")
	}
	ct := strings.Split(r.Header.Get("Content-Type"), ";")[0]
	if ct != "audio/wav" && ct != "audio/pcm" && ct != "application/octet-stream" {
		return problem(415, "INVALID_AUDIO", "audio/wav or audio/pcm required")
	}
	if v := r.URL.Query().Get("sample_rate"); v != "" && v != "16000" {
		return problem(400, "INVALID_AUDIO_FORMAT", "Only 16000 Hz mono supported")
	}
	if v := r.URL.Query().Get("channels"); v != "" && v != "1" {
		return problem(400, "INVALID_AUDIO_FORMAT", "Only mono supported")
	}
	audio, e := io.ReadAll(io.LimitReader(r.Body, (8<<20)+1))
	if e != nil {
		return e
	}
	if len(audio) == 0 || len(audio) > 8<<20 {
		return problem(413, "INVALID_AUDIO_SIZE", "Audio must contain 1..8388608 bytes")
	}
	data := audio
	if p.Mode == "legacy_tn" {
		if ct == "audio/pcm" && p.Options["pcm_as_wav"] == true {
			if len(audio)%2 != 0 {
				return problem(400, "INVALID_AUDIO_FORMAT", "PCM16 requires complete samples")
			}
			header := make([]byte, 44)
			copy(header, "RIFF")
			binary.LittleEndian.PutUint32(header[4:8], uint32(len(audio)+36))
			copy(header[8:16], "WAVEfmt ")
			binary.LittleEndian.PutUint32(header[16:20], 16)
			binary.LittleEndian.PutUint16(header[20:22], 1)
			binary.LittleEndian.PutUint16(header[22:24], 1)
			binary.LittleEndian.PutUint32(header[24:28], 16000)
			binary.LittleEndian.PutUint32(header[28:32], 32000)
			binary.LittleEndian.PutUint16(header[32:34], 2)
			binary.LittleEndian.PutUint16(header[34:36], 16)
			copy(header[36:40], "data")
			binary.LittleEndian.PutUint32(header[40:44], uint32(len(audio)))
			audio = append(header, audio...)
			ct = "audio/wav"
		}
		digest := md5.Sum(audio)
		signature := hex.EncodeToString(digest[:])
		var b bytes.Buffer
		mp := multipart.NewWriter(&b)
		ext := "pcm"
		if ct == "audio/wav" {
			ext = "wav"
		}
		fields := map[string]string{"uid": p.userID(), "sampleRate": "16000", "channels": "1", "ext": ext, "contentType": ct, "dataSignature": signature, "clientType": p.ClientAppType, "clientVersion": p.Version, "lat": r.URL.Query().Get("lat"), "long": r.URL.Query().Get("lon"), "layout": "ignored"}
		if ref := str(p.Options, "http_uid_env"); ref != "" {
			fields["uid"] = os.Getenv(ref)
		}
		if value := str(p.Options, "http_client_type"); value != "" {
			fields["clientType"] = value
		}
		if ct == "audio/pcm" && str(p.Options, "raw_extension") != "" {
			ext = str(p.Options, "raw_extension")
			fields["ext"] = ext
			fields["contentType"] = str(p.Options, "raw_content_type")
		}
		for k, v := range fields {
			if (k == "lat" || k == "long") && v == "" {
				v = "0"
			}
			mp.WriteField(k, v)
		}
		part, e := mp.CreateFormFile("file", "file."+ext)
		if e != nil {
			return e
		}
		part.Write(audio)
		mp.Close()
		data = b.Bytes()
		ct = mp.FormDataContentType()
		if p.HeaderEnv == nil {
			p.HeaderEnv = map[string]string{}
		}
		p.HeaderEnv["token"] = p.TokenEnv
		if ref := str(p.Options, "http_token_env"); ref != "" {
			p.HeaderEnv["token"] = ref
		}
	}
	start := time.Now()
	raw, _, e := providerRequest(r.Context(), p, ct, data)
	if e != nil {
		return e
	}
	var m Object
	if json.Unmarshal(raw, &m) != nil {
		return problem(502, "PROVIDER_INVALID_RESPONSE", "ASR response is not JSON")
	}
	text := str(m, "text")
	if p.Mode == "legacy_tn" {
		if _, ok := m["status"]; ok && integer(m, "status", -1) != 0 {
			return problem(502, "PROVIDER_REJECTED", "ASR status is not zero")
		}
		if code, ok := m["code"]; ok && code != float64(0) {
			return problem(502, "PROVIDER_REJECTED", "ASR code is not zero")
		}
		if text == "" {
			text = str(m, "asr")
		}
		if text == "" {
			if result, ok := m["data"].(map[string]any); ok {
				if hypotheses, ok := result["hypothesis"].([]any); ok && len(hypotheses) > 0 {
					if first, ok := hypotheses[0].(map[string]any); ok {
						text = str(first, "transcriptNorm")
						if text == "" {
							text = str(first, "transcript")
						}
					}
				}
			}
		}
		if text == "" {
			if result, ok := m["result"].(map[string]any); ok {
				text = transcript(result)
			}
		}
	}
	if text == "" {
		return problem(502, "PROVIDER_INVALID_RESPONSE", "ASR response lacks recognized text")
	}
	send(w, 200, Object{"text": text, "request_id": str(m, "request_id"), "provider_latency_ms": time.Since(start).Milliseconds()})
	return nil
}
func transcript(m Object) string {
	if text := str(m, "transcript"); text != "" {
		return text
	}
	if text := str(m, "text"); text != "" {
		return text
	}
	if h, ok := m["hypotheses"].([]any); ok && len(h) > 0 {
		if first, ok := h[0].(map[string]any); ok {
			return str(first, "transcript")
		}
	}
	return ""
}
func normalizeWakeWordResponse(input Object) (Object, error) {
	detected, ok := input["detected"].(bool)
	if !ok {
		return nil, problem(502, "PROVIDER_INVALID_RESPONSE", "Wake-word response requires boolean detected")
	}
	out := Object{"detected": detected}
	if value, present := input["score"]; present {
		number, ok := value.(float64)
		if !ok || number != number || number < 0 || number > 1 {
			return nil, problem(502, "PROVIDER_INVALID_RESPONSE", "Wake-word score is invalid")
		}
		out["score"] = number
	}
	for _, key := range []string{"wake_word", "request_id"} {
		if value, present := input[key]; present {
			text, ok := value.(string)
			if !ok || len(text) > 256 {
				return nil, problem(502, "PROVIDER_INVALID_RESPONSE", "Wake-word response field is invalid")
			}
			out[key] = text
		}
	}
	if value, present := input["provider_latency_ms"]; present {
		number, ok := value.(float64)
		if !ok || number < 0 || number > 600000 || number != float64(int64(number)) {
			return nil, problem(502, "PROVIDER_INVALID_RESPONSE", "Wake-word latency is invalid")
		}
		out["provider_latency_ms"] = int64(number)
	}
	return out, nil
}

func (s *Server) remoteWakeWord(w http.ResponseWriter, r *http.Request) error {
	if s.independentRuntime() {
		return problem(503, "WAKE_DETECTION_NOT_READY", "On-device TN wake-word model has not passed validation")
	}
	p, e := s.requireProvider("wake_word")
	if e != nil {
		return e
	}
	audio, e := io.ReadAll(io.LimitReader(r.Body, (2<<20)+1))
	if e != nil {
		return e
	}
	if len(audio) == 0 || len(audio) > 2<<20 {
		return problem(413, "INVALID_AUDIO_SIZE", "Wake-word audio must contain 1..2097152 bytes")
	}
	raw, _, e := providerRequest(r.Context(), p, r.Header.Get("Content-Type"), audio)
	if e != nil {
		return e
	}
	var out Object
	if json.Unmarshal(raw, &out) != nil {
		return problem(502, "PROVIDER_INVALID_RESPONSE", "Wake-word provider response must be JSON")
	}
	projected, e := normalizeWakeWordResponse(out)
	if e != nil {
		return e
	}
	send(w, 200, projected)
	return nil
}
func (s *Server) zaloStart(w http.ResponseWriter, r *http.Request, p *Principal) error {
	return s.zaloAuth(w, r)
}
func (s *Server) stream(w http.ResponseWriter, r *http.Request) error {
	down, e := websocket.Accept(w, r, &websocket.AcceptOptions{})
	if e != nil {
		return nil
	}
	defer down.CloseNow()
	down.SetReadLimit(1 << 20)
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Minute)
	defer cancel()
	write := func(v Object) error { return down.Write(ctx, websocket.MessageText, []byte(jsonText(v))) }
	if s.independentRuntime() {
		if deepgramSelected() {
			return s.deepgramStream(ctx, down, write)
		}
		cfg, err := s.runtimeConfig()
		if err != nil {
			localSpeechError(write, "RUNTIME_CONFIG_INVALID", "TN speech configuration is unavailable")
			return nil
		}
		health := speechWorkerHealth(ctx, cfg.ASRURL)
		if health["healthy"] != true {
			localSpeechError(write, "ASR_NOT_READY", "TN speech recognition is not ready")
			return nil
		}
		return s.localSpeechStream(ctx, down, write, cfg.ASRURL)
	}
	p, e := s.requireProvider("asr")
	if e != nil || p.StreamURL == "" {
		code := "PROVIDER_NOT_CONFIGURED"
		message := "Configure your own ASR stream URL and credential references"
		if e == nil && p.URL != "" {
			code = "STREAMING_UNSUPPORTED"
			message = "Configured ASR supports HTTP decoding; use non-streaming fallback"
		}
		write(Object{"type": "error", "error": Object{"code": code, "message": message}})
		down.Close(websocket.StatusPolicyViolation, "Provider not configured")
		return nil
	}
	typ, raw, e := down.Read(ctx)
	if e != nil {
		return nil
	}
	var start Object
	if typ != websocket.MessageText || json.Unmarshal(raw, &start) != nil || str(start, "type") != "start" || integer(start, "sample_rate", 0) != 16000 || integer(start, "channels", 0) != 1 || str(start, "encoding") != "pcm_s16le" {
		write(Object{"type": "error", "error": Object{"code": "INVALID_START", "message": "16000 Hz mono PCM16 start frame required"}})
		return nil
	}
	endpoint := p.StreamURL
	headers := p.headers()
	if p.Mode == "legacy_tn" {
		u, _ := url.Parse(endpoint)
		q := u.Query()
		timestamp := strconv.FormatInt(time.Now().UnixMilli(), 10)
		q.Set("content-type", "audio/x-raw,layout=interleaved,rate=16000,format=S16LE,channels=1")
		q.Set("lat", fmt.Sprint(start["lat"]))
		if start["lat"] == nil {
			q.Set("lat", "0")
		}
		q.Set("long", fmt.Sprint(start["lon"]))
		if start["lon"] == nil {
			q.Set("long", "0")
		}
		q.Set("token", os.Getenv(p.TokenEnv))
		q.Set("user_id", p.userID())
		q.Set("lbk-client-id", p.userID())
		q.Set("client_app_type", p.ClientAppType)
		q.Set("version", p.Version)
		q.Set("timestamp", timestamp)
		u.RawQuery = q.Encode()
		endpoint = u.String()
		headers.Set("Authorization", hash(timestamp+hash(p.userID()+os.Getenv(p.SecretEnv))))
	}
	up, _, e := websocket.Dial(ctx, endpoint, &websocket.DialOptions{HTTPHeader: headers, HTTPClient: client()})
	if e != nil {
		write(Object{"type": "error", "error": Object{"code": "PROVIDER_UNAVAILABLE", "message": "ASR stream connection failed"}})
		return nil
	}
	defer up.CloseNow()
	up.SetReadLimit(1 << 20)
	if p.Mode == "generic" {
		if e = up.Write(ctx, websocket.MessageText, raw); e != nil {
			return nil
		}
	}
	if e = write(Object{"type": "ready"}); e != nil {
		return nil
	}
	errCh := make(chan error, 2)
	go func() {
		for {
			t, b, e := down.Read(ctx)
			if e != nil {
				errCh <- e
				return
			}
			if t == websocket.MessageBinary {
				if len(b)%2 != 0 {
					errCh <- fmt.Errorf("unaligned PCM")
					return
				}
				e = up.Write(ctx, t, b)
			} else {
				var command Object
				if json.Unmarshal(b, &command) != nil {
					errCh <- fmt.Errorf("invalid control")
					return
				}
				switch str(command, "type") {
				case "cancel":
					if p.Mode == "generic" {
						up.Write(ctx, websocket.MessageText, b)
					}
					up.Close(websocket.StatusNormalClosure, "cancelled")
					errCh <- nil
					return
				case "end":
					if p.Mode == "legacy_tn" {
						end := str(p.Options, "end_message")
						if end == "" {
							end = "EOS"
						}
						e = up.Write(ctx, websocket.MessageText, []byte(end))
					} else {
						e = up.Write(ctx, t, b)
					}
				default:
					errCh <- fmt.Errorf("invalid control")
					return
				}
			}
			if e != nil {
				errCh <- e
				return
			}
		}
	}()
	go func() {
		for {
			t, b, e := up.Read(ctx)
			if e != nil {
				errCh <- e
				return
			}
			if t != websocket.MessageText {
				continue
			}
			var event Object
			if json.Unmarshal(b, &event) != nil {
				errCh <- fmt.Errorf("invalid provider JSON")
				return
			}
			if p.Mode == "legacy_tn" {
				if integer(event, "status", 0) != 0 {
					write(Object{"type": "error", "error": Object{"code": "PROVIDER_REJECTED", "message": "ASR stream provider rejected audio"}})
					errCh <- fmt.Errorf("rejected")
					return
				}
				result, _ := event["result"].(map[string]any)
				kind := "partial"
				if result["final"] == true {
					kind = "final"
				}
				text := transcript(result)
				if text == "" {
					continue
				}
				event = Object{"type": kind, "text": text, "request_id": str(event, "id")}
			}
			kind := str(event, "type")
			if kind != "partial" && kind != "final" && kind != "error" {
				continue
			}
			if p.Mode == "generic" {
				sanitized := Object{"type": kind}
				if text := str(event, "text"); text != "" {
					sanitized["text"] = text
				}
				if requestID := str(event, "request_id"); requestID != "" {
					sanitized["request_id"] = requestID
				}
				if rawError, ok := event["error"].(map[string]any); ok {
					sanitized["error"] = Object{"code": str(rawError, "code"), "message": str(rawError, "message")}
				}
				event = sanitized
			}
			if e = write(event); e != nil {
				errCh <- e
				return
			}
			if kind == "final" || kind == "error" {
				errCh <- nil
				return
			}
		}
	}()
	streamErr := <-errCh
	if streamErr != nil && ctx.Err() == nil {
		write(Object{"type": "error", "error": Object{"code": "PROVIDER_STREAM_ERROR", "message": "Audio stream ended unexpectedly"}})
	}
	cancel()
	down.Close(websocket.StatusNormalClosure, "Session ended")
	return nil
}
