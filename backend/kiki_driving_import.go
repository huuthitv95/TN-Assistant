package main

import (
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// Kiki driving-info-gateway payload import (FEAT-009 last-mile).
//
// The original app downloads speedlimit/speedcam records per area from its
// gateway and matches them on-device. TN cannot download that feed without a
// valid Kiki user token (the gateway answers -10 "Invalid user token" before
// any data), so this endpoint accepts gateway-shaped payloads an operator
// obtains once (e.g. from the original app's own cache or an authorized
// account session) and converts them into the verified managed_roads schema.
// Nothing here invents speeds: records without a usable limit stay unknown
// (max_speed omitted), coordinates/bearings are validated, malformed rows are
// rejected per-item instead of poisoning the batch, and the legacy provider
// bridge in driving.go keeps its existing authority semantics.

// kikiGatewayRecord is one row of the gateway "data" array. Keys are the
// original protocol's (confirmed in the original smali parsers): latitude,
// longitude, bearing, max_speed (speedlimit) / speed_max (speedcam), type,
// name, id_sy, distance.
type kikiGatewayRecord struct {
	Area      string
	Latitude  float64
	Longitude float64
	Bearing   float64
	MaxSpeed  *float64
	Name      string
	Type      string
	IDSY      float64
	Present   map[string]bool
}

func kikiFieldPresent(m Object, key string) bool {
	_, ok := m[key]
	return ok
}

func kikiNumber(m Object, key string) (float64, bool) {
	v, ok := m[key].(float64)
	if !ok || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, false
	}
	return v, true
}

// convertKikiRecord maps one gateway row to a managed_roads candidate. The
// second return value is a machine-readable rejection reason; "" means the
// candidate passed full validateManagedRoad validation (including segment
// geometry rules when present).
func convertKikiRecord(m Object, area string) (Object, string) {
	present := map[string]bool{}
	for _, key := range []string{"latitude", "longitude", "bearing", "max_speed", "speed_max", "name", "type", "id_sy", "distance", "road_group", "start_latitude", "start_longitude", "end_latitude", "end_longitude"} {
		present[key] = kikiFieldPresent(m, key)
	}
	lat, okLat := kikiNumber(m, "latitude")
	lon, okLon := kikiNumber(m, "longitude")
	if !okLat || !okLon || lat < -90 || lat > 90 || lon < -180 || lon > 180 {
		return nil, "INVALID_COORDINATES"
	}
	out := Object{
		"kind":              "road",
		"latitude":          lat,
		"longitude":         lon,
		"source":            "kiki-driving-info-gateway",
		"license":           "operator-supplied from owner-authorized original app data; third-party terms apply — see PROJECT_PROGRESS.md ROAD-002",
		"source_updated_at": str(m, "source_updated_at"),
	}
	if area == "speedcam" {
		out["kind"] = "camera"
	}
	if b, okB := kikiNumber(m, "bearing"); okB && b >= 0 && b < 360 {
		out["bearing"] = b
	} else {
		// Managed schema requires a bearing; a point without one cannot be
		// direction-matched honestly. Keep the record but mark direction
		// unknown via bearing 0 only for cameras; roads are rejected.
		if area == "speedcam" {
			out["bearing"] = 0.0
			out["direction_unknown"] = true
		} else {
			return nil, "MISSING_BEARING"
		}
	}
	speedKey := "max_speed"
	if area == "speedcam" {
		speedKey = "speed_max"
	}
	if v, okS := kikiNumber(m, speedKey); okS && v >= 1 && v <= 200 {
		out["max_speed"] = v
	} else if present[speedKey] {
		// Present but unusable (0/negative/non-numeric): keep unknown, do not
		// synthesize a limit.
	} else if area == "speedcam" {
		if v, okS := kikiNumber(m, "max_speed"); okS && v >= 1 && v <= 200 {
			out["max_speed"] = v
		}
	}
	if present["name"] {
		if name := str(m, "name"); name != "" && len(name) <= 300 {
			out["name"] = name
		}
	}
	if area == "speedcam" {
		out["type"] = "701"
		if t := str(m, "type"); t != "" && len(t) <= 32 {
			out["type"] = t
		}
	}
	// Stable deterministic id from gateway identity when available.
	idBase := ""
	if present["id_sy"] {
		if v, okID := kikiNumber(m, "id_sy"); okID {
			idBase = "kiki-" + area + "-" + strings.TrimRight(strings.TrimRight(floatText(v), "0"), ".")
		}
	}
	if idBase == "" {
		idBase = "kiki-" + area + "-" + floatText(lat) + "-" + floatText(lon)
	}
	if idBase == "-" || idBase == "kiki-"+area+"--" {
		return nil, "INVALID_ID"
	}
	out["id"] = idBase
	// Optional segment geometry passes through untouched; validateManagedRoad
	// enforces completeness/heading/midpoint rules.
	for _, key := range []string{"start_latitude", "start_longitude", "end_latitude", "end_longitude"} {
		if present[key] {
			if v, okV := kikiNumber(m, key); okV {
				out[key] = v
			} else {
				return nil, "INVALID_SEGMENT"
			}
		}
	}
	if present["road_group"] {
		if g := str(m, "road_group"); g != "" && len(g) <= 160 {
			out["road_group"] = g
		} else if present["start_latitude"] {
			return nil, "INVALID_ROAD_GROUP"
		}
	}
	if e := validateManagedRoad(out); e != nil {
		return nil, "VALIDATION_FAILED"
	}
	return out, ""
}

