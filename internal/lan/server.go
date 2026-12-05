// Package lan provides an optional local-network HTTP/WebSocket server and UDP discovery
// responder so mobile clients (e.g. Posluchac Android) can remotely control desktop playback
// and sync playlists/tracks over Wi-Fi.
package lan

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	"github.com/user/torrent-player/internal/audio"
	"github.com/user/torrent-player/internal/library"
	"github.com/user/torrent-player/internal/lyrics"
)

const (
	// DefaultPort is the TCP port for the LAN HTTP/WebSocket API.
	DefaultPort = 8765
	// DiscoveryPort is the UDP port for LAN auto-discovery broadcasts.
	DiscoveryPort = 8766
	discoverProbe = "POSLUCHAC_DISCOVER"
)

// Backend defines the desktop application capabilities exposed to LAN clients.
type Backend interface {
	GetStatus() audio.Status
	EmitMediaAction(action string)
	SeekTo(seconds float64) error
	SetVolume(v float64)
	PlayTrack(infoHash, filePath string) error
	ListPlaylists() ([]library.Playlist, error)
	GetPlaylistTracks(playlistID int64) ([]library.Track, error)
	GetLibrary() ([]library.Track, error)
	GetTrack(trackID int64) (*library.Track, error)
	GetLyrics(artist, title, album string, durationSec float64, filePath string, force bool) (*lyrics.Result, error)
	GetVersion() string
}

// Info describes the current LAN server status and connection details for the UI.
type Info struct {
	Enabled bool     `json:"enabled"`
	Port    int      `json:"port"`
	Pin     string   `json:"pin"`
	IPs     []string `json:"ips"`
	Host    string   `json:"host"`
}

// PlaylistSummary extends library.Playlist with its track count for mobile sync listing.
type PlaylistSummary struct {
	ID         int64     `json:"id"`
	Name       string    `json:"name"`
	CreatedAt  time.Time `json:"createdAt"`
	TrackCount int       `json:"trackCount"`
}

type pingResponse struct {
	App         string `json:"app"`
	Name        string `json:"name"`
	Version     string `json:"version"`
	Port        int    `json:"port"`
	PinRequired bool   `json:"pinRequired"`
}

type remoteStatusPayload struct {
	audio.Status
	Host string `json:"host"`
}

// Server manages the lifecycle of the LAN HTTP/WebSocket server and UDP discovery responder.
type Server struct {
	backend  Backend
	mu       sync.RWMutex
	enabled  bool
	port     int
	pin      string
	httpSrv  *http.Server
	udpConn  *net.UDPConn
	stopCh   chan struct{}
	upgrader websocket.Upgrader
}

// NewServer creates a stopped LAN server bound to the given Backend.
func NewServer(backend Backend, port int, pin string) *Server {
	if port <= 0 {
		port = DefaultPort
	}
	if pin == "" {
		pin = GeneratePin()
	}
	return &Server{
		backend: backend,
		port:    port,
		pin:     pin,
		upgrader: websocket.Upgrader{
			CheckOrigin: func(r *http.Request) bool { return true },
		},
	}
}

// GeneratePin returns a random 4-digit numeric PIN string.
func GeneratePin() string {
	n, err := rand.Int(rand.Reader, big.NewInt(10000))
	if err != nil {
		return "1420"
	}
	return fmt.Sprintf("%04d", n.Int64())
}

// Start starts the HTTP/WebSocket server and UDP discovery listener if not already running.
func (s *Server) Start() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.enabled {
		return nil
	}

	mux := http.NewServeMux()
	s.registerRoutes(mux)

	addr := fmt.Sprintf("0.0.0.0:%d", s.port)
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("listen %s: %w", addr, err)
	}

	srv := &http.Server{
		Handler:           s.withCORS(mux),
		ReadHeaderTimeout: 10 * time.Second,
	}

	stopCh := make(chan struct{})
	s.httpSrv = srv
	s.stopCh = stopCh
	s.enabled = true

	go func() {
		if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			fmt.Println("lan http server error:", err)
		}
	}()

	go s.runDiscovery(stopCh)

	return nil
}

