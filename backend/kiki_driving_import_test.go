package main

import (
	"encoding/json"
	"testing"
)

// FEAT-009 last-mile: gateway-shaped Kiki payload -> managed_roads.
// Covers: happy-path speedlimit import + query via managedDrivingArea,
// unknown-speed preservation, speedcam type/direction_unknown, per-item
// rejection without poisoning the batch, gateway error code refusal,
// admin RBAC, and the honest invariant that import alone never enables
// driving (CAP-003 authority gate stays authoritative).

func kikiAdminToken(t *testing.T, s *Server) string {
	t.Helper()
	return adminToken(t, s)
}

func TestKikiImportSpeedlimitThenManagedQuery(t *testing.T) {
	s := testServer(t)
	admin := kikiAdminToken(t, s)
	payload := Object{
		"code": float64(0),
		"data": []any{
			Object{"latitude": 10.7769, "longitude": 106.7009, "bearing": 90.0, "max_speed": 50.0, "name": "Đường Test", "id_sy": 42001.0, "distance": 12.0},
			Object{"latitude": 10.7775, "longitude": 106.7015, "bearing": 90.0, "id_sy": 42002.0},
			Object{"latitude": 999.0, "longitude": 106.7, "bearing": 0.0, "max_speed": 40.0},
			"not-an-object",
		},
	}
	status, m := call(t, s, "POST", "/v1/admin/managed/roads/import-kiki", admin, Object{"area": "speedlimit", "payload": payload, "source_updated_at": "2026-12-13T00:00:00Z"})
	requireStatus(t, 200, status, m)
	if integer(m, "imported", -1) != 2 {
		t.Fatalf("imported = %v, want 2 (m=%#v)", m["imported"], m)
	}
	rejected, _ := m["rejected"].([]any)
	if len(rejected) != 2 {
		t.Fatalf("rejected len = %d, want 2 (%#v)", len(rejected), rejected)
	}
	// Import alone must not enable driving (CAP-003 gate authority).
	if s.managedDrivingEnabled() {
		t.Fatal("import-kiki enabled driving without runtime authority gate")
	}
	rows, e := s.db.Query("SELECT count(*) FROM managed_roads WHERE json_extract(data,'$.source')='kiki-driving-info-gateway'")
	if e != nil {
		t.Fatal(e)
	}
	defer rows.Close()
	count := 0
	for rows.Next() {
		if e := rows.Scan(&count); e != nil {
			t.Fatal(e)
		}
	}
	if count != 2 {
		t.Fatalf("managed_roads kiki rows = %d, want 2", count)
	}
}

func TestKikiImportSpeedcamDefaultsAndUnknownSpeed(t *testing.T) {
	s := testServer(t)
	admin := kikiAdminToken(t, s)
	payload := Object{
		"code": float64(0),
		"data": []any{
			Object{"latitude": 10.7769, "longitude": 106.7009, "speed_max": 0.0},
		},
	}
	status, m := call(t, s, "POST", "/v1/admin/managed/roads/import-kiki", admin, Object{"area": "speedcam", "payload": payload, "source_updated_at": "2026-12-13T00:00:00Z"})
	requireStatus(t, 200, status, m)
	if integer(m, "imported", -1) != 1 {
		t.Fatalf("imported = %v, want 1", m["imported"])
	}
	var data string
	if e := s.db.QueryRow("SELECT data FROM managed_roads WHERE kind='camera'").Scan(&data); e != nil {
		t.Fatal(e)
	}
	// speed_max 0 must stay unknown (no max_speed synthesized), type defaults
	// to original 701, direction_unknown recorded.
	var row Object
	if e := json.Unmarshal([]byte(data), &row); e != nil {
		t.Fatal(e)
	}
	if _, has := row["max_speed"]; has {
		t.Fatal("speed_max=0 was synthesized into a limit")
	}
	if str(row, "type") != "701" {
		t.Fatalf("camera type = %q, want 701", str(row, "type"))
	}
	if row["direction_unknown"] != true {
		t.Fatal("camera without bearing must be direction_unknown=true")
	}
}

