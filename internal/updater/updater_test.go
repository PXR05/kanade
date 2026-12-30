package updater

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestIsNewer(t *testing.T) {
	cases := []struct {
		latest, current string
		want            bool
	}{
		{"v1.1.0", "1.0.0", true},
		{"1.0.1", "v1.0.0", true},
		{"2.0.0", "1.9.9", true},
		{"v1.0.0", "1.0.0", false},
		{"v0.9.0", "1.0.0", false},
		{"v1.0.1", "1.0.0-dev", true},
		{"v1.0.0", "1.0.0-dev", false},
		{"v1.0.0", "dev", false},
	}
	for _, tc := range cases {
		if got := IsNewer(tc.latest, tc.current); got != tc.want {
			t.Errorf("IsNewer(%q, %q) = %v, want %v", tc.latest, tc.current, got, tc.want)
		}
	}
}

func TestAssetName(t *testing.T) {
	if got := AssetName("linux", "amd64"); got != "kanade-linux-amd64" {
		t.Fatalf("got %q", got)
	}
	if got := AssetName("windows", "amd64"); got != "kanade-windows-amd64.exe" {
		t.Fatalf("got %q", got)
	}
	if got := AssetName("darwin", "arm64"); got != "kanade-darwin-arm64" {
		t.Fatalf("got %q", got)
	}
}

func TestCheckAndApplyWithChecksum(t *testing.T) {
	payload := []byte("fake-kanade-v2-binary-payload")
	sum := sha256.Sum256(payload)
	hexSum := hex.EncodeToString(sum[:])
	asset := AssetName(runtime.GOOS, runtime.GOARCH)

	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/" + Repo + "/releases/latest":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"tag_name": "v2.0.0",
				"html_url": srv.URL + "/releases/v2.0.0",
				"assets": []map[string]string{
					{"name": asset, "browser_download_url": srv.URL + "/download/" + asset},
					{"name": "checksums.txt", "browser_download_url": srv.URL + "/download/checksums.txt"},
				},
			})
		case "/download/" + asset:
			_, _ = w.Write(payload)
		case "/download/checksums.txt":
			_, _ = fmt.Fprintf(w, "%s  %s\n", hexSum, asset)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	origBase := APIBase
	APIBase = srv.URL
	defer func() { APIBase = origBase }()

	target := filepath.Join(t.TempDir(), "kanade")
	if err := os.WriteFile(target, []byte("old-binary"), 0o755); err != nil {
		t.Fatal(err)
	}

	info, err := ApplyToPath(context.Background(), "1.0.0", target, nil)
	if err != nil {
		t.Fatalf("ApplyToPath failed: %v", err)
	}
	if !info.HasUpdate || info.Latest != "v2.0.0" {
		t.Fatalf("unexpected info: %+v", info)
	}
	gotBytes, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	if string(gotBytes) != string(payload) {
		t.Fatalf("binary not updated: got %q", string(gotBytes))
	}
}

func TestApplyRejectsChecksumMismatch(t *testing.T) {
	asset := AssetName(runtime.GOOS, runtime.GOARCH)
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/" + Repo + "/releases/latest":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"tag_name": "v2.0.0",
				"html_url": srv.URL + "/releases/v2.0.0",
				"assets": []map[string]string{
					{"name": asset, "browser_download_url": srv.URL + "/download/" + asset},
					{"name": "checksums.txt", "browser_download_url": srv.URL + "/download/checksums.txt"},
				},
			})
		case "/download/" + asset:
			_, _ = w.Write([]byte("corrupted-binary"))
		case "/download/checksums.txt":
			_, _ = fmt.Fprintf(w, "%s  %s\n", strings.Repeat("0", 64), asset)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	origBase := APIBase
	APIBase = srv.URL
	defer func() { APIBase = origBase }()

	target := filepath.Join(t.TempDir(), "kanade")
	if err := os.WriteFile(target, []byte("original"), 0o755); err != nil {
		t.Fatal(err)
	}

	_, err := ApplyToPath(context.Background(), "1.0.0", target, nil)
	if err == nil || !strings.Contains(strings.ToLower(err.Error()), "checksum") {
		t.Fatalf("expected checksum error, got %v", err)
	}
	gotBytes, _ := os.ReadFile(target)
	if string(gotBytes) != "original" {
		t.Fatalf("target binary modified despite checksum mismatch")
	}
}
