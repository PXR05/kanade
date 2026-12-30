package updater

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
)

const Repo = "PXR05/kanade"

var APIBase = "https://api.github.com"

var ErrManagedInstall = errors.New("managed installation cannot self-update")

type Info struct {
	Current     string
	Latest      string
	AssetName   string
	DownloadURL string
	ChecksumURL string
	ReleaseURL  string
	HasUpdate   bool
}

type releaseResponse struct {
	TagName string `json:"tag_name"`
	HTMLURL string `json:"html_url"`
	Assets  []struct {
		Name               string `json:"name"`
		BrowserDownloadURL string `json:"browser_download_url"`
	} `json:"assets"`
}

func AssetName(goos, goarch string) string {
	if goos == "windows" {
		return fmt.Sprintf("kanade-windows-%s.exe", goarch)
	}
	return fmt.Sprintf("kanade-%s-%s", goos, goarch)
}

func fetchLatestRelease(ctx context.Context) (*releaseResponse, error) {
	url := fmt.Sprintf("%s/repos/%s/releases/latest", strings.TrimRight(APIBase, "/"), Repo)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "kanade-updater")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("release check failed: HTTP %d", resp.StatusCode)
	}

	var rel releaseResponse
	if err := json.NewDecoder(resp.Body).Decode(&rel); err != nil {
		return nil, err
	}
	return &rel, nil
}

func Check(ctx context.Context, current string) (*Info, error) {
	rel, err := fetchLatestRelease(ctx)
	if err != nil {
		return nil, err
	}

	wantAsset := AssetName(runtime.GOOS, runtime.GOARCH)
	info := &Info{
		Current:    current,
		Latest:     rel.TagName,
		AssetName:  wantAsset,
		ReleaseURL: rel.HTMLURL,
		HasUpdate:  IsNewer(rel.TagName, current),
	}
	for _, a := range rel.Assets {
		if a.Name == wantAsset {
			info.DownloadURL = a.BrowserDownloadURL
		}
		if a.Name == "checksums.txt" {
			info.ChecksumURL = a.BrowserDownloadURL
		}
	}
	return info, nil
}

func Apply(ctx context.Context, current string, onProgress func(int64, int64)) (*Info, error) {
	target, err := resolveExecutable()
	if err != nil {
		return nil, err
	}
	return ApplyToPath(ctx, current, target, onProgress)
}

func ApplyToPath(ctx context.Context, current, targetPath string, onProgress func(int64, int64)) (*Info, error) {
	info, err := Check(ctx, current)
	if err != nil {
		return nil, err
	}
	if !info.HasUpdate {
		return info, nil
	}
	if !isDirWritable(filepath.Dir(targetPath)) {
		return info, fmt.Errorf("%w: %s", ErrManagedInstall, managedInstallHint(runtime.GOOS))
	}
	if info.DownloadURL == "" {
		return nil, fmt.Errorf("no release asset found for %s", info.AssetName)
	}

	var expectedHash string
	if info.ChecksumURL != "" {
		expectedHash, err = fetchExpectedHash(ctx, info.ChecksumURL, info.AssetName)
		if err != nil {
			return nil, err
		}
	}

	tmpPath, gotHash, err := downloadAsset(ctx, info.DownloadURL, filepath.Dir(targetPath), onProgress)
	if err != nil {
		return nil, err
	}
	defer func() {
		if tmpPath != "" {
			_ = os.Remove(tmpPath)
		}
	}()

	if expectedHash != "" && !strings.EqualFold(gotHash, expectedHash) {
		return nil, fmt.Errorf("checksum mismatch: got %s, want %s", gotHash, expectedHash)
	}

	if err := replaceBinary(tmpPath, targetPath); err != nil {
		return nil, err
	}
	tmpPath = ""
	return info, nil
}

func CleanupOld() {
	if target, err := resolveExecutable(); err == nil {
		_ = os.Remove(target + ".old")
	}
}

func resolveExecutable() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		return resolved, nil
	}
	return exe, nil
}

