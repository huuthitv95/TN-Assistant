package main

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"sort"
	"strings"
	"testing"
	"time"
)

func openAPITestRoot(t *testing.T) string {
	t.Helper()
	_, source, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("could not locate test source")
	}
	return filepath.Dir(filepath.Dir(source))
}
func objectAt(t *testing.T, value any, keys ...string) map[string]any {
	t.Helper()
	for _, key := range keys {
		object, ok := value.(map[string]any)
		if !ok {
			t.Fatalf("%s is not an object: %#v", key, value)
		}
		value = object[key]
	}
	object, ok := value.(map[string]any)
	if !ok {
		t.Fatalf("value is not an object: %#v", value)
	}
	return object
}
func stringSlice(t *testing.T, value any) []string {
	t.Helper()
	items, ok := value.([]any)
	if !ok {
		t.Fatalf("value is not an array: %#v", value)
	}
	out := make([]string, len(items))
	for i, item := range items {
		out[i], ok = item.(string)
		if !ok {
			t.Fatalf("array item is not a string: %#v", item)
		}
	}
	return out
}
func sortedKeys(value map[string]any) []string {
	keys := make([]string, 0, len(value))
	for key := range value {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func assertExactSecurity(t *testing.T, operation map[string]any, expected []any) {
	t.Helper()
	security, ok := operation["security"].([]any)
	if !ok || !reflect.DeepEqual(security, expected) {
		t.Fatalf("unexpected operation security: %#v", operation["security"])
	}
}

func assertExactProperties(t *testing.T, schema map[string]any, expected []string) {
	t.Helper()
	properties, ok := schema["properties"].(map[string]any)
	if !ok || !reflect.DeepEqual(sortedKeys(properties), expected) {
		t.Fatalf("unexpected schema properties: %#v", schema["properties"])
	}
}

func assertIdentifierSchema(t *testing.T, schema map[string]any, field string) {
	t.Helper()
	property := objectAt(t, schema, "properties", field)
	if property["minLength"] != float64(1) || property["maxLength"] != float64(128) || property["pattern"] != "^[A-Za-z0-9][A-Za-z0-9_.:-]{0,127}$" {
		t.Fatalf("%s identifier schema is not source-aligned: %#v", field, property)
	}
}

func assertSpeechMedia(t *testing.T, route string, content map[string]any, expected []string) {
	t.Helper()
	if len(content) != len(expected) {
		t.Fatalf("speech route %s has media types %v, want exactly %v", route, content, expected)
	}
	for _, mime := range expected {
		entry, ok := content[mime].(map[string]any)
		if !ok {
			t.Fatalf("speech route %s lacks media type %s", route, mime)
		}
		schema := objectAt(t, entry, "schema")
		if schema["type"] != "string" || schema["format"] != "binary" {
			t.Fatalf("speech route %s media type %s is not binary: %#v", route, mime, schema)
		}
	}
}

func TestOpenAPIDrivingContract(t *testing.T) {
	root := openAPITestRoot(t)
	canonicalPath := filepath.Join(root, "api", "openapi.json")
	artifact, err := os.ReadFile(canonicalPath)
	if err != nil {
		t.Fatal(err)
	}
	var spec map[string]any
	if err := json.Unmarshal(artifact, &spec); err != nil {
		t.Fatal(err)
	}
	paths := objectAt(t, spec, "paths")
	readiness := objectAt(t, spec, "components", "schemas", "Readiness")
	readyResponses := objectAt(t, paths, "/v1/ready", "get", "responses")
	for _, status := range []string{"200", "503"} {
		if got := objectAt(t, readyResponses, status, "content", "application/json", "schema")["$ref"]; got != "#/components/schemas/Readiness" {
			t.Fatalf("/v1/ready %s schema is %v", status, got)
		}
	}
	if _, ok := readiness["properties"].(map[string]any)["checks"]; !ok {
		t.Fatal("Readiness schema lacks checks")
	}
	if readyResponses["503"].(map[string]any)["content"].(map[string]any)["application/json"].(map[string]any)["schema"].(map[string]any)["$ref"] == "#/components/schemas/ErrorBody" {
		t.Fatal("/v1/ready 503 must not use ErrorBody")
	}
	register := objectAt(t, spec, "components", "schemas", "RegisterRequest")
	if !reflect.DeepEqual(sortedKeys(register["properties"].(map[string]any)), []string{"device_id", "device_name", "email", "name", "password", "username"}) {
		t.Fatalf("registration schema properties drifted: %#v", register["properties"])
	}
	if !reflect.DeepEqual(stringSlice(t, register["required"]), []string{"username", "password"}) {
		t.Fatalf("registration required fields drifted: %#v", register["required"])
	}
	variants, ok := register["oneOf"].([]any)
	if !ok || len(variants) != 2 {
		t.Fatalf("registration device variants missing: %#v", register["oneOf"])
	}
	if !reflect.DeepEqual(stringSlice(t, variants[0].(map[string]any)["required"]), []string{"username", "password"}) || variants[0].(map[string]any)["not"].(map[string]any)["required"].([]any)[0] != "device_id" {
		t.Fatalf("registration unbound variant drifted: %#v", variants[0])
	}
	if !reflect.DeepEqual(stringSlice(t, variants[1].(map[string]any)["required"]), []string{"username", "password", "device_id", "device_name"}) {
		t.Fatalf("registration bound variant drifted: %#v", variants[1])
	}
	for _, area := range []string{"speedlimit", "speedcam"} {
		path := objectAt(t, paths, "/v1/driving/area/"+area)
		if _, ok := path["get"]; ok {
			t.Fatalf("driving route %s advertises GET", area)
		}
		post := objectAt(t, path, "post")
		if objectAt(t, post, "requestBody")["required"] != true {
			t.Fatal("driving request body is not required")
		}
		request := objectAt(t, post, "requestBody", "content", "application/json", "schema")
		if request["$ref"] != "#/components/schemas/DrivingAreaRequest" {
			t.Fatalf("driving request does not use shared schema")
		}
		response := objectAt(t, post, "responses", "200", "content", "application/json", "schema")
		if !reflect.DeepEqual(stringSlice(t, response["required"]), []string{"area", "data"}) {
			t.Fatalf("unexpected success required fields")
		}
		if got := objectAt(t, response, "properties", "area")["enum"]; !reflect.DeepEqual(got, []any{area}) {
			t.Fatalf("unexpected area enum")
		}
		for _, status := range []string{"400", "401", "403", "404", "502", "503"} {
			if _, ok := objectAt(t, post, "responses")[status]; !ok {
				t.Fatalf("driving route %s lacks response %s", area, status)
			}
		}
	}
	requestSchema := objectAt(t, spec, "components", "schemas", "DrivingAreaRequest")
	if !reflect.DeepEqual(stringSlice(t, requestSchema["required"]), []string{"lat", "lon"}) {
		t.Fatal("unexpected driving request required fields")
	}
	login := objectAt(t, spec, "components", "schemas", "LoginRequest")
	if !reflect.DeepEqual(stringSlice(t, login["required"]), []string{"username", "password"}) {
		t.Fatal("login credentials must remain required")
	}
	if branches, ok := login["oneOf"].([]any); !ok || len(branches) != 2 {
		t.Fatal("login alternatives changed")
	}
	assistant := objectAt(t, spec, "components", "schemas", "AssistantRequest")
	for _, field := range []string{"timezone", "client_capabilities"} {
		if _, ok := objectAt(t, assistant, "properties")[field]; !ok {
			t.Fatalf("assistant request lost optional field %s", field)
		}
	}
	for _, speechPath := range []string{"/v1/speech/decode", "/v1/speech/wake-word/detect"} {
		if objectAt(t, paths, speechPath, "post", "requestBody")["required"] != true {
			t.Fatalf("speech route %s request body must be required", speechPath)
		}
	}
	trafficConfig := objectAt(t, spec, "components", "schemas", "TrafficConfig")
	if !reflect.DeepEqual(stringSlice(t, trafficConfig["required"]), []string{"enabled", "configured", "status", "reason"}) {
		t.Fatalf("traffic config schema drifted: %#v", trafficConfig)
	}
	trafficRoute := objectAt(t, paths, "/v1/traffic/config", "get")
	if objectAt(t, trafficRoute, "responses", "200", "content", "application/json", "schema")["$ref"] != "#/components/schemas/TrafficConfig" {
		t.Fatal("traffic config route must return TrafficConfig")
	}
	trafficResponse := objectAt(t, spec, "components", "schemas", "TrafficStatusResponse")
	trafficStatus := objectAt(t, trafficResponse, "properties", "status")
	if trafficStatus["minLength"] != float64(1) {
		t.Fatalf("traffic status schema must reject empty status: %#v", trafficStatus)
	}
	trafficRow := objectAt(t, spec, "components", "schemas", "TrafficViolationRow")
	if anyOf, ok := trafficRow["anyOf"].([]any); !ok || len(anyOf) != 5 {
		t.Fatalf("traffic violation row must require a recognized value: %#v", trafficRow["anyOf"])
	}
	trafficRequest := objectAt(t, paths, "/v1/traffic/check", "post", "requestBody", "content", "application/json", "schema")
	if trafficRequest["additionalProperties"] != false {
		t.Fatalf("traffic request must reject unknown properties: %#v", trafficRequest)
	}
	plate := objectAt(t, trafficRequest, "properties", "plate")
	if plate["minLength"] != float64(3) || plate["maxLength"] != float64(24) || plate["pattern"] != "^[A-Za-z0-9 .-]{3,24}$" {
		t.Fatalf("traffic plate schema is not source-aligned: %#v", plate)
	}
	aiProvider := objectAt(t, spec, "components", "schemas", "AIProvider")
	for _, field := range []string{"free_tier_verified", "project_alias", "quota_group"} {
		if _, ok := objectAt(t, aiProvider, "properties")[field]; !ok {
			t.Fatalf("AIProvider schema lacks %s", field)
		}
	}
	callRequest := objectAt(t, paths, "/v1/assistant/call-api", "post", "requestBody", "content", "application/json", "schema")
	if callRequest["additionalProperties"] != false {
		t.Fatalf("call API request must reject unknown properties: %#v", callRequest)
	}
	if _, ok := callRequest["properties"].(map[string]any)["wait_result"]; ok {
		t.Fatal("call API request must not advertise wait_result")
	}
	for _, field := range []string{"request_id", "action_id"} {
		property := objectAt(t, callRequest, "properties", field)
		if field == "request_id" && (property["maxLength"] != float64(100) || property["pattern"] != "^[a-zA-Z0-9_.-]{1,100}$") {
			t.Fatalf("call API request_id schema drifted: %#v", property)
		}
		if field == "action_id" && (property["maxLength"] != float64(128) || property["pattern"] != "^[A-Za-z0-9][A-Za-z0-9_.:-]{0,127}$") {
			t.Fatalf("call API action_id schema drifted: %#v", property)
		}
	}
	callOperation := objectAt(t, paths, "/v1/assistant/call-api", "post")
	callResponses := objectAt(t, callOperation, "responses")
	for _, status := range []string{"409", "410", "502"} {
		if _, ok := callResponses[status]; !ok {
			t.Fatalf("call API route lacks response %s", status)
		}
	}
	callResponse := objectAt(t, callResponses, "200", "content", "application/json", "schema")
	if !reflect.DeepEqual(sortedKeys(callResponse["properties"].(map[string]any)), []string{"action_id", "reason", "replayed", "request_id", "result", "status", "upstream_confirmed", "wait_result"}) {
		t.Fatalf("call API response fields drifted: %#v", callResponse)
	}
	callback := objectAt(t, paths, "/v1/auth/zalo/callback", "get")
	for _, parameter := range callback["parameters"].([]any) {
		p := parameter.(map[string]any)
		schema := p["schema"].(map[string]any)
		switch p["name"] {
		case "state":
			if schema["minLength"] != float64(1) {
				t.Fatalf("Zalo callback state schema is not source-aligned: %#v", schema)
			}
		case "code":
			if schema["minLength"] != float64(1) || schema["maxLength"] != float64(4096) {
				t.Fatalf("Zalo callback code schema is not source-aligned: %#v", schema)
			}
		}
	}
	for routeName := range map[string]bool{"/v1/assistant/location": true, "/v1/assistant/traffic-violations": true} {
		responses := objectAt(t, paths, routeName, "post", "responses")
		statuses := []string{"409", "502"}
		if routeName == "/v1/assistant/location" {
			statuses = append(statuses, "410")
		}
		for _, status := range statuses {
			if _, ok := responses[status]; !ok {
				t.Fatalf("%s lacks response %s", routeName, status)
			}
		}
	}
	wakeResponses := objectAt(t, paths, "/v1/speech/wake-word/detect", "post", "responses")
	for _, status := range []string{"413", "502"} {
		if _, ok := wakeResponses[status]; !ok {
			t.Fatalf("wake-word route lacks response %s", status)
		}
	}
	decodeResponses := objectAt(t, paths, "/v1/speech/decode", "post", "responses")
	for _, status := range []string{"413", "415", "422", "502"} {
		if _, ok := decodeResponses[status]; !ok {
			t.Fatalf("speech decode route lacks response %s", status)
		}
	}
	weatherResponses := objectAt(t, paths, "/v1/weather/current", "get", "responses")
	if _, ok := weatherResponses["502"]; !ok {
		t.Fatal("weather route lacks 502 provider response")
	}
	password := objectAt(t, paths, "/v1/admin/users/{id}/reset-password", "post", "requestBody", "content", "application/json", "schema", "properties", "password")
	if password["minLength"] != float64(10) || password["maxLength"] != float64(72) {
		t.Fatalf("password reset bounds drifted: %#v", password)
	}

	deviceRoutes := map[string][]string{"/v1/device/events": {"post"}, "/v1/device/actions/results": {"post"}}
	for routeName, methods := range deviceRoutes {
		routeSpec := objectAt(t, paths, routeName)
		if len(routeSpec) != len(methods) {
			t.Fatalf("device route %s methods are not POST-only", routeName)
		}
		op := objectAt(t, routeSpec, "post")
		if objectAt(t, op, "requestBody")["required"] != true {
			t.Fatalf("device route %s body must be required", routeName)
		}
		security, ok := op["security"].([]any)
		if !ok || !reflect.DeepEqual(security, []any{map[string]any{"bearerAuth": []any{}}}) {
			t.Fatalf("device route %s must declare bearer security", routeName)
		}
		responses := objectAt(t, op, "responses")
		expectedStatuses := []string{"200", "400", "401", "403", "404", "409"}
		if routeName == "/v1/device/events" {
			expectedStatuses = []string{"200", "400", "401", "403", "409"}
		}
		if !reflect.DeepEqual(sortedKeys(responses), expectedStatuses) {
			t.Fatalf("device route %s statuses are %v, want %v", routeName, sortedKeys(responses), expectedStatuses)
		}
		for _, status := range []string{"400", "401", "403", "409"} {
			if _, ok := objectAt(t, op, "responses")[status]; !ok {
				t.Fatalf("device route %s lacks %s", routeName, status)
			}
		}
		if _, ok := objectAt(t, op, "responses")["503"]; ok {
			t.Fatalf("device route %s advertises unconfirmed 503", routeName)
		}
		if routeName == "/v1/device/actions/results" {
			if _, ok := objectAt(t, op, "responses")["404"]; !ok {
				t.Fatal("device action route lacks 404")
			}
		}
	}
	eventRequest := objectAt(t, spec, "components", "schemas", "DeviceEventRequest")
	if !reflect.DeepEqual(stringSlice(t, eventRequest["required"]), []string{"event_id", "kind", "occurred_at", "data"}) {
		t.Fatal("device event request required fields changed")
	}
	assertExactProperties(t, eventRequest, []string{"data", "event_id", "kind", "occurred_at"})
	assertIdentifierSchema(t, eventRequest, "event_id")
	kind := objectAt(t, eventRequest, "properties", "kind")
	if kind["minLength"] != float64(1) || kind["maxLength"] != float64(64) || kind["pattern"] != "^[a-z][a-z0-9_.-]{0,63}$" {
		t.Fatal("device event kind schema changed")
	}
	actionRequest := objectAt(t, spec, "components", "schemas", "DeviceActionResultRequest")
	if !reflect.DeepEqual(stringSlice(t, actionRequest["required"]), []string{"request_id", "action_id", "result"}) {
		t.Fatal("device action request required fields changed")
	}
	assertExactProperties(t, actionRequest, []string{"action_id", "details", "request_id", "result"})
	assertIdentifierSchema(t, actionRequest, "request_id")
	assertIdentifierSchema(t, actionRequest, "action_id")
	if !reflect.DeepEqual(objectAt(t, actionRequest, "properties", "result")["enum"], []any{"success", "failed", "unsupported", "cancelled", "completed"}) {
		t.Fatal("device action result enum changed")
	}
	eventResponse := objectAt(t, paths, "/v1/device/events", "post", "responses", "200", "content", "application/json", "schema")
	if !reflect.DeepEqual(stringSlice(t, eventResponse["required"]), []string{"accepted", "replayed", "generation", "event_id"}) {
		t.Fatal("device event response required fields changed")
	}
	assertExactProperties(t, eventResponse, []string{"accepted", "event_id", "generation", "replayed"})
	assertIdentifierSchema(t, eventResponse, "event_id")
	actionResponse := objectAt(t, paths, "/v1/device/actions/results", "post", "responses", "200", "content", "application/json", "schema")
	if !reflect.DeepEqual(stringSlice(t, actionResponse["required"]), []string{"accepted", "replayed", "generation", "request_id", "action_id"}) {
		t.Fatal("device action response required fields changed")
	}
	assertExactProperties(t, actionResponse, []string{"accepted", "action_id", "generation", "replayed", "request_id"})
	assertIdentifierSchema(t, actionResponse, "request_id")
	assertIdentifierSchema(t, actionResponse, "action_id")
	checkout := objectAt(t, paths, "/sandbox/checkout/{id}")
	if len(checkout) != 1 {
		t.Fatal("checkout must be GET-only")
	}
	checkoutOp := objectAt(t, checkout, "get")
	if !reflect.DeepEqual(sortedKeys(objectAt(t, checkoutOp, "responses")), []string{"200", "404", "405"}) {
		t.Fatal("checkout status set changed")
	}
	assertExactSecurity(t, checkoutOp, []any{})
	if !reflect.DeepEqual(sortedKeys(objectAt(t, checkoutOp, "responses", "200", "content")), []string{"text/html; charset=utf-8"}) {
		t.Fatal("checkout success media changed")
	}
	if objectAt(t, checkoutOp, "responses", "404", "content", "application/json", "schema")["$ref"] != "#/components/schemas/ErrorBody" {
		t.Fatal("checkout 404 must use ErrorBody")
	}
	if _, ok := objectAt(t, checkoutOp, "responses", "405")["content"]; ok {
		t.Fatal("checkout 405 must not claim a body")
	}
	download := objectAt(t, paths, "/downloads/{name}")
	if len(download) != 2 {
		t.Fatal("download must publish GET and HEAD")
	}
	for _, method := range []string{"get", "head"} {
		op := objectAt(t, download, method)
		responses := objectAt(t, op, "responses")
		if !reflect.DeepEqual(sortedKeys(responses), []string{"200", "404"}) {
			t.Fatalf("download %s statuses are %v", method, sortedKeys(responses))
		}
		if _, ok := responses["200"].(map[string]any)["content"]; ok {
			t.Fatalf("download %s fixes success media", method)
		}
		serialized, _ := json.Marshal(op)
		for _, claim := range []string{"Content-Type", "Cache-Control", "Content-Length", "Accept-Ranges", "Content-Range", "TTS"} {
			if strings.Contains(string(serialized), claim) {
				t.Fatalf("download %s claims delegated behavior: %s", method, claim)
			}
		}
		assertExactSecurity(t, op, []any{})
	}
	adminMethods := map[string][]string{"/v1/admin/runtime/config": {"get", "put"}, "/v1/admin/operations": {"get"}, "/v1/admin/users": {"get", "post", "put"}, "/v1/admin/users/{id}": {"get", "post", "put", "delete"}, "/v1/admin/users/{id}/reset-password": {"post"}, "/v1/admin/devices": {"get", "post", "put"}, "/v1/admin/devices/{id}": {"get", "post", "put", "delete"}, "/v1/admin/products": {"get", "post", "put", "delete"}, "/v1/admin/products/{id}": {"get", "post", "put", "delete"}, "/v1/admin/content": {"get", "post", "put", "delete"}, "/v1/admin/content/{id}": {"get", "post", "put", "delete"}, "/v1/admin/releases": {"get", "post", "put", "delete"}, "/v1/admin/releases/{id}": {"get", "post", "put", "delete"}, "/v1/admin/activation-codes": {"get", "post"}, "/v1/admin/activation-codes/{id}": {"get", "post", "put", "delete"}, "/v1/admin/link/{code}/complete": {"post"}, "/v1/admin/payments": {"get"}, "/v1/admin/diagnostics": {"get"}, "/v1/admin/history": {"get"}, "/v1/admin/overview": {"get"}, "/v1/admin/premium-local/{id}": {"get", "put", "delete"}, "/v1/admin/config": {"get", "put"}, "/v1/admin/providers": {"get", "put"}, "/v1/admin/ai/providers": {"get", "put"}, "/v1/admin/ai/providers/test": {"post"}, "/v1/admin/managed/config": {"get", "put"}, "/v1/admin/managed/roads": {"get", "post"}, "/v1/admin/managed/roads/{id}": {"put", "delete"}, "/v1/admin/managed/roads/import": {"post"}, "/v1/admin/managed/roads/import-kiki": {"post"}, "/v1/admin/managed/feedback": {"get", "post"}, "/v1/admin/managed/feedback/{id}": {"patch"}, "/v1/admin/managed/news": {"get", "post"}, "/v1/admin/managed/news/{id}": {"get", "put", "delete"}, "/v1/admin/managed/news/{id}/audio": {"post"}, "/v1/admin/managed/news/{id}/job": {"get"}}
	for routeName, expected := range adminMethods {
		actual := objectAt(t, paths, routeName)
		sort.Strings(expected)
		if !reflect.DeepEqual(sortedKeys(actual), expected) {
			t.Fatalf("admin route %s methods are %v, want %v", routeName, sortedKeys(actual), expected)
		}
		for _, method := range expected {
			assertExactSecurity(t, objectAt(t, actual, method), []any{map[string]any{"bearerAuth": []any{}}})
		}
	}
	managedAudioEnqueue := objectAt(t, paths, "/v1/admin/managed/news/{id}/audio", "post")
	if !reflect.DeepEqual(sortedKeys(objectAt(t, managedAudioEnqueue, "responses")), []string{"202", "400", "401", "403", "503"}) {
		t.Fatalf("managed-news audio enqueue statuses changed: %v", sortedKeys(objectAt(t, managedAudioEnqueue, "responses")))
	}
	activationCollection := objectAt(t, paths, "/v1/admin/activation-codes")
	if !reflect.DeepEqual(sortedKeys(objectAt(t, activationCollection, "get", "responses")), []string{"200", "400", "401", "403", "503"}) || !reflect.DeepEqual(sortedKeys(objectAt(t, activationCollection, "post", "responses")), []string{"201", "400", "401", "403", "503"}) {
		t.Fatal("activation-code collection status sets changed")
	}
	activationItem := objectAt(t, paths, "/v1/admin/activation-codes/{id}")
	activationGet := objectAt(t, activationItem, "get")
	if objectAt(t, activationGet, "responses", "200", "content", "application/json", "schema")["$ref"] != "#/components/schemas/ActivationCode" {
		t.Fatal("activation-code item GET must return ActivationCode")
	}
	activationPost := objectAt(t, activationItem, "post")
	activationPostRequest := objectAt(t, activationPost, "requestBody", "content", "application/json", "schema")
	if !reflect.DeepEqual(sortedKeys(objectAt(t, activationPostRequest, "properties")), []string{"count", "expires_at", "product_id", "uses"}) || !reflect.DeepEqual(stringSlice(t, activationPostRequest["required"]), []string{"product_id"}) {
		t.Fatal("activation-code item POST must use its creation request schema")
	}
	if objectAt(t, activationPost, "responses", "201", "content", "application/json", "schema")["$ref"] != "#/components/schemas/ActivationCodeList" {
		t.Fatal("activation-code item POST must return ActivationCodeList")
	}
	activationPut := objectAt(t, activationItem, "put")
	if !reflect.DeepEqual(sortedKeys(objectAt(t, activationPut, "responses")), []string{"200", "400", "401", "403", "503"}) || objectAt(t, activationPut, "responses", "200", "content", "application/json", "schema")["$ref"] != "#/components/schemas/ActivationCodeUpdate" {
		t.Fatal("activation-code item PUT contract changed")
	}
	activationDelete := objectAt(t, activationItem, "delete")
	if !reflect.DeepEqual(sortedKeys(objectAt(t, activationDelete, "responses")), []string{"200", "400", "401", "403", "503"}) || objectAt(t, activationDelete, "responses", "200", "content", "application/json", "schema")["$ref"] != "#/components/schemas/OK" {
		t.Fatal("activation-code item DELETE contract changed")
	}
	feedback := objectAt(t, paths, "/v1/admin/managed/feedback", "post")
	message := objectAt(t, feedback, "requestBody", "content", "application/json", "schema", "properties", "message")
	if message["maxLength"] != float64(4000) || !strings.Contains(strings.ToLower(feedback["description"].(string)), "administrator-only") {
		t.Fatal("admin feedback correction missing")
	}
	if _, ok := objectAt(t, feedback, "responses")["201"]; !ok {
		t.Fatal("admin feedback lacks 201")
	}
	for _, route := range []string{"/v1/tts/audio/{id}", "/v1/news/managed/{id}/audio"} {
		for _, method := range []string{"get", "head"} {
			operation := objectAt(t, paths, route, method)
			for _, status := range []string{"200", "206"} {
				assertSpeechMedia(t, route+" "+method+" "+status, objectAt(t, operation, "responses", status, "content"), []string{"audio/wav", "audio/mpeg"})
			}
			statuses := []string{"200", "206", "416", "404", "410", "405", "409", "500", "400", "401", "403", "503"}
			if route == "/v1/tts/audio/{id}" {
				statuses = []string{"200", "206", "416", "400", "401", "403", "410", "503"}
			}
			sort.Strings(statuses)
			if !reflect.DeepEqual(sortedKeys(objectAt(t, operation, "responses")), statuses) {
				t.Fatalf("audio route %s %s statuses changed", route, method)
			}
			if route == "/v1/news/managed/{id}/audio" {
				assertExactSecurity(t, operation, []any{map[string]any{"bearerAuth": []any{}}})
				if !reflect.DeepEqual(sortedKeys(objectAt(t, operation, "responses", "200", "headers")), []string{"Cache-Control", "Content-Type"}) {
					t.Fatal("managed-news success headers changed")
				}
				for _, status := range []string{"206", "416"} {
					if len(objectAt(t, operation, "responses", status, "headers")) != 0 {
						t.Fatalf("managed-news %s claims delegated range headers", status)
					}
				}
			}
			if route == "/v1/tts/audio/{id}" {
				if _, ok := objectAt(t, operation, "responses", "206", "headers")["Content-Range"]; !ok {
					t.Fatal("TTS 206 lacks Content-Range")
				}
				for _, header := range []string{"Content-Range", "Content-Length"} {
					if _, ok := objectAt(t, operation, "responses", "416", "headers")[header]; !ok {
						t.Fatalf("TTS 416 lacks %s", header)
					}
				}
			}
		}
	}
	generatorPath := filepath.Join(root, "backend", "generate_openapi.py")
	generatorBefore, err := os.ReadFile(generatorPath)
	if err != nil {
		t.Fatal(err)
	}
	tmp, err := os.MkdirTemp("", "tn-openapi-contract-*")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(tmp) })
	output := filepath.Join(tmp, "openapi.json")
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	python := "python"
	if py, e := exec.LookPath("py"); e == nil {
		python = py
	}
	command := exec.CommandContext(ctx, python, "-B", "-I", generatorPath, "--output", output)
	command.Dir = tmp
	if out, err := command.CombinedOutput(); err != nil {
		t.Fatalf("isolated generator failed: %v\n%s", err, out)
	}
	generated, err := os.ReadFile(output)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(generated, artifact) {
		t.Fatal("generated artifact bytes differ")
	}
	var generatedSpec, canonicalSpec map[string]any
	if json.Unmarshal(generated, &generatedSpec) != nil || json.Unmarshal(artifact, &canonicalSpec) != nil || !reflect.DeepEqual(generatedSpec, canonicalSpec) {
		t.Fatal("generated artifact differs")
	}
	if !reflect.DeepEqual(generatorBefore, mustRead(t, generatorPath)) {
		t.Fatal("generator changed")
	}
}
func mustRead(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}
