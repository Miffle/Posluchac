// Package updater handles checking for updates from GitHub Releases
// and applying in-place updates on Windows.
package updater

import (
	"archive/zip"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

const (
	RepoOwner = "Miffle"
	RepoName  = "Posluchac"

	// Default download speed threshold below which alternative GitHub mirrors are probed.
	slowSpeedThresholdBps = 512 * 1024 // 512 KB/s
	probeMaxBytes         = 512 * 1024 // 512 KB
	probeTimeout          = 5 * time.Second
	progressInterval      = 120 * time.Millisecond
)

// DownloadMirror describes a direct or proxied source for GitHub Release assets.
type DownloadMirror struct {
	Name   string
	Prefix string // Empty for direct GitHub URL; otherwise prepended to downloadURL.
}

// DefaultMirrors lists download sources for GitHub Releases assets.
// Direct GitHub is always checked first; proxy mirrors are probed only if direct GitHub is slow or fails.
var DefaultMirrors = []DownloadMirror{
	{Name: "GitHub", Prefix: ""},
	{Name: "ghproxy.io", Prefix: "https://ghproxy.io/"},
	{Name: "ghfast.top", Prefix: "https://ghfast.top/"},
	{Name: "gh-proxy.com", Prefix: "https://gh-proxy.com/"},
}

// DownloadProgress reports real-time update download/apply status to the UI.
type DownloadProgress struct {
	Stage      string  `json:"stage"`      // "probing" | "downloading" | "extracting" | "applying"
	Source     string  `json:"source"`     // Active source/mirror name
	Downloaded int64   `json:"downloaded"` // Bytes downloaded so far
	Total      int64   `json:"total"`      // Total bytes expected (0 if unknown)
	Percent    float64 `json:"percent"`    // 0..100
	SpeedBps   float64 `json:"speedBps"`   // Current download speed in bytes/sec
}

// CurrentVersion is the semantic version reported by the app and updater.
// It may be overridden at link time (e.g. for CI pre-release builds via -ldflags -X).
var CurrentVersion = "1.9.0"

type ReleaseAsset struct {
	Name        string `json:"name"`
	DownloadURL string `json:"browser_download_url"`
	Size        int64  `json:"size"`
}

type GitHubRelease struct {
	TagName     string         `json:"tag_name"`
	Name        string         `json:"name"`
	Body        string         `json:"body"`
	HTMLURL     string         `json:"html_url"`
	Draft       bool           `json:"draft"`
	Prerelease  bool           `json:"prerelease"`
	PublishedAt time.Time      `json:"published_at"`
	Assets      []ReleaseAsset `json:"assets"`
}

type UpdateInfo struct {
	CurrentVersion string `json:"currentVersion"`
	LatestVersion  string `json:"latestVersion"`
	HasUpdate      bool   `json:"hasUpdate"`
	IsPrerelease   bool   `json:"isPrerelease"`
	ReleaseName    string `json:"releaseName"`
	ReleaseNotes   string `json:"releaseNotes"`
	ReleaseURL     string `json:"releaseUrl"`
	DownloadURL    string `json:"downloadUrl"`
	AssetSize      int64  `json:"assetSize"`
	PublishedAt    string `json:"publishedAt"`
}

// CheckForUpdates queries the GitHub API for the latest stable release.
func CheckForUpdates() (*UpdateInfo, error) {
	return CheckForUpdatesWithChannel(false)
}

// CheckForUpdatesWithChannel queries GitHub Releases for either the latest stable release
// or (when includePrerelease is true) the newest non-draft release including pre-releases.
func CheckForUpdatesWithChannel(includePrerelease bool) (*UpdateInfo, error) {
	client := &http.Client{Timeout: 10 * time.Second}

	doRequest := func(url string) (*http.Response, error) {
		req, err := http.NewRequest(http.MethodGet, url, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("User-Agent", "Posluchac/"+CurrentVersion)
		req.Header.Set("Accept", "application/vnd.github.v3+json")
		return client.Do(req)
	}

	var rel GitHubRelease
	if !includePrerelease {
		url := fmt.Sprintf("https://api.github.com/repos/%s/%s/releases/latest", RepoOwner, RepoName)
		resp, err := doRequest(url)
		if err != nil {
			return nil, fmt.Errorf("ошибка запроса к GitHub: %w", err)
		}
		defer resp.Body.Close()

		if resp.StatusCode == http.StatusNotFound {
			return &UpdateInfo{
				CurrentVersion: CurrentVersion,
				LatestVersion:  CurrentVersion,
				HasUpdate:      false,
				ReleaseURL:     fmt.Sprintf("https://github.com/%s/%s/releases", RepoOwner, RepoName),
			}, nil
		}
		if resp.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("GitHub API вернул статус %d", resp.StatusCode)
		}
		if err := json.NewDecoder(resp.Body).Decode(&rel); err != nil {
			return nil, fmt.Errorf("ошибка парсинга релиза: %w", err)
		}
	} else {
		url := fmt.Sprintf("https://api.github.com/repos/%s/%s/releases?per_page=10", RepoOwner, RepoName)
		resp, err := doRequest(url)
		if err != nil {
			return nil, fmt.Errorf("ошибка запроса к GitHub: %w", err)
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("GitHub API вернул статус %d", resp.StatusCode)
		}
		var list []GitHubRelease
		if err := json.NewDecoder(resp.Body).Decode(&list); err != nil {
			return nil, fmt.Errorf("ошибка парсинга релизов: %w", err)
		}
		found := false
		for _, item := range list {
			if item.Draft {
				continue
			}
			rel = item
			found = true
			break
		}
		if !found {
			return &UpdateInfo{
				CurrentVersion: CurrentVersion,
				LatestVersion:  CurrentVersion,
				HasUpdate:      false,
				ReleaseURL:     fmt.Sprintf("https://github.com/%s/%s/releases", RepoOwner, RepoName),
			}, nil
		}
	}

	latestClean := strings.TrimPrefix(strings.TrimPrefix(rel.TagName, "v"), "V")
	hasUpdate := IsNewerVersion(latestClean, CurrentVersion)

	// Score candidates: prefer direct Posluchac.exe, then any .exe, then .zip
	var bestURL string
	var bestSize int64
	bestScore := -1

	for _, a := range rel.Assets {
		low := strings.ToLower(a.Name)
		score := 0
		if strings.HasSuffix(low, ".exe") {
			score += 1000
		} else if strings.HasSuffix(low, ".zip") {
			score += 500
		} else {
			continue
		}

		if low == "posluchac.exe" {
			score += 300
		} else if strings.Contains(low, "posluchac") {
			score += 100
		}

		if strings.Contains(low, "windows") || strings.Contains(low, "amd64") {
			score += 50
		}

		if score > bestScore {
			bestScore = score
			bestURL = a.DownloadURL
			bestSize = a.Size
		}
	}

	if bestURL == "" {
		bestURL = rel.HTMLURL
	}

	publishedStr := ""
	if !rel.PublishedAt.IsZero() {
		publishedStr = rel.PublishedAt.Format("02.01.2006")
	}

	return &UpdateInfo{
		CurrentVersion: CurrentVersion,
		LatestVersion:  latestClean,
		HasUpdate:      hasUpdate,
		IsPrerelease:   rel.Prerelease,
		ReleaseName:    rel.Name,
		ReleaseNotes:   rel.Body,
		ReleaseURL:     rel.HTMLURL,
		DownloadURL:    bestURL,
		AssetSize:      bestSize,
		PublishedAt:    publishedStr,
	}, nil
}

// IsNewerVersion returns true if latest is strictly newer than current.
func IsNewerVersion(latest, current string) bool {
	lParts := parseVersion(latest)
	cParts := parseVersion(current)

	for i := 0; i < len(lParts) || i < len(cParts); i++ {
		l := 0
		if i < len(lParts) {
			l = lParts[i]
		}
		c := 0
		if i < len(cParts) {
			c = cParts[i]
		}
		if l > c {
			return true
		}
		if l < c {
			return false
		}
	}
	// If numeric parts match, a stable release is newer than a pre-release suffix.
	lPre := ""
	if idx := strings.Index(latest, "-"); idx != -1 {
		lPre = strings.TrimSpace(latest[idx+1:])
	}
	cPre := ""
	if idx := strings.Index(current, "-"); idx != -1 {
		cPre = strings.TrimSpace(current[idx+1:])
	}
	if lPre == "" && cPre != "" {
		return true
	}
	if lPre != "" && cPre == "" {
		return false
	}
	if lPre != "" && cPre != "" {
		return comparePrerelease(lPre, cPre) > 0
	}
	return false
}

func comparePrerelease(a, b string) int {
	aParts := strings.Split(strings.ToLower(a), ".")
	bParts := strings.Split(strings.ToLower(b), ".")
	for i := 0; i < len(aParts) || i < len(bParts); i++ {
		if i >= len(aParts) {
			return -1
		}
		if i >= len(bParts) {
			return 1
		}
		ai, aErr := strconv.Atoi(aParts[i])
		bi, bErr := strconv.Atoi(bParts[i])
		if aErr == nil && bErr == nil {
			if ai != bi {
				if ai > bi {
					return 1
				}
				return -1
			}
			continue
		}
		if aParts[i] != bParts[i] {
			if aParts[i] > bParts[i] {
				return 1
			}
			return -1
		}
	}
	return 0
}

func parseVersion(v string) []int {
	v = strings.TrimPrefix(strings.TrimPrefix(strings.TrimSpace(v), "v"), "V")
	if idx := strings.Index(v, "-"); idx != -1 {
		v = v[:idx]
	}
	parts := strings.Split(v, ".")
	var res []int
	for _, p := range parts {
		if n, err := strconv.Atoi(p); err == nil {
			res = append(res, n)
		} else {
			res = append(res, 0)
		}
	}
	return res
}

// ApplyUpdate downloads the new executable (or extracts it from zip) and restarts the application on Windows.
func ApplyUpdate(downloadURL string) error {
	return ApplyUpdateWithProgress(downloadURL, nil)
}

// ApplyUpdateWithProgress downloads the new executable (checking mirror speeds if GitHub is slow),
// reports progress via onProgress, and restarts the application on Windows.
func ApplyUpdateWithProgress(downloadURL string, onProgress func(DownloadProgress)) error {
	low := strings.ToLower(downloadURL)
	isExe := strings.HasSuffix(low, ".exe")
	isZip := strings.HasSuffix(low, ".zip")

	if !isExe && !isZip {
		_ = OpenURL(downloadURL)
		return fmt.Errorf("автоматическое обновление недоступно для этого формата файлов; открыта страница релиза в браузере")
	}

	currentExe, err := os.Executable()
	if err != nil {
		return fmt.Errorf("определение пути программы: %w", err)
	}
	currentExe = filepath.Clean(currentExe)

	tempDir := os.TempDir()
	cleanupStaleTempFiles(tempDir)
	tempExe := filepath.Join(tempDir, fmt.Sprintf("Posluchac-update-%d.exe", time.Now().UnixNano()))

	emit := func(p DownloadProgress) {
		if onProgress != nil {
			onProgress(p)
		}
	}

	emit(DownloadProgress{Stage: "probing", Source: "GitHub"})
	candidates := selectOrderedSources(downloadURL, DefaultMirrors, slowSpeedThresholdBps, probeMaxBytes, probeTimeout)

	var downloadedPath string
	if isZip {
		tempZip := filepath.Join(tempDir, fmt.Sprintf("Posluchac-update-%d.zip", time.Now().UnixNano()))
		if _, err := downloadWithFallback(candidates, tempZip, false, emit); err != nil {
			return err
		}
		emit(DownloadProgress{Stage: "extracting", Percent: 100})
		err = extractExeFromZip(tempZip, tempExe)
		_ = os.Remove(tempZip)
		if err != nil {
			return err
		}
		downloadedPath = tempExe
	} else {
		if _, err := downloadWithFallback(candidates, tempExe, true, emit); err != nil {
			return err
		}
		downloadedPath = tempExe
	}

	emit(DownloadProgress{Stage: "applying", Percent: 100})

	// Create batch updater script
	currentPID := os.Getpid()
	targetDir := filepath.Dir(currentExe)
	batPath := filepath.Join(tempDir, fmt.Sprintf("update-posluchac-%d.bat", time.Now().UnixNano()))
	logPath := filepath.Join(tempDir, "posluchac-update.log")

	replacer := strings.NewReplacer(
		"{{PID}}", strconv.Itoa(currentPID),
		"{{TEMP_EXE}}", downloadedPath,
		"{{TARGET_EXE}}", currentExe,
		"{{TARGET_DIR}}", targetDir,
		"{{LOG_FILE}}", logPath,
	)

	batTemplate := `@echo off
setlocal enabledelayedexpansion
echo [%date% %time%] Starting Posluchac updater for PID {{PID}} > "{{LOG_FILE}}"

set /a attempts=0
:wait_pid
tasklist /fi "PID eq {{PID}}" 2>nul | findstr /i "{{PID}}" >nul
if not errorlevel 1 (
    timeout /t 1 /nobreak >nul
    set /a attempts+=1
    if !attempts! leq 10 goto wait_pid
    taskkill /F /PID {{PID}} >nul 2>&1
)

set /a copy_attempts=0
:retry_copy
copy /y "{{TEMP_EXE}}" "{{TARGET_EXE}}" >> "{{LOG_FILE}}" 2>&1
if errorlevel 1 (
    timeout /t 1 /nobreak >nul
    set /a copy_attempts+=1
    if !copy_attempts! leq 20 goto retry_copy
    echo [%date% %time%] ERROR: Failed to replace {{TARGET_EXE}} >> "{{LOG_FILE}}"
    exit /b 1
)

echo [%date% %time%] Successfully copied new binary >> "{{LOG_FILE}}"
del /f /q "{{TEMP_EXE}}" >nul 2>&1

cd /d "{{TARGET_DIR}}"
echo [%date% %time%] Starting updated Posluchac... >> "{{LOG_FILE}}"
start "" "{{TARGET_EXE}}"
del /f /q "%~f0"
`
	batContent := replacer.Replace(batTemplate)

	if err := os.WriteFile(batPath, []byte(batContent), 0o755); err != nil {
		return fmt.Errorf("создание скрипта обновления: %w", err)
	}

	cmd := exec.Command("cmd.exe", "/c", batPath)
	cmd.Dir = tempDir
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: 0x08000000 | 0x00000200, // CREATE_NO_WINDOW | CREATE_NEW_PROCESS_GROUP
	}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("запуск процесса обновления: %w", err)
	}

	go func() {
		time.Sleep(300 * time.Millisecond)
		os.Exit(0)
	}()

	return nil
}

