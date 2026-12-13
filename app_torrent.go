package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/user/torrent-player/internal/audio"
	"github.com/user/torrent-player/internal/logger"
	"github.com/user/torrent-player/internal/search"
	torrentpkg "github.com/user/torrent-player/internal/torrent"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// ─── Torrent ─────────────────────────────────────────────────────────────────

// AddMagnet adds a torrent via magnet link. Returns the info hash.
func (a *App) AddMagnet(magnetURI string) (string, error) {
	if a.engine == nil {
		return "", fmt.Errorf("torrent engine not initialized")
	}
	return a.engine.AddMagnet(magnetURI)
}

// AddTorrentFile adds a torrent from a local .torrent file.
func (a *App) AddTorrentFile(filePath string) (string, error) {
	if a.engine == nil {
		return "", fmt.Errorf("torrent engine not initialized")
	}
	return a.engine.AddTorrentFile(filePath)
}

// PendingTorrent is returned by AddFromResultPending with the file list
// so the frontend can display a file picker before downloading starts.
type PendingTorrent struct {
	InfoHash string                `json:"infoHash"`
	Name     string                `json:"name"`
	Files    []torrentpkg.FileInfo `json:"files"`
}

// AddFromResultPending resolves the torrent from a search result,
// fetches metadata, and returns the file list WITHOUT starting download.
// The frontend should then call DownloadSelectedFiles with chosen paths.
func (a *App) AddFromResultPending(result search.Result) (PendingTorrent, error) {
	if a.engine == nil {
		return PendingTorrent{}, fmt.Errorf("torrent engine not initialized")
	}
	var infoHash string
	var files []torrentpkg.FileInfo
	var err error

	if result.MagnetURI != "" {
		infoHash, files, err = a.engine.AddMagnetPending(result.MagnetURI)
	} else {
		switch result.Source {
		case "rutracker":
			if a.rutracker == nil {
				return PendingTorrent{}, fmt.Errorf("rutracker searcher not initialized")
			}
			data, dlErr := a.rutracker.DownloadTorrentFile(a.ctx, result.TorrentURL)
			if dlErr != nil {
				return PendingTorrent{}, dlErr
			}
			infoHash, files, err = a.addTorrentBytesPending(data)

		case "1337x":
			x := search.NewX1337Searcher()
			magnet, mErr := x.GetMagnet(a.ctx, result.TorrentURL)
			if mErr != nil {
				return PendingTorrent{}, mErr
			}
			infoHash, files, err = a.engine.AddMagnetPending(magnet)

		default:
			if result.TorrentURL == "" {
				return PendingTorrent{}, fmt.Errorf("cannot resolve torrent for source %q", result.Source)
			}
			resolvedMagnet, data, dlErr := search.ResolveTorrentURL(a.ctx, result.TorrentURL)
			if dlErr != nil {
				return PendingTorrent{}, dlErr
			}
			if resolvedMagnet != "" {
				infoHash, files, err = a.engine.AddMagnetPending(resolvedMagnet)
			} else {
				infoHash, files, err = a.addTorrentBytesPending(data)
			}
		}
	}

	if err != nil {
		logger.Warn("torrent", "AddFromResultPending failed (%q, source=%q): %v", result.Title, result.Source, err)
		return PendingTorrent{}, err
	}
	return PendingTorrent{InfoHash: infoHash, Name: result.Title, Files: files}, nil
}

func (a *App) addTorrentBytesPending(data []byte) (string, []torrentpkg.FileInfo, error) {
	if a.engine == nil {
		return "", nil, fmt.Errorf("torrent engine not initialized")
	}
	tmp, tmpErr := os.CreateTemp("", "tp-*.torrent")
	if tmpErr != nil {
		return "", nil, tmpErr
	}
	defer os.Remove(tmp.Name())
	if _, wErr := tmp.Write(data); wErr != nil {
		tmp.Close()
		return "", nil, wErr
	}
	tmp.Close()
	return a.engine.AddTorrentFilePending(tmp.Name())
}

