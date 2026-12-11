package main

// REL-001 catalog/signature/update contract: the unauthenticated
// /v1/releases/latest endpoint serves only the highest published version for
// the requested application channel, never leaks the other channel or an
// unpublished draft, and the admin publish path enforces sha256/min_sdk/url
// validation. Rollback observation stays REL-002.

import (
	"testing"
)

func releaseFixture(id string, applicationID string, versionCode int, published bool) Object {
	return Object{
		"application_id": applicationID,
		"version_code":   versionCode,
		"version_name":   "26.12.test",
		"min_sdk":        21,
		"url":            "/downloads/tn-test.apk",
		"sha256":         "0a5e2ad663fb57f6ea1674f457ea7fb51b6fc9d095b59f86f08c987ab11e7aa6",
		"notes":          "test fixture",
		"published":      published,
		"id":             id,
	}
}

func TestLatestReleaseChannelIsolationAndHighestVersion(t *testing.T) {
	s := testServer(t)
	admin := adminToken(t, s)

	// Publish two preview versions and one production version; keep a draft.
	for _, item := range []Object{
		releaseFixture("rel-old-preview", "vn.tn.assistant.preview", 100, true),
		releaseFixture("rel-new-preview", "vn.tn.assistant.preview", 200, true),
		releaseFixture("rel-production", "vn.tn.assistant", 50, true),
		releaseFixture("rel-draft", "vn.tn.assistant.preview", 999, false),
	} {
		status, m := call(t, s, "POST", "/v1/admin/releases", admin, item)
		requireStatus(t, 200, status, m)
	}

	status, m := call(t, s, "GET", "/v1/releases/latest?application_id=vn.tn.assistant.preview", "", nil)
	requireStatus(t, 200, status, m)
	if m["available"] != true || integer(m, "version_code", 0) != 200 || str(m, "application_id") != "vn.tn.assistant.preview" || m["published"] != true {
		t.Fatalf("preview channel must serve only its highest published version: %#v", m)
	}
	if str(m, "sha256") != "0a5e2ad663fb57f6ea1674f457ea7fb51b6fc9d095b59f86f08c987ab11e7aa6" || integer(m, "min_sdk", 0) != 21 || str(m, "url") != "/downloads/tn-test.apk" {
		t.Fatalf("catalog must expose the exact signature/min_sdk/download contract: %#v", m)
	}

	status, m = call(t, s, "GET", "/v1/releases/latest?application_id=vn.tn.assistant", "", nil)
	requireStatus(t, 200, status, m)
	if m["available"] != true || integer(m, "version_code", 0) != 50 {
		t.Fatalf("production channel must not see preview releases: %#v", m)
	}

	// Unknown and legacy clients never receive a channel package.
	status, m = call(t, s, "GET", "/v1/releases/latest?application_id=vn.other.app", "", nil)
	requireStatus(t, 400, status, m)
	status, m = call(t, s, "GET", "/v1/releases/latest", "", nil)
	requireStatus(t, 200, status, m)
	if m["available"] != false {
		t.Fatalf("legacy client must not receive channel packages: %#v", m)
	}
}

func TestAdminReleasePublishValidation(t *testing.T) {
	s := testServer(t)
	admin := adminToken(t, s)
	guestToken := str(guest(t, s), "access_token")

	good := releaseFixture("rel-validate", "vn.tn.assistant.preview", 300, true)
	status, m := call(t, s, "POST", "/v1/admin/releases", guestToken, good)
	requireStatus(t, 403, status, m)

	for name, mutate := range map[string]func(Object){
		"short_hash":    func(o Object) { o["sha256"] = "abcd" },
		"bad_min_sdk":   func(o Object) { o["min_sdk"] = 15 },
		"bad_app_id":    func(o Object) { o["application_id"] = "vn.other.app" },
		"bad_version":   func(o Object) { o["version_code"] = 0 },
		"missing_flag":  func(o Object) { delete(o, "published") },
		"external_url":  func(o Object) { o["url"] = "https://evil.example.com/apk.apk" },
		"traversal_url": func(o Object) { o["url"] = "/downloads/../secrets" },
	} {
		bad := releaseFixture("rel-bad", "vn.tn.assistant.preview", 400, true)
		mutate(bad)
		status, m := call(t, s, "POST", "/v1/admin/releases", admin, bad)
		if status != 400 {
			t.Fatalf("%s: invalid release must be rejected with 400, got %d: %#v", name, status, m)
		}
	}
}
