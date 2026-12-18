package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/user/torrent-player/internal/audio"
	"github.com/user/torrent-player/internal/library"
	"github.com/user/torrent-player/internal/logger"
	"github.com/user/torrent-player/internal/lyrics"
	"github.com/user/torrent-player/internal/metadata"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// ─── Playback ────────────────────────────────────────────────────────────────

// PlayTrack streams or plays a file from torrent cache or local disk.
func (a *App) PlayTrack(infoHash, filePath string) error {
	logger.Debug("player", "PlayTrack: hash=%s path=%q", infoHash, filePath)
	err := a.openAndLoadTrack(infoHash, filePath, false, 0)
	if err != nil {
		logger.Error("player", "PlayTrack failed (%q): %v", filePath, err)
	}
	return err
}

// RestoreTrack loads a previously played track at positionSec in a paused state.
func (a *App) RestoreTrack(infoHash, filePath string, positionSec float64) error {
	return a.openAndLoadTrack(infoHash, filePath, true, positionSec)
}

// PrebufferTrack hints the torrent engine to pre-buffer the beginning of an upcoming track.
// Safe to call when the engine is uninitialized or for local tracks (no-op).
func (a *App) PrebufferTrack(infoHash, filePath string) {
	if a == nil || a.engine == nil || infoHash == "" || infoHash == "local" || filePath == "" {
		return
	}
	a.engine.PrebufferFile(infoHash, filePath)
}

func (a *App) openAndLoadTrack(infoHash, filePath string, paused bool, positionSec float64) error {
	if a.player == nil {
		return fmt.Errorf("audio player not initialized")
	}

	var r io.ReadSeekCloser
	var err error

	// Check if this file already exists locally on disk in downloadDir
	diskPath := filepath.Clean(filePath)
	if !filepath.IsAbs(diskPath) {
		diskPath = filepath.Join(a.GetDownloadDir(), filepath.FromSlash(filePath))
	}

	diskExists := false
	if fi, statErr := os.Stat(diskPath); statErr == nil && !fi.IsDir() && fi.Size() > 0 {
		diskExists = true
		f, openErr := os.Open(diskPath)
		if openErr == nil {
			r = f
		}
	}

	if r == nil {
		if a.engine == nil {
			return fmt.Errorf("torrent engine not initialized")
		}
		r, err = a.engine.OpenFileReader(infoHash, filePath)
		if err != nil {
			return err
		}
	}

	ext := strings.ToLower(filepath.Ext(filePath))
	if !isAudioExtension(filePath) {
		_ = r.Close()
		return fmt.Errorf("формат файла %s не поддерживается (поддерживаются MP3, FLAC, OGG, WAV)", ext)
	}

	coverPath := ""
	var title, artist, album string
	var libTrack *library.Track
	if a.library != nil {
		if t, err := a.library.GetTrackByPath(diskPath); err == nil && t != nil {
			libTrack = t
		} else if t, err := a.library.GetTrackByPath(filePath); err == nil && t != nil {
			libTrack = t
		}
		if libTrack != nil {
			coverPath = libTrack.CoverPath
			title = libTrack.Title
			artist = libTrack.Artist
			album = libTrack.Album
		}
	}

	// Verify cached cover path still exists on disk so the UI never caches a 404 image.
	if coverPath != "" {
		if fi, statErr := os.Stat(coverPath); statErr != nil || fi.IsDir() {
			coverPath = ""
		}
	}

	if coverPath == "" && diskExists {
		coverPath = findCoverInDir(filepath.Dir(diskPath))
	}

	if diskExists && (title == "" || artist == "" || coverPath == "") {
		if tags, err := metadata.ReadFile(diskPath); err == nil && tags != nil {
			if title == "" {
				title = tags.Title
			}
			if artist == "" {
				artist = tags.Artist
			}
			if album == "" {
				album = tags.Album
			}
			if coverPath == "" && len(tags.CoverData) > 0 {
				if saved, saveErr := metadata.SaveCover(tags, diskPath); saveErr == nil && saved != "" {
					coverPath = saved
				}
			}
		}
	}
	if title == "" {
		pArtist, pAlbum, pTitle, _ := parseSmartAudioInfo("", filePath, nil)
		if pTitle != "" {
			title = pTitle
		} else {
			title = strings.TrimSuffix(filepath.Base(filePath), filepath.Ext(filePath))
		}
		if artist == "" && pArtist != "" {
			artist = pArtist
		}
		if album == "" && pAlbum != "" {
			album = pAlbum
		}
	}

	if coverPath != "" && libTrack != nil && libTrack.CoverPath != coverPath && a.library != nil {
		_ = a.library.UpdateTrackCover(libTrack.ID, coverPath)
	}

	track := audio.TrackInfo{
		InfoHash:  infoHash,
		FilePath:  filePath,
		FileName:  filepath.Base(filePath),
		Title:     title,
		Artist:    artist,
		Album:     album,
		CoverPath: coverPath,
	}

	var playErr error
	if paused {
		playErr = a.player.LoadPaused(r, ext, track, positionSec)
	} else {
		playErr = a.player.Play(r, ext, track)
	}
	if playErr == nil {
		if a.engine != nil {
			go a.engine.EnforceCacheLimit(infoHash)
		}
		if !paused {
			go func(dp string, tr audio.TrackInfo) {
				var st audio.Status
				for i := 0; i < 15; i++ {
					time.Sleep(150 * time.Millisecond)
					if a.player == nil {
						return
					}
					st = a.player.Status()
					if st.DurationSec > 0 {
						break
					}
				}
				if st.DurationSec > 0 && a.library != nil {
					_ = a.library.UpdateTrackDurationByPath(dp, st.DurationSec)
				}
				a.updateDiscordActivity(&tr, st.PositionSec, st.DurationSec)
			}(diskPath, track)
		}
	}

	return playErr
}