type sourceCandidate struct {
	name     string
	url      string
	speedBps float64
	ok       bool
}

func buildMirrorURL(mirror DownloadMirror, downloadURL string) string {
	if mirror.Prefix == "" {
		return downloadURL
	}
	return mirror.Prefix + downloadURL
}

// probeMirrorSpeed downloads up to maxBytes from url (using Range when supported)
// and returns the measured throughput in bytes/sec.
func probeMirrorSpeed(url string, maxBytes int64, timeout time.Duration) (float64, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return 0, err
	}
	req.Header.Set("User-Agent", "Posluchac/"+CurrentVersion)
	if maxBytes > 0 {
		req.Header.Set("Range", fmt.Sprintf("bytes=0-%d", maxBytes-1))
	}

	start := time.Now()
	client := &http.Client{}
	resp, err := client.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusPartialContent {
		return 0, fmt.Errorf("HTTP %d", resp.StatusCode)
	}

	limited := io.LimitReader(resp.Body, maxBytes)
	buf := make([]byte, 32*1024)
	var readTotal int64
	for {
		n, rErr := limited.Read(buf)
		if n > 0 {
			readTotal += int64(n)
		}
		if rErr == io.EOF {
			break
		}
		if rErr != nil {
			// If we already read some bytes before timeout, compute partial speed.
			if readTotal > 0 {
				break
			}
			return 0, rErr
		}
	}
	if readTotal == 0 {
		return 0, fmt.Errorf("empty response")
	}

	elapsed := time.Since(start).Seconds()
	if elapsed <= 0 {
		elapsed = 0.001
	}
	return float64(readTotal) / elapsed, nil
}

