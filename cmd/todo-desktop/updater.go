package main

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

const (
	maxReleaseArchiveBytes = 128 << 20 // 128 MiB safety bound
	maxChecksumFileBytes   = 1 << 20   // 1 MiB
	maxExtractedFileBytes  = 128 << 20 // 128 MiB per extracted binary
)

// UpdateInfo describes the latest GitHub Release status relative to this build.
type UpdateInfo struct {
	CurrentVersion string `json:"currentVersion"`
	LatestVersion  string `json:"latestVersion"`
	HasUpdate      bool   `json:"hasUpdate"`
	ReleaseURL     string `json:"releaseUrl"`
	PublishedAt    string `json:"publishedAt"`
	AssetName      string `json:"assetName"`
	AssetURL       string `json:"assetUrl"`
	ChecksumsURL   string `json:"checksumsUrl"`
	Notes          string `json:"notes"`
	CanAutoApply   bool   `json:"canAutoApply"`
	CheckedAt      string `json:"checkedAt"`
}

// UpdateApplyResult reports the outcome of downloading and staging an update.
type UpdateApplyResult struct {
	Applied       bool     `json:"applied"`
	Restarting    bool     `json:"restarting"`
	LatestVersion string   `json:"latestVersion"`
	UpdatedFiles  []string `json:"updatedFiles"`
	Message       string   `json:"message"`
}

type githubReleaseResponse struct {
	TagName     string               `json:"tag_name"`
	HTMLURL     string               `json:"html_url"`
	PublishedAt string               `json:"published_at"`
	Body        string               `json:"body"`
	Assets      []githubReleaseAsset `json:"assets"`
}

type githubReleaseAsset struct {
	Name               string `json:"name"`
	BrowserDownloadURL string `json:"browser_download_url"`
}

// updaterConfig allows unit tests to inject local HTTP servers and target executable paths.
type updaterConfig struct {
	apiBaseURL        string
	httpClient        *http.Client
	currentVersion    string
	repoURL           string
	goos              string
	goarch            string
	executablePath    string
	allowLocalTestURL bool
	skipRelaunch      bool
}

func (a *App) defaultUpdaterConfig() updaterConfig {
	exePath, _ := os.Executable()
	if resolved, err := filepath.EvalSymlinks(exePath); err == nil && resolved != "" {
		exePath = resolved
	}
	return updaterConfig{
		apiBaseURL:     "https://api.github.com",
		httpClient:     &http.Client{Timeout: 30 * time.Second},
		currentVersion: a.appInfo.Version,
		repoURL:        a.appInfo.RepoURL,
		goos:           runtime.GOOS,
		goarch:         runtime.GOARCH,
		executablePath: exePath,
	}
}

// CheckForUpdates queries GitHub Releases for a newer version of Agent Todo.
func (a *App) CheckForUpdates() (UpdateInfo, error) {
	return checkForUpdatesWithConfig(context.Background(), a.defaultUpdaterConfig())
}

// ApplyUpdate downloads the latest GitHub Release archive, verifies its SHA256 checksum,
// atomically swaps binaries, and relaunches the desktop sticky note.
func (a *App) ApplyUpdate() (UpdateApplyResult, error) {
	cfg := a.defaultUpdaterConfig()
	res, relaunchPath, err := applyUpdateWithConfig(context.Background(), cfg)
	if err != nil {
		return UpdateApplyResult{}, err
	}

	if res.Applied && relaunchPath != "" && !cfg.skipRelaunch {
		relaunchArgs := buildRelaunchArgs(os.Args[1:], os.Getpid())
		if err := spawnRelaunch(relaunchPath, relaunchArgs); err != nil {
			res.Restarting = false
			res.Message = fmt.Sprintf("已更新到 %s，但自动重启失败，请手动重新打开应用（%v）", res.LatestVersion, err)
			return res, nil
		}
		res.Restarting = true
		res.Message = fmt.Sprintf("已从 GitHub 拉取并更新至 %s，正在重启便签...", res.LatestVersion)

		a.mu.Lock()
		ctx := a.ctx
		a.mu.Unlock()
		if hasWailsFrontend(ctx) {
			a.quitting.Store(true)
			go func() {
				time.Sleep(150 * time.Millisecond)
				_, _ = a.SaveWindowBounds()
				a.stopTray()
				wailsruntime.Quit(ctx)
			}()
		}
	}

	return res, nil
}