// Pause toggles pause/resume of playback.
func (a *App) Pause() {
	if a.player == nil {
		return
	}
	a.player.Pause()
	st := a.player.Status()
	if st.State == audio.StatePaused || st.State == audio.StateStopped {
		if a.discord != nil {
			a.discord.ClearActivity()
		}
	} else if st.State == audio.StatePlaying && st.Track != nil {
		a.updateDiscordActivity(st.Track, st.PositionSec, st.DurationSec)
	}
}

// Stop stops playback.
func (a *App) Stop() {
	if a.player != nil {
		a.player.Stop()
	}
	if a.discord != nil {
		a.discord.ClearActivity()
	}
}

// SeekTo seeks to the given position in seconds.
func (a *App) SeekTo(seconds float64) error {
	if a.player == nil {
		return fmt.Errorf("audio player not initialized")
	}
	err := a.player.SeekTo(seconds)
	if err == nil {
		st := a.player.Status()
		if a.discord != nil && st.State == audio.StatePlaying && st.Track != nil {
			go a.updateDiscordActivity(st.Track, seconds, st.DurationSec)
		}
	}
	return err
}

// SetVolume sets volume in [0.0, 1.0] and persists it in app_settings.
func (a *App) SetVolume(v float64) {
	if v < 0 {
		v = 0
	}
	if v > 1 {
		v = 1
	}

	a.volumeMu.Lock()
	a.savedVolume = v
	a.hasSavedVolume = true
	if a.volumeSaveTimer != nil {
		a.volumeSaveTimer.Stop()
	}
	a.volumeSaveTimer = time.AfterFunc(150*time.Millisecond, func() {
		a.volumeMu.Lock()
		vol := a.savedVolume
		a.volumeMu.Unlock()
		a.saveVolumeToDB(vol)
	})
	a.volumeMu.Unlock()

	if a.player != nil {
		a.player.SetVolume(v)
	}
}

// GetSavedVolume returns the persisted volume in [0.0, 1.0], or -1 if not yet saved.
func (a *App) GetSavedVolume() float64 {
	a.volumeMu.Lock()
	defer a.volumeMu.Unlock()
	if !a.hasSavedVolume {
		return -1
	}
	return a.savedVolume
}

func (a *App) saveVolumeToDB(v float64) {
	if a.library == nil {
		return
	}
	sqlDB := a.library.SQLDB()
	if sqlDB == nil {
		return
	}
	_, _ = sqlDB.Exec(
		`INSERT INTO app_settings (key, value) VALUES ('player_volume', ?) ON CONFLICT(key) DO UPDATE SET value = excluded.value`,
		strconv.FormatFloat(v, 'f', 4, 64),
	)
}

// GetStatus returns the current playback status.
func (a *App) GetStatus() audio.Status {
	if a.player == nil {
		a.volumeMu.Lock()
		vol := a.savedVolume
		a.volumeMu.Unlock()
		return audio.Status{State: audio.StateStopped, Volume: vol}
	}
	return a.player.Status()
}

// EmitMediaAction dispatches a media control event to the frontend player store.
func (a *App) EmitMediaAction(action string) {
	if a.ctx != nil {
		runtime.EventsEmit(a.ctx, action)
	}
}