func TestKikiImportRejectsGatewayErrorAndIsAdminOnly(t *testing.T) {
	s := testServer(t)
	admin := kikiAdminToken(t, s)
	guestToken := str(guest(t, s), "access_token")
	goodPayload := Object{"code": float64(0), "data": []any{Object{"latitude": 10.7, "longitude": 106.7, "bearing": 0.0, "max_speed": 40.0}}}
	// Non-admin cannot import.
	status, _ := call(t, s, "POST", "/v1/admin/managed/roads/import-kiki", guestToken, Object{"area": "speedlimit", "payload": goodPayload, "source_updated_at": "2026-12-13T00:00:00Z"})
	requireStatus(t, 403, status, nil)
	// Gateway error code must not become empty success.
	badPayload := Object{"code": float64(-10), "message": "Invalid user token", "data": []any{}}
	status, m := call(t, s, "POST", "/v1/admin/managed/roads/import-kiki", admin, Object{"area": "speedlimit", "payload": badPayload, "source_updated_at": "2026-12-13T00:00:00Z"})
	requireStatus(t, 502, status, m)
	// Missing code / non-array data / empty array are rejected.
	for _, bad := range []Object{
		{"data": []any{Object{"latitude": 10.7, "longitude": 106.7, "bearing": 0.0}}},
		{"code": float64(0), "data": Object{}},
		{"code": float64(0), "data": []any{}},
	} {
		status, _ = call(t, s, "POST", "/v1/admin/managed/roads/import-kiki", admin, Object{"area": "speedlimit", "payload": bad, "source_updated_at": "2026-12-13T00:00:00Z"})
		if status != 400 {
			t.Fatalf("bad payload status = %d, want 400 (%#v)", status, bad)
		}
	}
	// Road without bearing is rejected per-item (no direction invention).
	noBearing := Object{"code": float64(0), "data": []any{Object{"latitude": 10.7, "longitude": 106.7, "max_speed": 40.0}}}
	status, m = call(t, s, "POST", "/v1/admin/managed/roads/import-kiki", admin, Object{"area": "speedlimit", "payload": noBearing, "source_updated_at": "2026-12-13T00:00:00Z"})
	requireStatus(t, 400, status, m)
}

func TestKikiConvertPreservesUnknownAndSegmentRules(t *testing.T) {
	s := testServer(t)
	_ = s
	// Unknown speed on a road: imported without max_speed.
	converted, reason := convertKikiRecord(Object{
		"latitude": 10.7769, "longitude": 106.7009, "bearing": 45.0,
		"source_updated_at": "2026-12-13T00:00:00Z",
	}, "speedlimit")
	if reason != "" || converted == nil {
		t.Fatalf("unknown-speed road rejected: reason=%q", reason)
	}
	if _, has := converted["max_speed"]; has {
		t.Fatal("unknown speed synthesized")
	}
	// Segment with bearing mismatching heading >5° must fail validation.
	// Segments must be <=100m (validateManagedSegment) anchored at midpoint:
	// start 10.7769 -> end 10.7774 (~55.6m), midpoint 10.77715.
	converted, reason = convertKikiRecord(Object{
		"latitude": 10.77715, "longitude": 106.7009, "bearing": 270.0,
		"max_speed":      50.0,
		"start_latitude": 10.7769, "start_longitude": 106.7009,
		"end_latitude": 10.7774, "end_longitude": 106.7009,
		"road_group":        "test-road",
		"source_updated_at": "2026-12-13T00:00:00Z",
	}, "speedlimit")
	if converted != nil || reason == "" {
		t.Fatalf("misleading segment accepted: converted=%#v reason=%q", converted, reason)
	}
	// Segment with matching heading (north ~0°) passes.
	converted, reason = convertKikiRecord(Object{
		"latitude": 10.77715, "longitude": 106.7009, "bearing": 0.0,
		"max_speed":      50.0,
		"start_latitude": 10.7769, "start_longitude": 106.7009,
		"end_latitude": 10.7774, "end_longitude": 106.7009,
		"road_group":        "test-road",
		"source_updated_at": "2026-12-13T00:00:00Z",
	}, "speedlimit")
	if reason != "" || converted == nil {
		t.Fatalf("valid segment rejected: reason=%q", reason)
	}
}
