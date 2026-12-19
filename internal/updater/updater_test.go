package updater

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"sync/atomic"
	"testing"
	"time"
)

func makeFakeExe(size int) []byte {
	data := bytes.Repeat([]byte("A"), size)
	if len(data) >= 2 {
		data[0] = 'M'
		data[1] = 'Z'
	}
	return data
}

func TestSelectOrderedSourcesFastDirectSkipsMirrors(t *testing.T) {
	payload := makeFakeExe(64 * 1024)
	var mirrorHits int32

	direct := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(payload)
	}))
	defer direct.Close()

	mirror := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&mirrorHits, 1)
		_, _ = w.Write(payload)
	}))
	defer mirror.Close()

	mirrors := []DownloadMirror{
		{Name: "Direct", Prefix: ""},
		{Name: "Mirror1", Prefix: mirror.URL + "/"},
	}

	// Threshold 1 KB/s — localhost direct server is far faster.
	ordered := selectOrderedSources(direct.URL+"/Posluchac.exe", mirrors, 1024, 64*1024, 2*time.Second)
	if len(ordered) != 2 {
		t.Fatalf("expected 2 candidates, got %d", len(ordered))
	}
	if ordered[0].name != "Direct" {
		t.Fatalf("expected Direct first, got %q", ordered[0].name)
	}
	if atomic.LoadInt32(&mirrorHits) != 0 {
		t.Fatalf("expected mirror not to be probed when direct is fast, got %d hits", mirrorHits)
	}
}

func TestSelectOrderedSourcesSlowDirectPicksFastestMirror(t *testing.T) {
	payload := makeFakeExe(32 * 1024)

	slowDirect := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(150 * time.Millisecond)
		_, _ = w.Write(payload)
	}))
	defer slowDirect.Close()

	slowMirror := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(220 * time.Millisecond)
		_, _ = w.Write(payload)
	}))
	defer slowMirror.Close()

	fastMirror := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(10 * time.Millisecond)
		_, _ = w.Write(payload)
	}))
	defer fastMirror.Close()

	mirrors := []DownloadMirror{
		{Name: "Direct", Prefix: ""},
		{Name: "SlowMirror", Prefix: slowMirror.URL + "/"},
		{Name: "FastMirror", Prefix: fastMirror.URL + "/"},
	}

	// Very high threshold forces mirror probing.
	ordered := selectOrderedSources(slowDirect.URL+"/Posluchac.exe", mirrors, 1024*1024*1024, 32*1024, 2*time.Second)
	if ordered[0].name != "FastMirror" {
		t.Fatalf("expected FastMirror first, got %q (all=%+v)", ordered[0].name, ordered)
	}
}

func TestDownloadWithFallbackRejectsInvalidExeAndEmitsProgress(t *testing.T) {
	validExe := makeFakeExe(16 * 1024)

	badProxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("<html>proxy error</html>"))
	}))
	defer badProxy.Close()

	goodMirror := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", strconv.Itoa(len(validExe)))
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(validExe)
	}))
	defer goodMirror.Close()

	dest := filepath.Join(t.TempDir(), "Posluchac-update.exe")
	var events []DownloadProgress

	src, err := downloadWithFallback([]sourceCandidate{
		{name: "BadProxy", url: badProxy.URL + "/Posluchac.exe"},
		{name: "GoodMirror", url: goodMirror.URL + "/Posluchac.exe"},
	}, dest, true, func(p DownloadProgress) {
		events = append(events, p)
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if src != "GoodMirror" {
		t.Fatalf("expected fallback to GoodMirror, got %q", src)
	}
	if !hasPESignature(dest) {
		t.Fatalf("downloaded file missing MZ signature")
	}
	if len(events) == 0 {
		t.Fatalf("expected progress events to be emitted")
	}
	last := events[len(events)-1]
	if last.Stage != "downloading" || last.Source != "GoodMirror" || last.Percent != 100 {
		t.Fatalf("unexpected final progress event: %+v", last)
	}
}

func TestCleanupStaleTempFiles(t *testing.T) {
	dir := t.TempDir()
	stale := filepath.Join(dir, "Posluchac-update-123.exe")
	keep := filepath.Join(dir, "other.exe")
	if err := os.WriteFile(stale, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(keep, []byte("y"), 0o644); err != nil {
		t.Fatal(err)
	}

	cleanupStaleTempFiles(dir)

	if _, err := os.Stat(stale); !os.IsNotExist(err) {
		t.Fatalf("expected stale file to be removed")
	}
	if _, err := os.Stat(keep); err != nil {
		t.Fatalf("expected unrelated file to remain: %v", err)
	}
}
