package lan

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/user/torrent-player/internal/audio"
	"github.com/user/torrent-player/internal/library"
	"github.com/user/torrent-player/internal/lyrics"
)

type mockBackend struct {
	status      audio.Status
	actions     []string
	seekedTo    float64
	volumeSet   float64
	playlists   []library.Playlist
	tracks      []library.Track
	trackByID   map[int64]*library.Track
	version     string
}

func (m *mockBackend) GetStatus() audio.Status        { return m.status }
func (m *mockBackend) EmitMediaAction(action string)  { m.actions = append(m.actions, action) }
func (m *mockBackend) SeekTo(seconds float64) error   { m.seekedTo = seconds; return nil }
func (m *mockBackend) SetVolume(v float64)            { m.volumeSet = v }
func (m *mockBackend) PlayTrack(_, _ string) error    { return nil }
func (m *mockBackend) ListPlaylists() ([]library.Playlist, error) {
	return m.playlists, nil
}
func (m *mockBackend) GetPlaylistTracks(_ int64) ([]library.Track, error) {
	return m.tracks, nil
}
func (m *mockBackend) GetLibrary() ([]library.Track, error) {
	return m.tracks, nil
}
func (m *mockBackend) GetTrack(trackID int64) (*library.Track, error) {
	return m.trackByID[trackID], nil
}
func (m *mockBackend) GetLyrics(_, _, _ string, _ float64, _ string, _ bool) (*lyrics.Result, error) {
	return &lyrics.Result{Found: false}, nil
}
func (m *mockBackend) GetVersion() string { return m.version }

func TestLANServerAuthAndEndpoints(t *testing.T) {
	tmpDir := t.TempDir()
	audioPath := filepath.Join(tmpDir, "test.mp3")
	if err := os.WriteFile(audioPath, []byte("fake-mp3-bytes"), 0o644); err != nil {
		t.Fatal(err)
	}

	track := library.Track{
		ID:       1,
		Title:    "Test Song",
		Artist:   "Test Artist",
		FileName: "test.mp3",
		FilePath: audioPath,
	}

	mock := &mockBackend{
		version:   "1.4.2",
		status:    audio.Status{State: audio.StatePlaying, Volume: 0.75},
		playlists: []library.Playlist{{ID: 1, Name: "Favorites"}},
		tracks:    []library.Track{track},
		trackByID: map[int64]*library.Track{1: &track},
	}

	srv := NewServer(mock, DefaultPort, "1234")
	mux := http.NewServeMux()
	srv.registerRoutes(mux)
	handler := srv.withCORS(mux)

	// 1. Ping should succeed without PIN
	req := httptest.NewRequest(http.MethodGet, "/api/ping", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 for /api/ping, got %d", rec.Code)
	}

	// 2. Remote status without PIN should return 401
	req = httptest.NewRequest(http.MethodGet, "/api/remote/status", nil)
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 without PIN, got %d", rec.Code)
	}

	// 3. Remote status with valid PIN should succeed
	req = httptest.NewRequest(http.MethodGet, "/api/remote/status", nil)
	req.Header.Set("X-Posluchac-Pin", "1234")
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 with valid PIN, got %d", rec.Code)
	}

	// 4. Remote playpause + seek + volume
	req = httptest.NewRequest(http.MethodPost, "/api/remote/playpause", nil)
	req.Header.Set("X-Posluchac-Pin", "1234")
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || len(mock.actions) != 1 || mock.actions[0] != "media:playpause" {
		t.Fatalf("playpause failed: code=%d actions=%v", rec.Code, mock.actions)
	}

	seekBody, _ := json.Marshal(map[string]float64{"seconds": 42.5})
	req = httptest.NewRequest(http.MethodPost, "/api/remote/seek", bytes.NewReader(seekBody))
	req.Header.Set("X-Posluchac-Pin", "1234")
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || mock.seekedTo != 42.5 {
		t.Fatalf("seek failed: code=%d seekedTo=%v", rec.Code, mock.seekedTo)
	}

	// 5. Sync playlists & download track file
	req = httptest.NewRequest(http.MethodGet, "/api/sync/playlists", nil)
	req.Header.Set("X-Posluchac-Pin", "1234")
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("sync playlists failed: code=%d", rec.Code)
	}

	req = httptest.NewRequest(http.MethodGet, "/api/sync/tracks/1/file?pin=1234", nil)
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || rec.Body.String() != "fake-mp3-bytes" {
		t.Fatalf("sync track file failed: code=%d body=%q", rec.Code, rec.Body.String())
	}
}