// UpdateTrackMetadata updates virtual metadata in SQLite and optionally writes ID3 tags to disk.
func (a *App) UpdateTrackMetadata(trackID int64, title, artist, album string, year int, genre string, writeToFile bool) (*library.Track, error) {
	if a.library == nil {
		return nil, fmt.Errorf("library not initialized")
	}

	track, err := a.library.GetTrack(trackID)
	if err != nil || track == nil {
		return nil, fmt.Errorf("track not found")
	}

	title = strings.TrimSpace(title)
	artist = strings.TrimSpace(artist)
	album = strings.TrimSpace(album)
	genre = strings.TrimSpace(genre)

	// 1. Update virtual tags in SQLite database
	if err := a.library.UpdateTrackMetadata(trackID, title, artist, album, year, genre); err != nil {
		return nil, fmt.Errorf("update database: %w", err)
	}

	// 2. If requested, write tags directly to the physical audio file on disk
	if writeToFile && track.FilePath != "" {
		if _, statErr := os.Stat(track.FilePath); statErr == nil {
			_ = metadata.WriteFileTags(track.FilePath, title, artist, album, year, genre)
		}
	}

	// 3. If this track is currently playing in the audio player, update player's status & Discord RPC
	if a.player != nil {
		st := a.player.Status()
		if st.Track != nil && (st.Track.FilePath == track.FilePath || st.Track.FileName == track.FileName) {
			st.Track.Title = title
			st.Track.Artist = artist
			st.Track.Album = album
			if a.discord != nil && st.State == audio.StatePlaying {
				go a.updateDiscordActivity(st.Track, st.PositionSec, st.DurationSec)
			}
		}
	}

	return a.library.GetTrack(trackID)
}

// ImportTrackToLibrary reads metadata from a torrent file and saves it to the library.
func (a *App) ImportTrackToLibrary(infoHash, filePath string) (library.Track, error) {
	if a.engine == nil {
		return library.Track{}, fmt.Errorf("torrent engine not initialized")
	}
	if a.library == nil {
		return library.Track{}, fmt.Errorf("library not initialized")
	}
	r, err := a.engine.OpenFileReader(infoHash, filePath)
	if err != nil {
		return library.Track{}, err
	}
	defer r.Close()

	ext := filepath.Ext(filePath)
	tags, err := metadata.ReadReader(r, ext)
	if err != nil {
		tags = &metadata.Tags{}
	}

	name := filepath.Base(filePath)
	artist, album, title, year := parseSmartAudioInfo(a.GetDownloadDir(), filePath, tags)

	track := library.Track{
		InfoHash: infoHash,
		FilePath: filePath,
		FileName: name,
		Title:    title,
		Artist:   artist,
		Album:    album,
		Year:     year,
		Genre:    tags.Genre,
	}

	id, err := a.library.AddTrack(track)
	if err != nil {
		return library.Track{}, err
	}
	track.ID = id
	return track, nil
}

// IsCurrentTrackSaved returns true if the current playing track is already saved in the local library.
func (a *App) IsCurrentTrackSaved() bool {
	if a.player == nil || a.library == nil {
		return false
	}
	st := a.player.Status()
	if st.Track == nil {
		return false
	}
	// If it's explicitly local
	if st.Track.InfoHash == "" || st.Track.InfoHash == "local" {
		return true
	}
	// Check if already in library by infoHash and path
	if a.library.HasTrack(st.Track.InfoHash, st.Track.FilePath) {
		return true
	}
	// Check if exported file exists on disk and is in library
	diskPath := filepath.Join(a.GetDownloadDir(), st.Track.FilePath)
	if t, err := a.library.GetTrackByPath(diskPath); err == nil && t != nil {
		return true
	}
	return false
}

func (a *App) resolveLibraryTrackForStatus(st audio.Status) *library.Track {
	if a.library == nil || st.Track == nil {
		return nil
	}
	diskPath := filepath.Clean(st.Track.FilePath)
	if !filepath.IsAbs(diskPath) {
		diskPath = filepath.Join(a.GetDownloadDir(), filepath.FromSlash(st.Track.FilePath))
	}
	if t, err := a.library.GetTrackByPath(diskPath); err == nil && t != nil {
		return t
	}
	if t, err := a.library.GetTrackByPath(st.Track.FilePath); err == nil && t != nil {
		return t
	}
	return nil
}

// IsCurrentTrackFavourite returns true if the current playing track is in the library and marked as favourite.
func (a *App) IsCurrentTrackFavourite() bool {
	if a.player == nil || a.library == nil {
		return false
	}
	t := a.resolveLibraryTrackForStatus(a.player.Status())
	return t != nil && t.Favourite
}

