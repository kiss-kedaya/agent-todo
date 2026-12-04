package main

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestCompareSemver(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"0.1.2", "0.1.2", 0},
		{"v0.1.3", "0.1.2", 1},
		{"0.1.2", "v0.1.3", -1},
		{"v0.10.0", "v0.2.9", 1},
		{"1.0.0", "0.99.99", 1},
		{"0.1.2", "0.1.2-rc1", 1},
		{"0.1.2-rc1", "0.1.2", -1},
		{"0.1.2-beta.2", "0.1.2-beta.1", 1},
	}
	for _, tc := range cases {
		if got := compareSemver(tc.a, tc.b); got != tc.want {
			t.Errorf("compareSemver(%q, %q) = %d, want %d", tc.a, tc.b, got, tc.want)
		}
	}
}

func TestIsAllowedGitHubURL(t *testing.T) {
	if !isAllowedGitHubURL("https://github.com/kiss-kedaya/agent-todo/releases/latest", false) {
		t.Fatalf("expected github.com HTTPS to be allowed")
	}
	if !isAllowedGitHubURL("https://objects.githubusercontent.com/some/asset.zip", false) {
		t.Fatalf("expected objects.githubusercontent.com HTTPS to be allowed")
	}
	if isAllowedGitHubURL("http://github.com/kiss-kedaya/agent-todo", false) {
		t.Fatalf("expected plain HTTP github.com to be rejected")
	}
	if isAllowedGitHubURL("https://evil.example.com/payload.zip", false) {
		t.Fatalf("expected untrusted domain to be rejected")
	}
	if isAllowedGitHubURL("http://127.0.0.1:8080/test", false) {
		t.Fatalf("expected loopback rejected unless test flag set")
	}
	if !isAllowedGitHubURL("http://127.0.0.1:8080/test", true) {
		t.Fatalf("expected loopback allowed in test mode")
	}
}

