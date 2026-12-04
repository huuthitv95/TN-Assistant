package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func staticTestServer(t *testing.T, staticDir string) *Server {
	t.Helper()
	return &Server{cfg: Config{StaticDir: staticDir}}
}

func serveStaticTestRequest(t *testing.T, s *Server, requestPath string) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequest(http.MethodGet, requestPath, nil)
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, r)
	return w
}

func TestHandlerStaticTraversalDoesNotEscape(t *testing.T) {
	root := t.TempDir()
	static := filepath.Join(root, "static")
	if err := os.Mkdir(static, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(static, "index.html"), []byte("index"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "secret.txt"), []byte("secret"), 0o644); err != nil {
		t.Fatal(err)
	}

	s := staticTestServer(t, static)
	for _, requestPath := range []string{"/../secret.txt", "/%2e%2e/secret.txt"} {
		w := serveStaticTestRequest(t, s, requestPath)
		if w.Code != http.StatusBadRequest {
			t.Fatalf("%s: status=%d body=%q", requestPath, w.Code, w.Body.String())
		}
		if strings.Contains(w.Body.String(), "secret") {
			t.Fatalf("%s: outside content leaked: %q", requestPath, w.Body.String())
		}
	}
}

func TestHandlerStaticNormalFilesAndIndexFallback(t *testing.T) {
	root := t.TempDir()
	static := filepath.Join(root, "static")
	if err := os.Mkdir(static, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(static, "index.html"), []byte("index"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(static, "app.js"), []byte("app"), 0o644); err != nil {
		t.Fatal(err)
	}

	s := staticTestServer(t, static)
	for _, test := range []struct {
		name string
		path string
		want string
	}{
		{name: "file", path: "/app.js", want: "app"},
		{name: "root fallback", path: "/", want: "index"},
		{name: "spa fallback", path: "/dashboard/settings", want: "index"},
	} {
		t.Run(test.name, func(t *testing.T) {
			w := serveStaticTestRequest(t, s, test.path)
			if w.Code != http.StatusOK || w.Body.String() != test.want {
				t.Fatalf("status=%d body=%q", w.Code, w.Body.String())
			}
		})
	}
}

func TestHandlerStaticMissingRootPreservesServiceFallback(t *testing.T) {
	s := staticTestServer(t, filepath.Join(t.TempDir(), "missing-static"))
	w := serveStaticTestRequest(t, s, "/dashboard/settings")
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "Build admin and set TN_STATIC_DIR") {
		t.Fatalf("status=%d body=%q", w.Code, w.Body.String())
	}
}

func TestHandlerStaticSymlinkDoesNotEscape(t *testing.T) {
	root := t.TempDir()
	static := filepath.Join(root, "static")
	outside := filepath.Join(root, "outside")
	if err := os.MkdirAll(static, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(outside, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(static, "index.html"), []byte("index"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(outside, "secret.txt"), []byte("secret"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(static, "public")); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}

	w := serveStaticTestRequest(t, staticTestServer(t, static), "/public/secret.txt")
	if w.Code != http.StatusOK || w.Body.String() != "index" {
		t.Fatalf("status=%d body=%q", w.Code, w.Body.String())
	}
}

func TestHandlerStaticInTreeSymlinkStillServes(t *testing.T) {
	root := t.TempDir()
	static := filepath.Join(root, "static")
	assets := filepath.Join(static, "assets")
	if err := os.MkdirAll(assets, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(assets, "a.txt"), []byte("asset"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("assets", filepath.Join(static, "public")); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}

	w := serveStaticTestRequest(t, staticTestServer(t, static), "/public/a.txt")
	if w.Code != http.StatusOK || w.Body.String() != "asset" {
		t.Fatalf("status=%d body=%q", w.Code, w.Body.String())
	}
}

func TestHandlerStaticWindowsTraversalDoesNotEscape(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows filepath semantics required")
	}

	root := t.TempDir()
	static := filepath.Join(root, "static")
	if err := os.Mkdir(static, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "secret.txt"), []byte("secret"), 0o644); err != nil {
		t.Fatal(err)
	}

	s := staticTestServer(t, static)
	for _, requestPath := range []string{
		"/foo/..%5c..%5csecret.txt",
		"/foo/%2e%2e%5c%2e%2e%5csecret.txt",
	} {
		w := serveStaticTestRequest(t, s, requestPath)
		if w.Code != http.StatusBadRequest || strings.Contains(w.Body.String(), "secret") {
			t.Fatalf("%s: status=%d body=%q", requestPath, w.Code, w.Body.String())
		}
	}
}