// Stop gracefully shuts down the HTTP server and UDP discovery listener.
func (s *Server) Stop() {
	s.mu.Lock()
	if !s.enabled {
		s.mu.Unlock()
		return
	}
	s.enabled = false
	srv := s.httpSrv
	udp := s.udpConn
	stopCh := s.stopCh
	s.httpSrv = nil
	s.udpConn = nil
	s.stopCh = nil
	s.mu.Unlock()

	if stopCh != nil {
		close(stopCh)
	}
	if udp != nil {
		_ = udp.Close()
	}
	if srv != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = srv.Shutdown(ctx)
	}
}

// SetPin updates the active 4-digit PIN required by LAN clients.
func (s *Server) SetPin(pin string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if pin != "" {
		s.pin = pin
	}
}

// Info returns the current connection info, local IPv4 addresses, and active state.
func (s *Server) Info() Info {
	s.mu.RLock()
	enabled := s.enabled
	port := s.port
	pin := s.pin
	s.mu.RUnlock()

	host, _ := os.Hostname()
	return Info{
		Enabled: enabled,
		Port:    port,
		Pin:     pin,
		IPs:     localIPv4s(),
		Host:    host,
	}
}

func (s *Server) runDiscovery(stopCh <-chan struct{}) {
	addr := &net.UDPAddr{IP: net.IPv4zero, Port: DiscoveryPort}
	conn, err := net.ListenUDP("udp4", addr)
	if err != nil {
		fmt.Println("lan udp discovery error:", err)
		return
	}

	s.mu.Lock()
	if !s.enabled {
		s.mu.Unlock()
		_ = conn.Close()
		return
	}
	s.udpConn = conn
	s.mu.Unlock()

	buf := make([]byte, 512)
	for {
		n, remoteAddr, err := conn.ReadFromUDP(buf)
		if err != nil {
			select {
			case <-stopCh:
				return
			default:
				continue
			}
		}
		msg := strings.TrimSpace(string(buf[:n]))
		if msg == discoverProbe {
			payload, _ := json.Marshal(s.buildPing())
			_, _ = conn.WriteToUDP(payload, remoteAddr)
		}
	}
}

func (s *Server) buildPing() pingResponse {
	host, _ := os.Hostname()
	s.mu.RLock()
	port := s.port
	hasPin := s.pin != ""
	s.mu.RUnlock()

	return pingResponse{
		App:         "Posluchac",
		Name:        host,
		Version:     s.backend.GetVersion(),
		Port:        port,
		PinRequired: hasPin,
	}
}

func (s *Server) withCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, X-Posluchac-Pin")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) requireAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		s.mu.RLock()
		expected := s.pin
		s.mu.RUnlock()

		if expected != "" {
			got := r.Header.Get("X-Posluchac-Pin")
			if got == "" {
				got = r.URL.Query().Get("pin")
			}
			if subtle.ConstantTimeCompare([]byte(got), []byte(expected)) != 1 {
				writeJSONError(w, http.StatusUnauthorized, "invalid or missing PIN")
				return
			}
		}
		next(w, r)
	}
}

func (s *Server) registerRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/api/ping", s.handlePing)

	// Remote control endpoints
	mux.HandleFunc("/api/remote/status", s.requireAuth(s.handleRemoteStatus))
	mux.HandleFunc("/api/remote/playpause", s.requireAuth(s.handleMediaAction("media:playpause")))
	mux.HandleFunc("/api/remote/next", s.requireAuth(s.handleMediaAction("media:next")))
	mux.HandleFunc("/api/remote/prev", s.requireAuth(s.handleMediaAction("media:prev")))
	mux.HandleFunc("/api/remote/stop", s.requireAuth(s.handleMediaAction("media:stop")))
	mux.HandleFunc("/api/remote/seek", s.requireAuth(s.handleRemoteSeek))
	mux.HandleFunc("/api/remote/volume", s.requireAuth(s.handleRemoteVolume))
	mux.HandleFunc("/api/remote/play", s.requireAuth(s.handleRemotePlay))
	mux.HandleFunc("/api/remote/cover", s.requireAuth(s.handleRemoteCover))
	mux.HandleFunc("/api/remote/lyrics", s.requireAuth(s.handleRemoteLyrics))
	mux.HandleFunc("/api/remote/ws", s.requireAuth(s.handleRemoteWS))

	// Playlist and track sync endpoints
	mux.HandleFunc("/api/sync/playlists", s.requireAuth(s.handleSyncPlaylists))
	mux.HandleFunc("/api/sync/playlists/", s.requireAuth(s.handleSyncPlaylistTracks))
	mux.HandleFunc("/api/sync/library", s.requireAuth(s.handleSyncLibrary))
	mux.HandleFunc("/api/sync/tracks/", s.requireAuth(s.handleSyncTrackResource))
}