func TestCheckAndApplyUpdateEndToEnd(t *testing.T) {
	tmp := newDesktopTestTempDir(t)
	exeSuffix := ""
	if runtime.GOOS == "windows" {
		exeSuffix = ".exe"
	}

	desktopExe := filepath.Join(tmp, "todo-desktop"+exeSuffix)
	cliExe := filepath.Join(tmp, "todo-cli"+exeSuffix)
	mcpExe := filepath.Join(tmp, "todo-mcp"+exeSuffix)
	for _, p := range []string{desktopExe, cliExe, mcpExe} {
		if err := os.WriteFile(p, []byte("old-binary-"+filepath.Base(p)), 0o755); err != nil {
			t.Fatalf("seed %s: %v", p, err)
		}
	}

	assetName := expectedReleaseAssetName(runtime.GOOS, runtime.GOARCH)
	if assetName == "" {
		t.Skipf("no release asset mapping for %s/%s", runtime.GOOS, runtime.GOARCH)
	}

	var archiveBytes []byte
	files := map[string][]byte{
		"todo-desktop" + exeSuffix: []byte("new-desktop-v0.2.0"),
		"todo-cli" + exeSuffix:     []byte("new-cli-v0.2.0"),
		"todo-mcp" + exeSuffix:     []byte("new-mcp-v0.2.0"),
	}
	if strings.HasSuffix(assetName, ".zip") {
		archiveBytes = buildTestZip(t, files)
	} else {
		archiveBytes = buildTestTarGz(t, files)
	}
	sum := sha256.Sum256(archiveBytes)
	validSHA := hex.EncodeToString(sum[:])

	tamperChecksum := false
	var serverURL string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/kiss-kedaya/agent-todo/releases/latest":
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(githubReleaseResponse{
				TagName:     "v0.2.0",
				HTMLURL:     "https://github.com/kiss-kedaya/agent-todo/releases/tag/v0.2.0",
				PublishedAt: "2026-12-03T00:00:00Z",
				Body:        "## Highlights\n- Faster sync\n- Smoother dropdowns",
				Assets: []githubReleaseAsset{
					{Name: assetName, BrowserDownloadURL: serverURL + "/download/" + assetName},
					{Name: "checksums.txt", BrowserDownloadURL: serverURL + "/download/checksums.txt"},
				},
			})
		case "/download/" + assetName:
			_, _ = w.Write(archiveBytes)
		case "/download/checksums.txt":
			hash := validSHA
			if tamperChecksum {
				hash = strings.Repeat("0", 64)
			}
			_, _ = w.Write([]byte(hash + "  " + assetName + "\n"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	serverURL = srv.URL

	cfg := updaterConfig{
		apiBaseURL:        srv.URL,
		httpClient:        srv.Client(),
		currentVersion:    "0.1.2",
		repoURL:           "https://github.com/kiss-kedaya/agent-todo",
		goos:              runtime.GOOS,
		goarch:            runtime.GOARCH,
		executablePath:    desktopExe,
		allowLocalTestURL: true,
		skipRelaunch:      true,
	}

	// 1. Check detects v0.2.0 > 0.1.2.
	info, err := checkForUpdatesWithConfig(context.Background(), cfg)
	if err != nil {
		t.Fatalf("checkForUpdatesWithConfig: %v", err)
	}
	if !info.HasUpdate || !info.CanAutoApply || info.LatestVersion != "0.2.0" {
		t.Fatalf("unexpected UpdateInfo: %+v", info)
	}

	// 2. Tampered SHA256 must abort without overwriting existing binary.
	tamperChecksum = true
	if _, _, err := applyUpdateWithConfig(context.Background(), cfg); err == nil || !strings.Contains(err.Error(), "SHA256") {
		t.Fatalf("expected SHA256 mismatch error, got: %v", err)
	}
	gotStillOld, _ := os.ReadFile(desktopExe)
	if string(gotStillOld) != "old-binary-"+filepath.Base(desktopExe) {
		t.Fatalf("binary modified despite SHA256 mismatch: %q", string(gotStillOld))
	}

	// 3. Valid SHA256 downloads, verifies, and swaps desktop + cli + mcp cleanly.
	tamperChecksum = false
	res, relaunch, err := applyUpdateWithConfig(context.Background(), cfg)
	if err != nil {
		t.Fatalf("applyUpdateWithConfig: %v", err)
	}
	if !res.Applied || res.LatestVersion != "0.2.0" || relaunch != desktopExe {
		t.Fatalf("unexpected apply result: %+v relaunch=%q", res, relaunch)
	}

	for name, expected := range files {
		got, err := os.ReadFile(filepath.Join(tmp, name))
		if err != nil {
			t.Fatalf("read updated %s: %v", name, err)
		}
		if string(got) != string(expected) {
			t.Fatalf("updated %s = %q, want %q", name, string(got), string(expected))
		}
	}

	// 4. CleanupStaleUpdateFiles removes .old files left after Windows swap.
	CleanupStaleUpdateFiles(desktopExe)
	if _, err := os.Stat(desktopExe + ".old"); !os.IsNotExist(err) {
		t.Fatalf("expected stale .old binary to be removed")
	}

	// 5. Same version reports HasUpdate=false.
	cfg.currentVersion = "0.2.0"
	upToDate, err := checkForUpdatesWithConfig(context.Background(), cfg)
	if err != nil {
		t.Fatalf("checkForUpdatesWithConfig up-to-date: %v", err)
	}
	if upToDate.HasUpdate {
		t.Fatalf("expected HasUpdate=false when already on 0.2.0, got %+v", upToDate)
	}
}

func TestBuildRelaunchArgsAndSummarizeHighlights(t *testing.T) {
	got := buildRelaunchArgs([]string{"--project", "/repo", "--wait-pid", "123", "--wait-pid=456", "--agent", "me"}, 999)
	want := []string{"--project", "/repo", "--agent", "me", "--wait-pid", "999"}
	if len(got) != len(want) {
		t.Fatalf("buildRelaunchArgs = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("buildRelaunchArgs[%d] = %q, want %q", i, got[i], want[i])
		}
	}

	body := "## Agent Todo\n### 一句话安装\n> blah\n### 本版亮点 / Highlights\n- **单实例锁修复**：防重开闪退\n- **热更新等待**：不再抢占句柄\n### Prebuilt Assets\n- zip"
	summary := summarizeReleaseNotes(body)
	if !strings.Contains(summary, "单实例锁修复") || strings.Contains(summary, "一句话安装") || strings.Contains(summary, "Prebuilt Assets") {
		t.Fatalf("unexpected summarized highlights:\n%s", summary)
	}
}

func TestResolveRestartExecutableAndTimestampedCleanup(t *testing.T) {
	tmp := newDesktopTestTempDir(t)
	canonical := filepath.Join(tmp, "todo-desktop.exe")
	hotSwapped := filepath.Join(tmp, "todo-desktop.exe.old.20261204123345233")
	if err := os.WriteFile(canonical, []byte("new-exe"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(hotSwapped, []byte("old-exe"), 0o755); err != nil {
		t.Fatal(err)
	}

	if got := resolveRestartExecutable(hotSwapped); got != canonical {
		t.Fatalf("resolveRestartExecutable(%q) = %q, want canonical %q", hotSwapped, got, canonical)
	}
	if got := resolveRestartExecutable(canonical); got != canonical {
		t.Fatalf("resolveRestartExecutable(%q) = %q, want %q", canonical, got, canonical)
	}

	// If canonical sibling does not exist, fall back cleanly to the current path.
	orphan := filepath.Join(tmp, "other-app.exe.old.123")
	if got := resolveRestartExecutable(orphan); got != orphan {
		t.Fatalf("resolveRestartExecutable(%q) = %q, want fallback %q", orphan, got, orphan)
	}

	// CleanupStaleUpdateFiles removes timestamped .old.* leftovers as well as .old.
	mcpOld := filepath.Join(tmp, "todo-mcp.exe.old.20261204123344938")
	if err := os.WriteFile(mcpOld, []byte("old-mcp"), 0o755); err != nil {
		t.Fatal(err)
	}
	CleanupStaleUpdateFiles(canonical)
	for _, p := range []string{hotSwapped, mcpOld} {
		if _, err := os.Stat(p); !os.IsNotExist(err) {
			t.Fatalf("expected timestamped stale file %s to be removed", p)
		}
	}
}

func buildTestZip(t *testing.T, files map[string][]byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, data := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatalf("zip create %s: %v", name, err)
		}
		if _, err := w.Write(data); err != nil {
			t.Fatalf("zip write %s: %v", name, err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("zip close: %v", err)
	}
	return buf.Bytes()
}

func buildTestTarGz(t *testing.T, files map[string][]byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for name, data := range files {
		hdr := &tar.Header{
			Name: name,
			Mode: 0o755,
			Size: int64(len(data)),
		}
		if err := tw.WriteHeader(hdr); err != nil {
			t.Fatalf("tar header %s: %v", name, err)
		}
		if _, err := tw.Write(data); err != nil {
			t.Fatalf("tar write %s: %v", name, err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatalf("tar close: %v", err)
	}
	if err := gz.Close(); err != nil {
		t.Fatalf("gzip close: %v", err)
	}
	return buf.Bytes()
}