func floatText(v float64) string {
	// Compact deterministic rendering for ids (not for wire protocol).
	s := strings.TrimRight(strings.TrimRight(strconv.FormatFloat(v, 'f', -1, 64), "0"), ".")
	if s == "-0" || s == "" {
		return "0"
	}
	return s
}

// importKikiDrivingPayload converts a gateway-shaped payload
// {"code":<n>,"data":[...]} for one area into managed_roads rows. code must
// be 0; any other gateway code is an error (never coerced to empty success).
func (s *Server) importKikiDrivingPayload(area string, payload Object, sourceUpdatedAt string) (imported int, rejected []Object, err error) {
	if area != "speedlimit" && area != "speedcam" {
		return 0, nil, problem(400, "INVALID_AREA", "area must be speedlimit or speedcam")
	}
	codeRaw, hasCode := payload["code"]
	if !hasCode {
		return 0, nil, problem(400, "INVALID_PAYLOAD", "gateway payload must contain code")
	}
	code, codeOK := codeRaw.(float64)
	if !codeOK || code != 0 {
		return 0, nil, problem(502, "KIKI_GATEWAY_ERROR", "gateway payload code is not success; refusing to coerce to empty data")
	}
	rawData, hasData := payload["data"]
	if !hasData {
		return 0, nil, problem(400, "INVALID_PAYLOAD", "gateway payload must contain data array")
	}
	items, isArray := rawData.([]any)
	if !isArray {
		return 0, nil, problem(400, "INVALID_PAYLOAD", "gateway data must be an array")
	}
	if len(items) == 0 {
		return 0, nil, problem(400, "EMPTY_PAYLOAD", "gateway data array is empty")
	}
	if len(items) > 2000 {
		return 0, nil, problem(400, "PAYLOAD_TOO_LARGE", "gateway data array exceeds 2000 rows per import")
	}
	now := time.Now().UTC().Format(time.RFC3339)
	if sourceUpdatedAt == "" {
		sourceUpdatedAt = now
	}
	if _, e := time.Parse(time.RFC3339, sourceUpdatedAt); e != nil {
		return 0, nil, problem(400, "SOURCE_DATE_REQUIRED", "source_updated_at must be RFC3339")
	}
	candidates := []Object{}
	for index, item := range items {
		row, isObj := item.(map[string]any)
		if !isObj {
			rejected = append(rejected, Object{"index": index, "reason": "NOT_AN_OBJECT"})
			continue
		}
		obj := Object(row)
		obj["source_updated_at"] = sourceUpdatedAt
		converted, reason := convertKikiRecord(obj, area)
		if reason != "" || converted == nil {
			rejected = append(rejected, Object{"index": index, "reason": reason})
			continue
		}
		converted["source_updated_at"] = sourceUpdatedAt
		candidates = append(candidates, converted)
	}
	if len(candidates) == 0 {
		return 0, rejected, problem(400, "NO_VALID_RECORDS", "no gateway record passed managed validation")
	}
	tx, e := s.db.Begin()
	if e != nil {
		return 0, nil, e
	}
	defer tx.Rollback()
	for _, row := range candidates {
		row["updated_at"] = now
		if e := managedPutRoad(tx, row); e != nil {
			return 0, nil, e
		}
		imported++
	}
	if e := tx.Commit(); e != nil {
		return 0, nil, e
	}
	return imported, rejected, nil
}

// kikiImportHandler is POST /v1/admin/managed/roads/import-kiki.
// Admin RBAC is enforced by managedAPI before dispatch. The handler accepts
// either an enveloped gateway payload {"area":..., "payload":{...}} or the
// direct gateway envelope plus an "area" field, and never enables driving by
// itself: enablement remains the CAP-003 authority gate (PUT runtime config).
func (s *Server) kikiImportHandler(w http.ResponseWriter, r *http.Request, p *Principal, bodyMap Object) error {
	area := str(bodyMap, "area")
	payloadMap := bodyMap
	if nested, ok := bodyMap["payload"].(map[string]any); ok {
		payloadMap = Object(nested)
	}
	if area == "" {
		// Infer from envelope keys: speedcam rows carry speed_max/type.
		if data, ok := payloadMap["data"].([]any); ok && len(data) > 0 {
			if row, okRow := data[0].(map[string]any); okRow {
				if _, hasSpeedMax := row["speed_max"]; hasSpeedMax {
					area = "speedcam"
				} else {
					area = "speedlimit"
				}
			}
		}
	}
	sourceUpdatedAt := str(bodyMap, "source_updated_at")
	imported, rejected, e := s.importKikiDrivingPayload(area, payloadMap, sourceUpdatedAt)
	if e != nil {
		return e
	}
	send(w, 200, Object{
		"imported": imported,
		"rejected": rejected,
		"area":     area,
		"source":   "kiki-driving-info-gateway",
		"note":     "imported rows are inert until an administrator enables driving via the runtime-config authority gate (CAP-003)",
	})
	return nil
}