func (s *Server) handlePing(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	writeJSON(w, http.StatusOK, s.buildPing())
}

func (s *Server) handleRemoteStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	host, _ := os.Hostname()
	writeJSON(w, http.StatusOK, remoteStatusPayload{
		Status: s.backend.GetStatus(),
		Host:   host,
	})
}

func (s *Server) handleMediaAction(action string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		s.backend.EmitMediaAction(action)
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	}
}

func (s *Server) handleRemoteSeek(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var body struct {
		Seconds float64 `json:"seconds"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid json")
		return
	}
	if err := s.backend.SeekTo(body.Seconds); err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleRemoteVolume(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var body struct {
		Volume float64 `json:"volume"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid json")
		return
	}
	s.backend.SetVolume(body.Volume)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleRemotePlay(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var body struct {
		TrackID  int64  `json:"trackId"`
		InfoHash string `json:"infoHash"`
		FilePath string `json:"filePath"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid json")
		return
	}
	if body.TrackID > 0 {
		t, err := s.backend.GetTrack(body.TrackID)
		if err != nil || t == nil {
			writeJSONError(w, http.StatusNotFound, "track not found")
			return
		}
		body.InfoHash = t.InfoHash
		body.FilePath = t.FilePath
	}
	if body.FilePath == "" {
		writeJSONError(w, http.StatusBadRequest, "trackId or filePath required")
		return
	}
	if err := s.backend.PlayTrack(body.InfoHash, body.FilePath); err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleRemoteCover(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	coverPath := r.URL.Query().Get("path")
	if coverPath == "" {
		http.NotFound(w, r)
		return
	}
	serveCoverFile(w, r, coverPath)
}

func (s *Server) handleRemoteLyrics(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	st := s.backend.GetStatus()
	if st.Track == nil {
		writeJSON(w, http.StatusOK, &lyrics.Result{Found: false})
		return
	}
	res, err := s.backend.GetLyrics(
		st.Track.Artist,
		st.Track.Title,
		st.Track.Album,
		st.DurationSec,
		st.Track.FilePath,
		r.URL.Query().Get("force") == "true",
	)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleRemoteWS(w http.ResponseWriter, r *http.Request) {
	conn, err := s.upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer conn.Close()

	host, _ := os.Hostname()
	done := make(chan struct{})

	// Read incoming remote control commands from the phone
	go func() {
		defer close(done)
		for {
			var cmd struct {
				Action  string  `json:"action"`
				Seconds float64 `json:"seconds"`
				Volume  float64 `json:"volume"`
			}
			if err := conn.ReadJSON(&cmd); err != nil {
				return
			}
			switch cmd.Action {
			case "playpause":
				s.backend.EmitMediaAction("media:playpause")
			case "next":
				s.backend.EmitMediaAction("media:next")
			case "prev":
				s.backend.EmitMediaAction("media:prev")
			case "stop":
				s.backend.EmitMediaAction("media:stop")
			case "seek":
				_ = s.backend.SeekTo(cmd.Seconds)
			case "volume":
				s.backend.SetVolume(cmd.Volume)
			}
		}
	}()

	ticker := time.NewTicker(400 * time.Millisecond)
	defer ticker.Stop()

	sendStatus := func() error {
		return conn.WriteJSON(remoteStatusPayload{
			Status: s.backend.GetStatus(),
			Host:   host,
		})
	}

	if err := sendStatus(); err != nil {
		return
	}

	for {
		select {
		case <-done:
			return
		case <-ticker.C:
			if err := sendStatus(); err != nil {
				return
			}
		}
	}
}

func (s *Server) handleSyncPlaylists(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	playlists, err := s.backend.ListPlaylists()
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	result := make([]PlaylistSummary, 0, len(playlists))
	for _, p := range playlists {
		tracks, err := s.backend.GetPlaylistTracks(p.ID)
		count := 0
		if err == nil {
			count = len(tracks)
		}
		result = append(result, PlaylistSummary{
			ID:         p.ID,
			Name:       p.Name,
			CreatedAt:  p.CreatedAt,
			TrackCount: count,
		})
	}
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) handleSyncPlaylistTracks(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	// Expected path: /api/sync/playlists/{id}/tracks
	trimmed := strings.TrimPrefix(r.URL.Path, "/api/sync/playlists/")
	parts := strings.Split(strings.Trim(trimmed, "/"), "/")
	if len(parts) != 2 || parts[1] != "tracks" {
		http.NotFound(w, r)
		return
	}
	playlistID, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil || playlistID <= 0 {
		writeJSONError(w, http.StatusBadRequest, "invalid playlist id")
		return
	}
	tracks, err := s.backend.GetPlaylistTracks(playlistID)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if tracks == nil {
		tracks = []library.Track{}
	}
	writeJSON(w, http.StatusOK, tracks)
}

func (s *Server) handleSyncLibrary(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	tracks, err := s.backend.GetLibrary()
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if tracks == nil {
		tracks = []library.Track{}
	}
	writeJSON(w, http.StatusOK, tracks)
}

func (s *Server) handleSyncTrackResource(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	// Expected paths: /api/sync/tracks/{id}/file | /cover | /lyrics
	trimmed := strings.TrimPrefix(r.URL.Path, "/api/sync/tracks/")
	parts := strings.Split(strings.Trim(trimmed, "/"), "/")
	if len(parts) != 2 {
		http.NotFound(w, r)
		return
	}
	trackID, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil || trackID <= 0 {
		writeJSONError(w, http.StatusBadRequest, "invalid track id")
		return
	}
	track, err := s.backend.GetTrack(trackID)
	if err != nil || track == nil {
		writeJSONError(w, http.StatusNotFound, "track not found")
		return
	}

	switch parts[1] {
	case "file":
		fi, err := os.Stat(track.FilePath)
		if err != nil || fi.IsDir() {
			writeJSONError(w, http.StatusNotFound, "audio file not found on disk")
			return
		}
		fileName := track.FileName
		if fileName == "" {
			fileName = filepath.Base(track.FilePath)
		}
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, strings.ReplaceAll(fileName, `"`, "_")))
		http.ServeFile(w, r, track.FilePath)
	case "cover":
		if track.CoverPath == "" {
			http.NotFound(w, r)
			return
		}
		serveCoverFile(w, r, track.CoverPath)
	case "lyrics":
		res, err := s.backend.GetLyrics(track.Artist, track.Title, track.Album, track.DurationSec, track.FilePath, false)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, res)
	default:
		http.NotFound(w, r)
	}
}