// DownloadSelectedFiles starts downloading only the specified file paths
// within the torrent identified by infoHash.
func (a *App) DownloadSelectedFiles(infoHash string, selectedPaths []string) error {
	if a.engine == nil {
		return fmt.Errorf("torrent engine not initialized")
	}
	return a.engine.DownloadSelectedFiles(infoHash, selectedPaths)
}

// CancelPendingTorrent drops a pending preview torrent without saving or downloading it.
func (a *App) CancelPendingTorrent(infoHash string) {
	if a.player != nil {
		if a.player.IsLoading(infoHash) {
			// User closed the preview modal while buffering was still hanging: abort the stuck decode/reader
			a.player.Stop()
		} else {
			st := a.player.Status()
			if st.Track != nil && strings.EqualFold(st.Track.InfoHash, infoHash) && st.State != audio.StateStopped {
				// Don't kill audio stream if user is actively listening or paused on preview
				return
			}
		}
	}
	if a.engine == nil {
		return
	}
	a.engine.CancelPendingTorrent(infoHash)
}

// GetProgress returns download/upload progress for all active torrents.
func (a *App) GetProgress() []torrentpkg.DownloadProgress {
	if a.engine == nil {
		return []torrentpkg.DownloadProgress{}
	}
	return a.engine.GetProgress()
}

// ListTorrentFiles returns audio files within a torrent.
func (a *App) ListTorrentFiles(infoHash string) ([]torrentpkg.FileInfo, error) {
	if a.engine == nil {
		return nil, fmt.Errorf("torrent engine not initialized")
	}
	return a.engine.ListFiles(infoHash)
}

// AddTorrentFileToDownload starts downloading an individual file from an existing torrent.
func (a *App) AddTorrentFileToDownload(infoHash, filePath string) error {
	if a.engine == nil {
		return fmt.Errorf("torrent engine not initialized")
	}
	return a.engine.AddFileToTorrent(infoHash, filePath)
}

// RemoveTorrentFileFromDownload cancels downloading of an individual file, deletes its local copy, and cleans up the library.
func (a *App) RemoveTorrentFileFromDownload(infoHash, filePath string) error {
	if a.engine == nil {
		return fmt.Errorf("torrent engine not initialized")
	}
	if err := a.engine.RemoveFileFromTorrent(infoHash, filePath); err != nil {
		return err
	}
	// Clean up any deleted track from the library DB
	_, _ = a.ScanLibrary()
	return nil
}

// PauseTorrent pauses a torrent download.
func (a *App) PauseTorrent(infoHash string) error {
	if a.engine == nil {
		return fmt.Errorf("torrent engine not initialized")
	}
	return a.engine.PauseTorrent(infoHash)
}

// ResumeTorrent resumes a paused torrent.
func (a *App) ResumeTorrent(infoHash string) error {
	if a.engine == nil {
		return fmt.Errorf("torrent engine not initialized")
	}
	return a.engine.ResumeTorrent(infoHash)
}

// RemoveTorrent removes a torrent. deleteFiles=true also deletes local files.
func (a *App) RemoveTorrent(infoHash string, deleteFiles bool) error {
	if a.engine == nil {
		return fmt.Errorf("torrent engine not initialized")
	}
	if a.player != nil {
		st := a.player.Status()
		if st.Track != nil && strings.EqualFold(st.Track.InfoHash, infoHash) {
			a.player.Stop()
		}
	}
	if err := a.engine.RemoveTorrent(infoHash, deleteFiles); err != nil {
		return err
	}
	if deleteFiles && a.library != nil {
		_, _ = a.ScanLibrary()
	}
	return nil
}

// SpeedLimits holds bandwidth limitations in KB/s (0 = unlimited).
type SpeedLimits struct {
	DownloadKBps int `json:"downloadKBps"`
	UploadKBps   int `json:"uploadKBps"`
}