// selectOrderedSources probes the first mirror (direct GitHub). If it is fast enough
// (>= thresholdBps), it returns all mirrors in default order with direct GitHub first.
// Otherwise, it probes all remaining mirrors in parallel and orders reachable sources fastest-first.
func selectOrderedSources(downloadURL string, mirrors []DownloadMirror, thresholdBps float64, maxBytes int64, timeout time.Duration) []sourceCandidate {
	if len(mirrors) == 0 {
		return nil
	}

	results := make([]sourceCandidate, len(mirrors))
	for i, m := range mirrors {
		results[i] = sourceCandidate{
			name: m.Name,
			url:  buildMirrorURL(m, downloadURL),
		}
	}

	// Fast path: probe direct GitHub first.
	if speed, err := probeMirrorSpeed(results[0].url, maxBytes, timeout); err == nil {
		results[0].speedBps = speed
		results[0].ok = true
		if speed >= thresholdBps {
			return results
		}
	}

	// Direct GitHub is slow or failed — probe alternative mirrors in parallel.
	var wg sync.WaitGroup
	for i := 1; i < len(results); i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			if speed, err := probeMirrorSpeed(results[idx].url, maxBytes, timeout); err == nil {
				results[idx].speedBps = speed
				results[idx].ok = true
			}
		}(i)
	}
	wg.Wait()

	sort.SliceStable(results, func(i, j int) bool {
		if results[i].ok != results[j].ok {
			return results[i].ok
		}
		if results[i].ok && results[j].ok {
			return results[i].speedBps > results[j].speedBps
		}
		return i < j
	})

	return results
}