func isDirWritable(dir string) bool {
	if dir == "" {
		return false
	}
	f, err := os.CreateTemp(dir, ".kanade-write-probe-*")
	if err != nil {
		return false
	}
	name := f.Name()
	_ = f.Close()
	_ = os.Remove(name)
	return true
}

func managedInstallHint(goos string) string {
	switch goos {
	case "linux":
		return "kanade is installed in a system directory. Update via your package manager or download from https://github.com/PXR05/kanade/releases/latest"
	case "darwin":
		return "kanade is installed in a protected directory. Update with sudo or download from https://github.com/PXR05/kanade/releases/latest"
	default:
		return "kanade install directory is not writable. Download the latest release from https://github.com/PXR05/kanade/releases/latest"
	}
}

func fetchAllChecksums(ctx context.Context, checksumURL string) (map[string]string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, checksumURL, nil)
	if err != nil {
		return nil, err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("checksum download failed: HTTP %d", resp.StatusCode)
	}

	out := make(map[string]string)
	sc := bufio.NewScanner(resp.Body)
	for sc.Scan() {
		fields := strings.Fields(sc.Text())
		if len(fields) >= 2 {
			name := strings.TrimPrefix(fields[1], "*")
			out[name] = fields[0]
		}
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

func fetchExpectedHash(ctx context.Context, checksumURL, assetName string) (string, error) {
	all, err := fetchAllChecksums(ctx, checksumURL)
	if err != nil {
		return "", err
	}
	if hash, ok := all[assetName]; ok {
		return hash, nil
	}
	return "", fmt.Errorf("checksum not found for %s", assetName)
}

func downloadAsset(ctx context.Context, url, dir string, onProgress func(int64, int64)) (string, string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", "", err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", "", fmt.Errorf("asset download failed: HTTP %d", resp.StatusCode)
	}

	tmp, err := os.CreateTemp(dir, "kanade-update-*")
	if err != nil {
		return "", "", err
	}
	tmpPath := tmp.Name()

	h := sha256.New()
	var written int64
	buf := make([]byte, 32*1024)
	for {
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			if _, werr := tmp.Write(buf[:n]); werr != nil {
				_ = tmp.Close()
				_ = os.Remove(tmpPath)
				return "", "", werr
			}
			_, _ = h.Write(buf[:n])
			written += int64(n)
			if onProgress != nil {
				onProgress(written, resp.ContentLength)
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			_ = tmp.Close()
			_ = os.Remove(tmpPath)
			return "", "", rerr
		}
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return "", "", err
	}
	return tmpPath, hex.EncodeToString(h.Sum(nil)), nil
}

func replaceBinary(tmpPath, targetPath string) error {
	if runtime.GOOS == "windows" {
		oldPath := targetPath + ".old"
		_ = os.Remove(oldPath)
		if err := os.Rename(targetPath, oldPath); err != nil {
			return err
		}
		if err := os.Rename(tmpPath, targetPath); err != nil {
			_ = os.Rename(oldPath, targetPath)
			return err
		}
		return nil
	}
	if err := os.Chmod(tmpPath, 0o755); err != nil {
		return err
	}
	return os.Rename(tmpPath, targetPath)
}

func IsNewer(latest, current string) bool {
	lParts, lOK := parseSemver(latest)
	cParts, cOK := parseSemver(current)
	if !lOK || !cOK {
		return false
	}
	for i := range 3 {
		if lParts[i] != cParts[i] {
			return lParts[i] > cParts[i]
		}
	}
	return false
}

func parseSemver(s string) ([3]int, bool) {
	var out [3]int
	s = strings.TrimSpace(strings.TrimPrefix(s, "v"))
	if idx := strings.IndexAny(s, "-+"); idx >= 0 {
		s = s[:idx]
	}
	parts := strings.Split(s, ".")
	if len(parts) == 0 || len(parts) > 3 {
		return out, false
	}
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return out, false
		}
		out[i] = n
	}
	return out, true
}