// GetTorrentSpeedLimits returns the current download and upload speed limits in KB/s.
func (a *App) GetTorrentSpeedLimits() SpeedLimits {
	if a.engine == nil {
		return SpeedLimits{}
	}
	dl, ul := a.engine.GetSpeedLimits()
	return SpeedLimits{DownloadKBps: dl, UploadKBps: ul}
}

// SetTorrentSpeedLimits configures download and upload speed limits in KB/s (0 = unlimited).
func (a *App) SetTorrentSpeedLimits(downloadKBps, uploadKBps int) error {
	if a.engine == nil {
		return fmt.Errorf("torrent engine not initialized")
	}
	a.engine.SetDownloadLimit(downloadKBps)
	a.engine.SetUploadLimit(uploadKBps)
	return nil
}

// GetCacheStats returns current torrent cache size and configured limit in MB.
func (a *App) GetCacheStats() torrentpkg.CacheStats {
	if a.engine == nil {
		return torrentpkg.CacheStats{}
	}
	return a.engine.GetCacheStats()
}

// SetCacheLimitMB sets the maximum torrent cache size in MB (0 = unlimited).
func (a *App) SetCacheLimitMB(limitMB int) error {
	if a.engine == nil {
		return fmt.Errorf("torrent engine not initialized")
	}
	return a.engine.SetCacheLimitMB(limitMB)
}

// ClearTorrentCache deletes inactive cached files and returns freed bytes.
func (a *App) ClearTorrentCache() (int64, error) {
	if a.engine == nil {
		return 0, fmt.Errorf("torrent engine not initialized")
	}
	activeHash := ""
	if a.player != nil {
		if st := a.player.Status(); st.Track != nil {
			activeHash = st.Track.InfoHash
		}
	}
	return a.engine.ClearCache(activeHash)
}

// ChooseDownloadDirDialog opens the system directory picker to select a new download folder.
func (a *App) ChooseDownloadDirDialog(title string) (string, error) {
	dialogTitle := strings.TrimSpace(title)
	if dialogTitle == "" {
		dialogTitle = "Выберите папку для загрузок / Select Download Folder"
	}
	opts := runtime.OpenDialogOptions{
		Title: dialogTitle,
	}
	cur := a.GetDownloadDir()
	if cur != "" {
		if fi, err := os.Stat(cur); err == nil && fi.IsDir() {
			opts.DefaultDirectory = cur
		}
	}
	return runtime.OpenDirectoryDialog(a.ctx, opts)
}

// SetDownloadDir updates the music download folder, persists it to SQLite,
// updates the torrent engine export directory, and sets it as the default library folder.
func (a *App) SetDownloadDir(dir string) (string, error) {
	return a.SetDownloadDirWithMigration(dir, false)
}

// SetDownloadDirWithMigration updates the music download folder, optionally migrating
// existing audio/cover files and rewriting library track paths from the previous folder.
func (a *App) SetDownloadDirWithMigration(dir string, moveExisting bool) (string, error) {
	cleaned := filepath.Clean(strings.TrimSpace(dir))
	if cleaned == "" || cleaned == "." {
		return "", fmt.Errorf("invalid download directory")
	}
	if err := os.MkdirAll(cleaned, 0o755); err != nil {
		return "", fmt.Errorf("cannot create directory: %w", err)
	}

	prevDir := filepath.Clean(strings.TrimSpace(a.GetDownloadDir()))
	if prevDir == "." {
		prevDir = ""
	}

	if moveExisting && prevDir != "" && !strings.EqualFold(prevDir, cleaned) {
		if a.player != nil {
			st := a.player.Status()
			if st.State != audio.StateStopped && st.Track != nil {
				trackPath := st.Track.FilePath
				if !filepath.IsAbs(trackPath) {
					trackPath = filepath.Join(prevDir, trackPath)
				}
				if isPathWithinDir(trackPath, prevDir) {
					a.player.Stop()
				}
			}
		}

		migrateDownloadFolder(prevDir, cleaned)

		if a.library != nil {
			if err := a.library.MoveTracksDirectory(prevDir, cleaned); err != nil {
				logger.Warn("db", "MoveTracksDirectory(%s -> %s) failed: %v", prevDir, cleaned, err)
			}
		}
	}

	if a.engine != nil {
		if err := a.engine.SetExportDir(cleaned); err != nil {
			return "", err
		}
	}

	if a.library != nil {
		if sqlDB := a.library.SQLDB(); sqlDB != nil {
			if _, err := sqlDB.Exec(`
				INSERT INTO app_settings (key, value) VALUES ('download_dir', ?)
				ON CONFLICT(key) DO UPDATE SET value = excluded.value`, cleaned); err != nil {
				return "", fmt.Errorf("save download_dir setting: %w", err)
			}
		}
		if err := a.library.SetDefaultFolder(cleaned); err != nil {
			logger.Warn("db", "SetDefaultFolder(%s) failed: %v", cleaned, err)
		}
	}

	a.downloadDirMu.Lock()
	a.downloadDir = cleaned
	a.downloadDirMu.Unlock()

	logger.Info("app", "downloadDir updated to %s (moveExisting=%v)", cleaned, moveExisting)
	go func() {
		_, _ = a.ScanLibrary()
	}()
	return cleaned, nil
}