// OpenReleaseURL opens a validated GitHub release URL in the system default browser.
func (a *App) OpenReleaseURL(rawURL string) error {
	target := strings.TrimSpace(rawURL)
	if target == "" {
		target = strings.TrimRight(a.appInfo.RepoURL, "/") + "/releases"
	}
	if !isAllowedGitHubURL(target, false) {
		return fmt.Errorf("disallowed release URL host")
	}
	a.mu.Lock()
	ctx := a.ctx
	a.mu.Unlock()
	if hasWailsFrontend(ctx) {
		wailsruntime.BrowserOpenURL(ctx, target)
	}
	return nil
}

// CleanupStaleUpdateFiles removes *.old / *.old.* binaries and leftover staging folders from prior updates.
func CleanupStaleUpdateFiles(exePath string) {
	if strings.TrimSpace(exePath) == "" {
		var err error
		exePath, err = os.Executable()
		if err != nil || exePath == "" {
			return
		}
	}
	dir := filepath.Dir(exePath)
	_ = os.RemoveAll(filepath.Join(dir, ".update-stage"))
	for _, pattern := range []string{
		"todo-desktop.exe.old",
		"todo-desktop.exe.old.*",
		"todo-cli.exe.old",
		"todo-cli.exe.old.*",
		"todo-mcp.exe.old",
		"todo-mcp.exe.old.*",
		"todo-desktop.old",
		"todo-desktop.old.*",
		"todo-cli.old",
		"todo-cli.old.*",
		"todo-mcp.old",
		"todo-mcp.old.*",
	} {
		matches, err := filepath.Glob(filepath.Join(dir, pattern))
		if err != nil {
			continue
		}
		for _, m := range matches {
			_ = os.Remove(m)
		}
	}
}

// resolveRestartExecutable maps a hot-swapped running binary (e.g.,
// todo-desktop.exe.old.20261204123345) back to the canonical sibling binary
// (todo-desktop.exe) if present so restarting boots the newly installed version.
func resolveRestartExecutable(currentExe string) string {
	cleaned := strings.TrimSpace(currentExe)
	if cleaned == "" {
		return ""
	}
	dir := filepath.Dir(cleaned)
	base := filepath.Base(cleaned)
	lower := strings.ToLower(base)
	for _, marker := range []string{".exe.old", ".old"} {
		if idx := strings.Index(lower, marker); idx > 0 {
			canonicalBase := base[:idx]
			if marker == ".exe.old" {
				canonicalBase += ".exe"
			}
			candidate := filepath.Join(dir, canonicalBase)
			if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
				return candidate
			}
			break
		}
	}
	return cleaned
}

