// Package torrent wraps anacrolix/torrent and exposes a modular engine for
// selective downloading, high-throughput seeding, and low-latency streaming preview.
package torrent

import (
	"path/filepath"
	"strings"
	"time"

	"github.com/anacrolix/torrent"
)

// TorrentState represents the lifecycle state of a managed torrent.
type TorrentState string

const (
	StateQueued      TorrentState = "queued"
	StateDownloading TorrentState = "downloading"
	StateSeeding     TorrentState = "seeding"
	StatePaused      TorrentState = "paused"
)

// ManagedTorrent wraps a torrent.Torrent with player-specific selection and speed metadata.
type ManagedTorrent struct {
	T               *torrent.Torrent
	InfoHash        string
	Name            string
	MagnetURI       string
	State           TorrentState
	SelectedPaths   []string // relative paths chosen by the user for selective download
	DownloadAll     bool     // true if user explicitly requested all files
	AddedAt         time.Time
	lastReadBytes   int64
	lastWriteBytes  int64
	lastSpeedSample time.Time
	downloadSpeed   float64
	uploadSpeed     float64
	zeroPeerSince   time.Time
	lastRecoveryAt  time.Time
}

// DownloadProgress holds current download/upload stats for the UI.
type DownloadProgress struct {
	InfoHash          string  `json:"infoHash"`
	Name              string  `json:"name"`
	Downloaded        int64   `json:"downloaded"`
	Total             int64   `json:"total"`
	PercentDone       float64 `json:"percentDone"`
	DownloadSpeed     float64 `json:"downloadSpeed"`
	UploadSpeed       float64 `json:"uploadSpeed"`
	Seeders           int     `json:"seeders"`
	Peers             int     `json:"peers"`
	Leechers          int     `json:"leechers"`
	State             string  `json:"state"`
	AddedAt           int64   `json:"addedAt"`
	SelectedCount     int     `json:"selectedCount"`
	SelectedTrack     string  `json:"selectedTrack,omitempty"`
	DownloadLimitKBps int     `json:"downloadLimitKBps"`
	UploadLimitKBps   int     `json:"uploadLimitKBps"`
}

// FileInfo describes an audio file within a torrent.
type FileInfo struct {
	Path           string  `json:"path"`
	Name           string  `json:"name"`
	Size           int64   `json:"size"`
	InfoHash       string  `json:"infoHash"`
	BytesCompleted int64   `json:"bytesCompleted"`
	PercentDone    float64 `json:"percentDone"`
	IsSelected     bool    `json:"isSelected"`
	IsComplete     bool    `json:"isComplete"`
}

// CacheStats reports current torrent cache size and configured limit.
type CacheStats struct {
	SizeBytes int64 `json:"sizeBytes"`
	LimitMB   int   `json:"limitMB"`
}

// selectionMatcher resolves whether a torrent file (or accompanying cover art)
// is part of the user's active selection.
type selectionMatcher struct {
	downloadAll  bool
	files        map[string]bool
	filesLower   map[string]bool
	dirs         map[string]bool
	dirsLower    map[string]bool
}

func newSelectionMatcher(downloadAll bool, selectedPaths []string) selectionMatcher {
	m := selectionMatcher{
		downloadAll: downloadAll,
		files:       make(map[string]bool, len(selectedPaths)*2),
		filesLower:  make(map[string]bool, len(selectedPaths)),
		dirs:        make(map[string]bool, len(selectedPaths)),
		dirsLower:   make(map[string]bool, len(selectedPaths)),
	}
	if downloadAll {
		return m
	}
	for _, p := range selectedPaths {
		norm := normalizeRelPath(p)
		m.files[p] = true
		m.files[norm] = true
		m.filesLower[strings.ToLower(norm)] = true

		d := filepath.Clean(filepath.Dir(norm))
		m.dirs[d] = true
		m.dirsLower[strings.ToLower(d)] = true

		// Multi-disc releases often keep cover art one level above CD1/Disc 1.
		baseD := strings.ToLower(filepath.Base(d))
		if strings.HasPrefix(baseD, "cd") || strings.HasPrefix(baseD, "disc") {
			parent := filepath.Clean(filepath.Dir(d))
			if parent != "." && parent != "/" && parent != "\\" {
				m.dirs[parent] = true
				m.dirsLower[strings.ToLower(parent)] = true
			}
		}
	}
	return m
}

func (m selectionMatcher) matchesFile(fPath string) bool {
	if m.downloadAll {
		return true
	}
	norm := normalizeRelPath(fPath)
	return m.files[fPath] || m.files[norm] || m.filesLower[strings.ToLower(norm)]
}

func (m selectionMatcher) matchesCover(fPath string) bool {
	if !isCoverImageFile(fPath) {
		return false
	}
	if m.downloadAll {
		return true
	}
	norm := normalizeRelPath(fPath)
	d := filepath.Clean(filepath.Dir(norm))
	return m.dirs[d] || m.dirsLower[strings.ToLower(d)]
}

func (m selectionMatcher) matchesAny(fPath string) bool {
	return m.matchesFile(fPath) || m.matchesCover(fPath)
}

// normalizeRelPath converts forward/backslashes to the OS separator and cleans the path.
func normalizeRelPath(p string) string {
	p = strings.ReplaceAll(p, "/", string(filepath.Separator))
	p = strings.ReplaceAll(p, "\\", string(filepath.Separator))
	return filepath.Clean(p)
}

func isAudioFile(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".mp3", ".flac", ".ogg", ".wav":
		return true
	default:
		return false
	}
}

func isCoverImageFile(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".jpg", ".jpeg", ".png", ".webp":
		return true
	default:
		return false
	}
}