// ResetDownloadDir restores the download folder to the default Music/Posluchac directory.
func (a *App) ResetDownloadDir() (string, error) {
	return a.SetDownloadDir(a.defaultDlDir)
}

func migrateDownloadFolder(srcDir, dstDir string) {
	info, err := os.Stat(srcDir)
	if err != nil || !info.IsDir() {
		return
	}

	var subdirs []string
	_ = filepath.WalkDir(srcDir, func(path string, d os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return nil
		}
		if d.IsDir() {
			if !strings.EqualFold(path, srcDir) {
				if strings.EqualFold(path, dstDir) {
					return filepath.SkipDir
				}
				subdirs = append(subdirs, path)
			}
			return nil
		}
		if !isMovableMusicFile(path) {
			return nil
		}

		rel, relErr := filepath.Rel(srcDir, path)
		if relErr != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return nil
		}

		target := filepath.Join(dstDir, rel)
		if _, statErr := os.Stat(target); statErr == nil {
			return nil
		}
		if mkErr := os.MkdirAll(filepath.Dir(target), 0o755); mkErr != nil {
			logger.Warn("app", "migrateDownloadFolder mkdir %q failed: %v", filepath.Dir(target), mkErr)
			return nil
		}
		if moveErr := moveFileSafe(path, target); moveErr != nil {
			logger.Warn("app", "migrateDownloadFolder move %q -> %q failed: %v", path, target, moveErr)
		}
		return nil
	})

	// Remove empty subdirectories deepest-first; keep srcDir intact if non-music files remain.
	for i := len(subdirs) - 1; i >= 0; i-- {
		_ = os.Remove(subdirs[i])
	}
}

func isPathWithinDir(target, baseDir string) bool {
	t := filepath.Clean(target)
	b := filepath.Clean(baseDir)
	if strings.EqualFold(t, b) {
		return true
	}
	rel, err := filepath.Rel(b, t)
	if err != nil {
		return false
	}
	if rel == "." {
		return true
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func isMovableMusicFile(path string) bool {
	if isAudioExtension(path) {
		return true
	}
	switch strings.ToLower(filepath.Ext(path)) {
	case ".jpg", ".jpeg", ".png", ".webp", ".lrc":
		return true
	default:
		return false
	}
}

func moveFileSafe(src, dst string) error {
	if err := os.Rename(src, dst); err == nil {
		return nil
	}

	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()

	tmp, err := os.CreateTemp(filepath.Dir(dst), ".posluchac-move-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanupTmp := true
	defer func() {
		if cleanupTmp {
			_ = os.Remove(tmpName)
		}
	}()

	if _, err := io.Copy(tmp, in); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	_ = in.Close()

	if err := os.Rename(tmpName, dst); err != nil {
		return err
	}
	cleanupTmp = false
	return os.Remove(src)
}