// ToggleCurrentTrackFavourite toggles the favourite flag for the currently playing track.
// Streamed torrent tracks not yet in the library are saved to the library first.
func (a *App) ToggleCurrentTrackFavourite() (bool, error) {
	if a.player == nil {
		return false, fmt.Errorf("audio player not initialized")
	}
	if a.library == nil {
		return false, fmt.Errorf("library not initialized")
	}
	st := a.player.Status()
	if st.Track == nil {
		return false, fmt.Errorf("no track currently playing")
	}

	if t := a.resolveLibraryTrackForStatus(st); t != nil {
		if err := a.library.ToggleFavourite(t.ID); err != nil {
			return false, err
		}
		return !t.Favourite, nil
	}

	saved, err := a.SaveCurrentStreamedTrack()
	if err != nil {
		return false, err
	}
	t := a.resolveLibraryTrackForStatus(st)
	if t == nil && saved != nil && saved.ID > 0 {
		t, _ = a.library.GetTrack(saved.ID)
	}
	if t == nil && saved != nil && saved.FilePath != "" {
		t, _ = a.library.GetTrackByPath(saved.FilePath)
	}
	if t == nil {
		return false, fmt.Errorf("failed to resolve saved track")
	}
	if t.Favourite {
		return true, nil
	}
	if err := a.library.ToggleFavourite(t.ID); err != nil {
		return false, err
	}
	return true, nil
}

// SaveCurrentStreamedTrack completely downloads the currently streamed torrent track,
// exports it to the music directory, and registers it in the library.
func (a *App) SaveCurrentStreamedTrack() (*library.Track, error) {
	if a.player == nil {
		return nil, fmt.Errorf("audio player not initialized")
	}
	st := a.player.Status()
	if st.Track == nil {
		return nil, fmt.Errorf("no track currently playing")
	}
	if a.library == nil {
		return nil, fmt.Errorf("library not initialized")
	}

	infoHash := st.Track.InfoHash
	filePath := st.Track.FilePath

	// If already a local file
	if infoHash == "" || infoHash == "local" {
		if t, err := a.library.GetTrackByPath(filePath); err == nil && t != nil {
			return t, nil
		}
		// If on disk, import it
		if fi, err := os.Stat(filePath); err == nil && !fi.IsDir() {
			imp, impErr := a.ImportTrackToLibrary("", filePath)
			if impErr == nil {
				return &imp, nil
			}
		}
		return nil, fmt.Errorf("track is already local")
	}

	// Streamed from a torrent: ensure file is downloaded and exported
	if a.engine == nil {
		return nil, fmt.Errorf("torrent engine not initialized")
	}
	dlDir := a.GetDownloadDir()
	exportedPath, err := a.engine.ExportStreamedFile(infoHash, filePath, dlDir, 60*time.Second)
	if err != nil {
		return nil, fmt.Errorf("export track: %w", err)
	}

	// Read metadata from newly exported file
	tags, _ := metadata.ReadFile(exportedPath)
	if tags == nil {
		tags = &metadata.Tags{}
	}

	fileName := filepath.Base(exportedPath)
	artist, album, title, year := parseSmartAudioInfo(dlDir, exportedPath, tags)

	var durationSec float64
	if st.DurationSec > 0 {
		durationSec = st.DurationSec
	} else {
		durationSec = audio.GetFileDuration(exportedPath)
	}

	var sizeBytes int64
	if fi, statErr := os.Stat(exportedPath); statErr == nil {
		sizeBytes = fi.Size()
	}

	coverPath := findCoverInDir(filepath.Dir(exportedPath))
	if coverPath == "" && tags != nil && len(tags.CoverData) > 0 {
		coverPath, _ = metadata.SaveCover(tags, exportedPath)
	}
	if coverPath == "" && st.Track.CoverPath != "" {
		coverPath = st.Track.CoverPath
	}

	track := library.Track{
		InfoHash:    "local",
		FilePath:    exportedPath,
		FileName:    fileName,
		Title:       title,
		Artist:      artist,
		Album:       album,
		Year:        year,
		Genre:       tags.Genre,
		DurationSec: durationSec,
		SizeByes:    sizeBytes,
		CoverPath:   coverPath,
	}

	trackID, err := a.library.AddTrack(track)
	if err != nil {
		return nil, fmt.Errorf("add track to library: %w", err)
	}
	track.ID = trackID

	return &track, nil
}

// ─── Lyrics (LRC) ────────────────────────────────────────────────────────────

// GetLyrics searches for synchronized or plain lyrics from local files or LRCLIB.
// Set force=true to bypass the in-memory cache and retry the API (e.g. after a transient error).
func (a *App) GetLyrics(artist, title, album string, durationSec float64, filePath string, force bool) (*lyrics.Result, error) {
	if a.lyrics == nil {
		a.lyrics = lyrics.NewClient()
	}
	// Enough headroom for 3 attempts × (8 s timeout + 800 ms delay)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	return a.lyrics.GetLyrics(ctx, artist, title, album, durationSec, filePath, force)
}