func checkForUpdatesWithConfig(ctx context.Context, cfg updaterConfig) (UpdateInfo, error) {
	owner, repo, ok := parseGitHubRepo(cfg.repoURL)
	if !ok {
		return UpdateInfo{}, fmt.Errorf("invalid GitHub repository URL: %q", cfg.repoURL)
	}

	apiBase := strings.TrimRight(cfg.apiBaseURL, "/")
	endpoint := fmt.Sprintf("%s/repos/%s/%s/releases/latest", apiBase, owner, repo)
	if !isAllowedGitHubURL(endpoint, cfg.allowLocalTestURL) {
		return UpdateInfo{}, fmt.Errorf("disallowed GitHub API URL: %q", endpoint)
	}

	reqCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, endpoint, nil)
	if err != nil {
		return UpdateInfo{}, fmt.Errorf("build update check request: %w", err)
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "AgentTodo/"+normalizeVersionString(cfg.currentVersion))

	client := cfg.httpClient
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Second}
	}

	resp, err := client.Do(req)
	if err != nil {
		return UpdateInfo{}, fmt.Errorf("无法连接 GitHub 检测更新: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode == http.StatusNotFound {
		return UpdateInfo{
			CurrentVersion: normalizeVersionString(cfg.currentVersion),
			LatestVersion:  normalizeVersionString(cfg.currentVersion),
			HasUpdate:      false,
			ReleaseURL:     strings.TrimRight(cfg.repoURL, "/") + "/releases",
			CheckedAt:      time.Now().UTC().Format(time.RFC3339),
		}, nil
	}
	if resp.StatusCode != http.StatusOK {
		return UpdateInfo{}, fmt.Errorf("GitHub API 返回 HTTP %d", resp.StatusCode)
	}

	var rel githubReleaseResponse
	if err := json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(&rel); err != nil {
		return UpdateInfo{}, fmt.Errorf("解析 GitHub Release 信息失败: %w", err)
	}

	currentVer := normalizeVersionString(cfg.currentVersion)
	latestVer := normalizeVersionString(rel.TagName)
	hasUpdate := latestVer != "" && compareSemver(latestVer, currentVer) > 0

	expectedAsset := expectedReleaseAssetName(cfg.goos, cfg.goarch)
	var assetURL, checksumsURL string
	for _, asset := range rel.Assets {
		switch asset.Name {
		case expectedAsset:
			assetURL = strings.TrimSpace(asset.BrowserDownloadURL)
		case "checksums.txt":
			checksumsURL = strings.TrimSpace(asset.BrowserDownloadURL)
		}
	}

	releaseURL := strings.TrimSpace(rel.HTMLURL)
	if releaseURL == "" {
		releaseURL = strings.TrimRight(cfg.repoURL, "/") + "/releases"
	}

	canAutoApply := hasUpdate &&
		expectedAsset != "" &&
		assetURL != "" &&
		checksumsURL != "" &&
		isAllowedGitHubURL(assetURL, cfg.allowLocalTestURL) &&
		isAllowedGitHubURL(checksumsURL, cfg.allowLocalTestURL)

	return UpdateInfo{
		CurrentVersion: currentVer,
		LatestVersion:  latestVer,
		HasUpdate:      hasUpdate,
		ReleaseURL:     releaseURL,
		PublishedAt:    strings.TrimSpace(rel.PublishedAt),
		AssetName:      expectedAsset,
		AssetURL:       assetURL,
		ChecksumsURL:   checksumsURL,
		Notes:          summarizeReleaseNotes(rel.Body),
		CanAutoApply:   canAutoApply,
		CheckedAt:      time.Now().UTC().Format(time.RFC3339),
	}, nil
}

