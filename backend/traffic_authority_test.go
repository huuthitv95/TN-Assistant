package main

// Verifies the /v1/traffic/config authority gate end-to-end: the managed
// runtime config record (config/runtime via PUT /v1/admin/runtime/config) is
// the only source that can set DrivingEnabled, row presence in managed_roads
// never yields an enabled switch, and the legacy public config record is never
// consulted in independent mode. Closes the testable half of the CAP-003
// coverage acceptance gate; provider enablement stays ROAD-002.

import (
	"encoding/json"
	"testing"
)

func TestTrafficConfigAuthorityGate(t *testing.T) {
	s := independentTestServer(t)
	g := guest(t, s)
	token := str(g, "access_token")
	admin := adminToken(t, s)

	// Disabled by default: managed runtime exists but driving is disabled.
	status, m := call(t, s, "GET", "/v1/traffic/config", token, nil)
	requireStatus(t, 200, status, m)
	if m["enabled"] == true || m["configured"] == true || str(m, "status") != "DISABLED" || str(m, "reason") != "disabled_by_admin" {
		t.Fatalf("default independent traffic config must be DISABLED/disabled_by_admin: %#v", m)
	}

	// Enabling driving through the authoritative managed runtime config with no
	// managed roads: NOT_READY, never enabled. The runtime config requires the
	// full document against base_revision 1 (initialized at server open).
	config := Object{"runtime_mode": "independent", "cost_policy": "free_only", "legacy_fallback": false, "asr_url": "http://127.0.0.1:8091", "tts_url": "http://127.0.0.1:8092", "tts_voice": "Thùy Dung", "max_devices": 100, "speech_queue_limit": 4, "driving_enabled": true, "news_enabled": false}
	status, m = call(t, s, "PUT", "/v1/admin/runtime/config", admin, Object{"base_revision": 1, "config": config})
	requireStatus(t, 200, status, m)
	if m["driving_enabled"] != true || str(m, "runtime_mode") != "independent" {
		t.Fatalf("runtime config PUT must persist driving_enabled in independent mode: %#v", m)
	}
	status, m = call(t, s, "GET", "/v1/traffic/config", token, nil)
	requireStatus(t, 200, status, m)
	if m["configured"] != true || m["enabled"] == true || str(m, "status") != "NOT_READY" || str(m, "reason") != "enabled_but_licensed_data_or_runtime_acceptance_missing" {
		t.Fatalf("enabled without coverage must be NOT_READY and never enabled: %#v", m)
	}

	// Managed road rows present: PARTIAL with disclosure reason, still not enabled.
	status, m = call(t, s, "POST", "/v1/admin/managed/roads", admin, managedFixtureRoad("road-cap3", 50.0))
	requireStatus(t, 200, status, m)
	status, m = call(t, s, "GET", "/v1/traffic/config", token, nil)
	requireStatus(t, 200, status, m)
	if m["configured"] != true || m["enabled"] == true || str(m, "status") != "PARTIAL" || str(m, "reason") != "coverage_and_speed_unknowns_must_be_disclosed_per_request" {
		t.Fatalf("row presence must stay PARTIAL and never flip enabled: %#v", m)
	}
}

func TestTrafficConfigIgnoresLegacyRecordWhenIndependent(t *testing.T) {
	s := independentTestServer(t)
	g := guest(t, s)
	token := str(g, "access_token")

	// Seed a legacy public-config record that claims traffic is enabled. The
	// managed runtime must ignore it and keep reporting DISABLED.
	legacy := Object{"enabled": true, "configured": true, "status": "AVAILABLE", "reason": "legacy_ok"}
	raw, err := json.Marshal(legacy)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec("INSERT OR REPLACE INTO records(kind,id,owner,data,created_at) VALUES('config','traffic','',?,?)", string(raw), now()); err != nil {
		t.Fatal(err)
	}
	status, m := call(t, s, "GET", "/v1/traffic/config", token, nil)
	requireStatus(t, 200, status, m)
	if m["enabled"] == true || str(m, "status") != "DISABLED" {
		t.Fatalf("legacy config record leaked into independent traffic authority: %#v", m)
	}
}