func downloadWithFallback(candidates []sourceCandidate, destPath string, expectExe bool, emit func(DownloadProgress)) (string, error) {
	if len(candidates) == 0 {
		return "", fmt.Errorf("нет доступных источников загрузки")
	}

	var lastErr error
	for _, c := range candidates {
		err := downloadFileWithProgress(c.name, c.url, destPath, expectExe, emit)
		if err == nil {
			return c.name, nil
		}
		lastErr = fmt.Errorf("%s: %w", c.name, err)
		_ = os.Remove(destPath)
	}
	return "", fmt.Errorf("скачивание обновления не удалось: %w", lastErr)
}

func downloadFileWithProgress(sourceName, url, destPath string, expectExe bool, emit func(DownloadProgress)) error {
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return fmt.Errorf("создание запроса: %w", err)
	}
	req.Header.Set("User-Agent", "Posluchac/"+CurrentVersion)

	client := &http.Client{}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("скачивание обновления: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("сервер вернул статус %d при скачивании", resp.StatusCode)
	}

	total := resp.ContentLength
	if total < 0 {
		total = 0
	}

	out, err := os.Create(destPath)
	if err != nil {
		return fmt.Errorf("создание временного файла: %w", err)
	}

	start := time.Now()
	lastEmit := time.Time{}
	buf := make([]byte, 32*1024)
	var downloaded int64

	report := func(force bool) {
		now := time.Now()
		if !force && now.Sub(lastEmit) < progressInterval {
			return
		}
		lastEmit = now
		elapsed := now.Sub(start).Seconds()
		speed := 0.0
		if elapsed > 0 {
			speed = float64(downloaded) / elapsed
		}
		percent := 0.0
		if total > 0 {
			percent = float64(downloaded) / float64(total) * 100
			if percent > 100 {
				percent = 100
			}
		}
		emit(DownloadProgress{
			Stage:      "downloading",
			Source:     sourceName,
			Downloaded: downloaded,
			Total:      total,
			Percent:    percent,
			SpeedBps:   speed,
		})
	}

	report(true)

	for {
		n, rErr := resp.Body.Read(buf)
		if n > 0 {
			if _, wErr := out.Write(buf[:n]); wErr != nil {
				out.Close()
				return fmt.Errorf("запись файла: %w", wErr)
			}
			downloaded += int64(n)
			report(false)
		}
		if rErr == io.EOF {
			break
		}
		if rErr != nil {
			out.Close()
			return fmt.Errorf("чтение потока: %w", rErr)
		}
	}

	if err := out.Close(); err != nil {
		return fmt.Errorf("закрытие файла: %w", err)
	}

	if downloaded == 0 {
		return fmt.Errorf("получен пустой файл")
	}

	if total > 0 && downloaded < total {
		return fmt.Errorf("файл скачан не полностью (%d из %d байт)", downloaded, total)
	}

	if expectExe && !hasPESignature(destPath) {
		return fmt.Errorf("получен некорректный исполняемый файл")
	}

	if !expectExe {
		zr, err := zip.OpenReader(destPath)
		if err != nil {
			return fmt.Errorf("получен некорректный zip-архив: %w", err)
		}
		_ = zr.Close()
	}

	report(true)
	return nil
}