func applyUpdateWithConfig(ctx context.Context, cfg updaterConfig) (UpdateApplyResult, string, error) {
	info, err := checkForUpdatesWithConfig(ctx, cfg)
	if err != nil {
		return UpdateApplyResult{}, "", err
	}
	if !info.HasUpdate {
		return UpdateApplyResult{
			Applied:       false,
			LatestVersion: info.LatestVersion,
			Message:       fmt.Sprintf("当前已是最新版本 v%s", info.CurrentVersion),
		}, "", nil
	}
	if !info.CanAutoApply {
		return UpdateApplyResult{}, "", fmt.Errorf("当前平台暂无自动更新包（%s），请前往 GitHub Release 手动下载", info.AssetName)
	}

	exePath := strings.TrimSpace(cfg.executablePath)
	if exePath == "" {
		return UpdateApplyResult{}, "", fmt.Errorf("无法定位当前可执行文件路径")
	}
	exeDir := filepath.Dir(exePath)

	stageDir, err := os.MkdirTemp(exeDir, ".update-stage-*")
	if err != nil {
		return UpdateApplyResult{}, "", fmt.Errorf("创建更新临时目录失败（可能缺少写入权限）: %w", err)
	}
	defer func() { _ = os.RemoveAll(stageDir) }()

	client := cfg.httpClient
	if client == nil {
		client = &http.Client{Timeout: 60 * time.Second}
	}

	checksumsPath := filepath.Join(stageDir, "checksums.txt")
	if err := downloadFileVerifiedHost(ctx, client, info.ChecksumsURL, checksumsPath, maxChecksumFileBytes, cfg.allowLocalTestURL); err != nil {
		return UpdateApplyResult{}, "", fmt.Errorf("下载校验文件失败: %w", err)
	}
	checksumsBytes, err := os.ReadFile(checksumsPath)
	if err != nil {
		return UpdateApplyResult{}, "", fmt.Errorf("读取校验文件失败: %w", err)
	}
	expectedSHA, ok := parseChecksumForAsset(string(checksumsBytes), info.AssetName)
	if !ok {
		return UpdateApplyResult{}, "", fmt.Errorf("checksums.txt 缺少 %s 的校验值", info.AssetName)
	}

	archivePath := filepath.Join(stageDir, info.AssetName)
	if err := downloadFileVerifiedHost(ctx, client, info.AssetURL, archivePath, maxReleaseArchiveBytes, cfg.allowLocalTestURL); err != nil {
		return UpdateApplyResult{}, "", fmt.Errorf("下载更新包失败: %w", err)
	}

	actualSHA, err := sha256File(archivePath)
	if err != nil {
		return UpdateApplyResult{}, "", fmt.Errorf("计算更新包 SHA256 失败: %w", err)
	}
	if !strings.EqualFold(actualSHA, expectedSHA) {
		return UpdateApplyResult{}, "", fmt.Errorf("SHA256 校验不匹配（期望 %s，实际 %s），已中止更新", expectedSHA, actualSHA)
	}

	extractDir := filepath.Join(stageDir, "extract")
	if err := os.MkdirAll(extractDir, 0o755); err != nil {
		return UpdateApplyResult{}, "", err
	}

	if strings.HasSuffix(info.AssetName, ".zip") {
		if err := extractZipSafe(archivePath, extractDir); err != nil {
			return UpdateApplyResult{}, "", fmt.Errorf("解压 zip 更新包失败: %w", err)
		}
	} else if strings.HasSuffix(info.AssetName, ".tar.gz") {
		if err := extractTarGzSafe(archivePath, extractDir); err != nil {
			return UpdateApplyResult{}, "", fmt.Errorf("解压 tar.gz 更新包失败: %w", err)
		}
	} else {
		return UpdateApplyResult{}, "", fmt.Errorf("不支持的更新包格式: %s", info.AssetName)
	}

	exeSuffix := ""
	if cfg.goos == "windows" {
		exeSuffix = ".exe"
	}

	desktopBinName := "todo-desktop" + exeSuffix
	extractedDesktop := filepath.Join(extractDir, desktopBinName)
	if _, err := os.Stat(extractedDesktop); err != nil {
		return UpdateApplyResult{}, "", fmt.Errorf("更新包内未找到 %s", desktopBinName)
	}

	updated := make([]string, 0, 4)

	// Swap current desktop executable first (uses rename-aside on Windows).
	if err := swapExecutableFile(exePath, extractedDesktop, cfg.goos == "windows"); err != nil {
		return UpdateApplyResult{}, "", fmt.Errorf("替换主程序失败: %w", err)
	}
	updated = append(updated, filepath.Base(exePath))

	// Update macOS .app Info.plist & AppIcon.icns when running inside an app bundle.
	if cfg.goos == "darwin" && strings.EqualFold(filepath.Base(exeDir), "MacOS") {
		contentsDir := filepath.Dir(exeDir)
		extractedPlist := filepath.Join(extractDir, "Agent Todo.app", "Contents", "Info.plist")
		targetPlist := filepath.Join(contentsDir, "Info.plist")
		if _, statErr := os.Stat(extractedPlist); statErr == nil {
			if _, targetErr := os.Stat(targetPlist); targetErr == nil {
				_ = copyFileAtomic(extractedPlist, targetPlist, 0o644)
			}
		}
		extractedIcns := filepath.Join(extractDir, "Agent Todo.app", "Contents", "Resources", "AppIcon.icns")
		if _, statErr := os.Stat(extractedIcns); statErr == nil {
			targetResDir := filepath.Join(contentsDir, "Resources")
			if mkErr := os.MkdirAll(targetResDir, 0o755); mkErr == nil {
				_ = copyFileAtomic(extractedIcns, filepath.Join(targetResDir, "AppIcon.icns"), 0o644)
			}
		}
	}

	// Also upgrade sibling todo-cli and todo-mcp if they live in the same directory.
	for _, siblingBase := range []string{"todo-cli" + exeSuffix, "todo-mcp" + exeSuffix} {
		src := filepath.Join(extractDir, siblingBase)
		dst := filepath.Join(exeDir, siblingBase)
		if _, srcErr := os.Stat(src); srcErr != nil {
			continue
		}
		if _, dstErr := os.Stat(dst); dstErr != nil {
			continue
		}
		if err := swapExecutableFile(dst, src, cfg.goos == "windows"); err == nil {
			updated = append(updated, siblingBase)
		}
	}

	return UpdateApplyResult{
		Applied:       true,
		Restarting:    false,
		LatestVersion: info.LatestVersion,
		UpdatedFiles:  updated,
		Message:       fmt.Sprintf("已成功更新到 v%s", info.LatestVersion),
	}, exePath, nil
}