func serveCoverFile(w http.ResponseWriter, r *http.Request, coverPath string) {
	ext := strings.ToLower(filepath.Ext(coverPath))
	switch ext {
	case ".jpg", ".jpeg":
		w.Header().Set("Content-Type", "image/jpeg")
	case ".png":
		w.Header().Set("Content-Type", "image/png")
	case ".webp":
		w.Header().Set("Content-Type", "image/webp")
	default:
		http.NotFound(w, r)
		return
	}
	fi, err := os.Stat(coverPath)
	if err != nil || fi.IsDir() {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Cache-Control", "public, max-age=86400")
	http.ServeFile(w, r, coverPath)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeJSONError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func localIPv4s() []string {
	var ips []string
	ifaces, err := net.Interfaces()
	if err != nil {
		return ips
	}
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, addr := range addrs {
			var ip net.IP
			switch v := addr.(type) {
			case *net.IPNet:
				ip = v.IP
			case *net.IPAddr:
				ip = v.IP
			}
			if ip == nil || ip.IsLoopback() {
				continue
			}
			ip4 := ip.To4()
			if ip4 == nil {
				continue
			}
			// Skip link-local 169.254.x.x
			if ip4[0] == 169 && ip4[1] == 254 {
				continue
			}
			ips = append(ips, ip4.String())
		}
	}
	return ips
}
