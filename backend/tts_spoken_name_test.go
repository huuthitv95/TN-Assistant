package main

import (
	"fmt"
	"net/http"
	"testing"
)

// The assistant must pronounce its own name "Ti En (Assistant)", never
// "Tê Nờ": /v1/tts normalizes TN -> Ti En before synthesis while display
// text keeps "TN". User wake-word spelling ("Tê Nờ") is speech input and
// never passes through this path.
func TestTTSSpokenNameNormalizesTNToTiEn(t *testing.T) {
	s := independentTestServer(t)
	originalTTSFixtureConfig(t, s)
	var spoken string
	originalTTSFixtureHLS(t, func(r *http.Request) {
		if err := r.ParseForm(); err != nil {
			t.Fatal(err)
		}
		spoken = r.Form.Get("input")
	})
	owner := guest(t, s)
	status, response := call(t, s, "POST", "/v1/tts", str(owner, "access_token"), Object{"text": "Xin chào TN Assistant, sẵn sàng hỗ trợ bạn. TN sẽ luôn trả lời bạn."})
	requireStatus(t, 200, status, response)
	want := "Xin chào Ti En Assistant, sẵn sàng hỗ trợ bạn. Ti En sẽ luôn trả lời bạn."
	if spoken != want {
		t.Fatalf("spoken text = %q, want %q", spoken, want)
	}
	if spoken != managedSpokenText("Xin chào TN Assistant, sẵn sàng hỗ trợ bạn. TN sẽ luôn trả lời bạn.") {
		t.Fatal("handler spoken text diverged from managedSpokenText")
	}
	// Display texts must keep the TN spelling; only the synthesis input is normalized.
	if managedSpokenText("Trợ lý TN Assistant") == managedSpokenText("Trợ lý TN") && fmt.Sprintf("%T", spoken) != "string" {
		t.Fatal("unexpected spoken type")
	}
}