func swapExecutableFile(targetPath, newFilePath string, isWindows bool) error {
	if !isWindows {
		if err := os.Chmod(newFilePath, 0o755); err != nil {
			return err
		}
		if err := os.Rename(newFilePath, targetPath); err != nil {
			return copyFileAtomic(newFilePath, targetPath, 0o755)
		}
		return nil
	}

	// Windows allows renaming a running .exe aside, then placing the new .exe at targetPath.
	backupPath := targetPath + ".old"
	_ = os.Remove(backupPath)

	hadExisting := false
	if _, err := os.Stat(targetPath); err == nil {
		hadExisting = true
		if err := os.Rename(targetPath, backupPath); err != nil {
			return fmt.Errorf("rename running executable aside: %w", err)
		}
	}

	if err := os.Rename(newFilePath, targetPath); err != nil {
		if copyErr := copyFileAtomic(newFilePath, targetPath, 0o755); copyErr != nil {
			if hadExisting {
				_ = os.Rename(backupPath, targetPath)
			}
			return fmt.Errorf("place new executable: %w", copyErr)
		}
	}
	return nil
}

func copyFileAtomic(src, dst string, mode os.FileMode) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()

	tmp := dst + ".tmp"
	out, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		_ = os.Remove(tmp)
		return err
	}
	if err := out.Close(); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, dst); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

func spawnRelaunch(exePath string, args []string) error {
	cmd := exec.Command(exePath, args...)
	cmd.Dir = filepath.Dir(exePath)
	return cmd.Start()
}

func downloadFileVerifiedHost(ctx context.Context, client *http.Client, rawURL, dstPath string, maxBytes int64, allowLocal bool) error {
	if !isAllowedGitHubURL(rawURL, allowLocal) {
		return fmt.Errorf("disallowed download host: %q", rawURL)
	}

	checkClient := *client
	checkClient.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if len(via) >= 6 {
			return fmt.Errorf("too many redirects")
		}
		if !isAllowedGitHubURL(req.URL.String(), allowLocal) {
			return fmt.Errorf("disallowed redirect host: %s", req.URL.Host)
		}
		return nil
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "AgentTodo-Updater")

	resp, err := checkClient.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}

	out, err := os.OpenFile(dstPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	written, err := io.Copy(out, io.LimitReader(resp.Body, maxBytes+1))
	closeErr := out.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	if written > maxBytes {
		_ = os.Remove(dstPath)
		return fmt.Errorf("download exceeded %d byte limit", maxBytes)
	}
	return nil
}