// hasPESignature verifies that the downloaded file starts with the Windows PE "MZ" magic bytes.
// This protects against proxy mirrors returning an HTML error page with HTTP 200.
func hasPESignature(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	var magic [2]byte
	if _, err := io.ReadFull(f, magic[:]); err != nil {
		return false
	}
	return magic[0] == 'M' && magic[1] == 'Z'
}

// cleanupStaleTempFiles removes leftover temporary updater files from previous interrupted attempts.
func cleanupStaleTempFiles(tempDir string) {
	patterns := []string{
		"Posluchac-update-*.exe",
		"Posluchac-update-*.zip",
		"update-posluchac-*.bat",
	}
	for _, pat := range patterns {
		matches, err := filepath.Glob(filepath.Join(tempDir, pat))
		if err != nil {
			continue
		}
		for _, m := range matches {
			_ = os.Remove(m)
		}
	}
}

// extractExeFromZip extracts Posluchac.exe (or first .exe found) from a zip archive.
func extractExeFromZip(zipPath, destExePath string) error {
	r, err := zip.OpenReader(zipPath)
	if err != nil {
		return fmt.Errorf("чтение zip-архива: %w", err)
	}
	defer r.Close()

	var targetFile *zip.File
	for _, f := range r.File {
		low := strings.ToLower(f.Name)
		if strings.HasSuffix(low, ".exe") {
			if strings.EqualFold(filepath.Base(low), "posluchac.exe") {
				targetFile = f
				break
			}
			if targetFile == nil {
				targetFile = f
			}
		}
	}

	if targetFile == nil {
		return fmt.Errorf("в архиве обновления не найден файл .exe")
	}

	rc, err := targetFile.Open()
	if err != nil {
		return fmt.Errorf("открытие .exe из архива: %w", err)
	}
	defer rc.Close()

	out, err := os.Create(destExePath)
	if err != nil {
		return fmt.Errorf("создание временного exe: %w", err)
	}
	defer out.Close()

	if _, err := io.Copy(out, rc); err != nil {
		return fmt.Errorf("распаковка .exe: %w", err)
	}

	return nil
}

// OpenURL opens the given URL in the default browser on Windows.
func OpenURL(url string) error {
	return exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
}