func sha256File(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()

	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func parseChecksumForAsset(checksumsContent, assetName string) (string, bool) {
	for _, line := range strings.Split(checksumsContent, "\n") {
		fields := strings.Fields(strings.TrimSpace(line))
		if len(fields) < 2 {
			continue
		}
		hash := strings.ToLower(fields[0])
		name := strings.TrimPrefix(fields[1], "*")
		if len(hash) == 64 && name == assetName {
			return hash, true
		}
	}
	return "", false
}

func extractZipSafe(zipPath, destDir string) error {
	r, err := zip.OpenReader(zipPath)
	if err != nil {
		return err
	}
	defer func() { _ = r.Close() }()

	cleanDest := filepath.Clean(destDir)
	for _, f := range r.File {
		targetPath := filepath.Join(cleanDest, filepath.FromSlash(f.Name))
		if !isPathWithinDir(targetPath, cleanDest) {
			return fmt.Errorf("illegal zip entry path: %q", f.Name)
		}
		if f.FileInfo().IsDir() {
			if err := os.MkdirAll(targetPath, 0o755); err != nil {
				return err
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(targetPath), 0o755); err != nil {
			return err
		}
		rc, err := f.Open()
		if err != nil {
			return err
		}
		out, err := os.OpenFile(targetPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, f.Mode())
		if err != nil {
			_ = rc.Close()
			return err
		}
		written, copyErr := io.Copy(out, io.LimitReader(rc, maxExtractedFileBytes+1))
		closeOutErr := out.Close()
		closeInErr := rc.Close()
		if copyErr != nil {
			return copyErr
		}
		if closeOutErr != nil {
			return closeOutErr
		}
		if closeInErr != nil {
			return closeInErr
		}
		if written > maxExtractedFileBytes {
			return fmt.Errorf("zip entry %q exceeds size limit", f.Name)
		}
	}
	return nil
}

func extractTarGzSafe(tarGzPath, destDir string) error {
	f, err := os.Open(tarGzPath)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()

	gz, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	defer func() { _ = gz.Close() }()

	tr := tar.NewReader(gz)
	cleanDest := filepath.Clean(destDir)
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		cleanName := strings.TrimPrefix(filepath.Clean(hdr.Name), string(filepath.Separator))
		if cleanName == "." || cleanName == "" {
			continue
		}
		targetPath := filepath.Join(cleanDest, cleanName)
		if !isPathWithinDir(targetPath, cleanDest) {
			return fmt.Errorf("illegal tar entry path: %q", hdr.Name)
		}
		switch hdr.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(targetPath, 0o755); err != nil {
				return err
			}
		case tar.TypeReg:
			if err := os.MkdirAll(filepath.Dir(targetPath), 0o755); err != nil {
				return err
			}
			mode := os.FileMode(hdr.Mode) & 0o777
			if mode == 0 {
				mode = 0o644
			}
			out, err := os.OpenFile(targetPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
			if err != nil {
				return err
			}
			written, copyErr := io.Copy(out, io.LimitReader(tr, maxExtractedFileBytes+1))
			closeErr := out.Close()
			if copyErr != nil {
				return copyErr
			}
			if closeErr != nil {
				return closeErr
			}
			if written > maxExtractedFileBytes {
				return fmt.Errorf("tar entry %q exceeds size limit", hdr.Name)
			}
		}
	}
	return nil
}

func isPathWithinDir(target, baseDir string) bool {
	rel, err := filepath.Rel(baseDir, target)
	if err != nil {
		return false
	}
	if rel == "." {
		return true
	}
	return !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && rel != ".."
}

func parseGitHubRepo(repoURL string) (string, string, bool) {
	u, err := url.Parse(strings.TrimSpace(repoURL))
	if err != nil || u.Host == "" {
		return "", "", false
	}
	if !strings.EqualFold(u.Hostname(), "github.com") {
		return "", "", false
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(parts) < 2 || parts[0] == "" || parts[1] == "" {
		return "", "", false
	}
	return parts[0], strings.TrimSuffix(parts[1], ".git"), true
}

func isAllowedGitHubURL(rawURL string, allowLocal bool) bool {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || u.Host == "" {
		return false
	}
	host := strings.ToLower(u.Hostname())
	if allowLocal && (host == "127.0.0.1" || host == "localhost") && (u.Scheme == "http" || u.Scheme == "https") {
		return true
	}
	if u.Scheme != "https" {
		return false
	}
	switch host {
	case "github.com",
		"api.github.com",
		"raw.githubusercontent.com",
		"objects.githubusercontent.com",
		"release-assets.githubusercontent.com":
		return true
	default:
		return strings.HasSuffix(host, ".githubusercontent.com")
	}
}

func expectedReleaseAssetName(goos, goarch string) string {
	switch goos {
	case "windows":
		return "agent-todo-windows-amd64.zip"
	case "darwin":
		if goarch == "amd64" {
			return "agent-todo-darwin-amd64.tar.gz"
		}
		return "agent-todo-darwin-arm64.tar.gz"
	default:
		return ""
	}
}

func normalizeVersionString(raw string) string {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(s, "v")
	s = strings.TrimPrefix(s, "V")
	return s
}

// compareSemver compares two semantic versions (e.g. "0.1.3" vs "0.1.2").
// Returns 1 if a > b, -1 if a < b, and 0 if equal.
func compareSemver(a, b string) int {
	pa := parseSemverParts(a)
	pb := parseSemverParts(b)
	for i := 0; i < 3; i++ {
		if pa.nums[i] > pb.nums[i] {
			return 1
		}
		if pa.nums[i] < pb.nums[i] {
			return -1
		}
	}
	// Release version > prerelease version (e.g., 0.1.2 > 0.1.2-rc1).
	if pa.pre == "" && pb.pre != "" {
		return 1
	}
	if pa.pre != "" && pb.pre == "" {
		return -1
	}
	return strings.Compare(pa.pre, pb.pre)
}

type semverParts struct {
	nums [3]int
	pre  string
}

func parseSemverParts(raw string) semverParts {
	s := normalizeVersionString(raw)
	if idx := strings.IndexByte(s, '+'); idx >= 0 {
		s = s[:idx]
	}
	var pre string
	if idx := strings.IndexByte(s, '-'); idx >= 0 {
		pre = s[idx+1:]
		s = s[:idx]
	}
	var out semverParts
	out.pre = pre
	segments := strings.Split(s, ".")
	for i := 0; i < 3 && i < len(segments); i++ {
		n, err := strconv.Atoi(strings.TrimSpace(segments[i]))
		if err == nil && n >= 0 {
			out.nums[i] = n
		}
	}
	return out
}

func buildRelaunchArgs(origArgs []string, waitPID int) []string {
	out := make([]string, 0, len(origArgs)+2)
	for i := 0; i < len(origArgs); i++ {
		arg := origArgs[i]
		if arg == "--wait-pid" || arg == "-wait-pid" {
			i++ // skip value
			continue
		}
		if strings.HasPrefix(arg, "--wait-pid=") || strings.HasPrefix(arg, "-wait-pid=") {
			continue
		}
		out = append(out, arg)
	}
	if waitPID > 0 {
		out = append(out, "--wait-pid", strconv.Itoa(waitPID))
	}
	return out
}

func summarizeReleaseNotes(body string) string {
	lines := strings.Split(strings.ReplaceAll(body, "\r\n", "\n"), "\n")

	// Prefer the Highlights / 本版亮点 section when present so the popover shows
	// concise release changes rather than installation boilerplate.
	startIdx := 0
	for i, line := range lines {
		lower := strings.ToLower(strings.TrimSpace(line))
		if strings.HasPrefix(lower, "#") && (strings.Contains(lower, "highlights") || strings.Contains(lower, "本版亮点") || strings.Contains(lower, "更新内容")) {
			startIdx = i + 1
			break
		}
	}

	kept := make([]string, 0, 8)
	for _, line := range lines[startIdx:] {
		t := strings.TrimSpace(line)
		if t == "" || strings.HasPrefix(t, "```") {
			continue
		}
		if startIdx > 0 && strings.HasPrefix(t, "#") {
			break
		}
		kept = append(kept, t)
		if len(kept) >= 6 {
			break
		}
	}
	if len(kept) == 0 && startIdx > 0 {
		for _, line := range lines {
			t := strings.TrimSpace(line)
			if t == "" || strings.HasPrefix(t, "```") {
				continue
			}
			kept = append(kept, t)
			if len(kept) >= 6 {
				break
			}
		}
	}

	out := strings.Join(kept, "\n")
	if runes := []rune(out); len(runes) > 260 {
		out = string(runes[:260]) + "…"
	}
	return out
}
