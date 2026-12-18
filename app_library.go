package main

import (
	"encoding/base64"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/user/torrent-player/internal/audio"
	"github.com/user/torrent-player/internal/library"
	"github.com/user/torrent-player/internal/metadata"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// ─── Library ─────────────────────────────────────────────────────────────────

// GetLibrary returns all tracks in the library.
func (a *App) GetLibrary() ([]library.Track, error) {
	if a.library == nil {
		return nil, fmt.Errorf("library not initialized")
	}
	return a.library.GetAllTracks()
}

// SearchLibrary searches the local library.
func (a *App) SearchLibrary(query string) ([]library.Track, error) {
	if a.library == nil {
		return nil, fmt.Errorf("library not initialized")
	}
	return a.library.SearchTracks(query)
}

// GetFavourites returns all favourite tracks.
func (a *App) GetFavourites() ([]library.Track, error) {
	if a.library == nil {
		return nil, fmt.Errorf("library not initialized")
	}
	return a.library.GetFavourites()
}

// ToggleFavourite flips the favourite flag for a track.
func (a *App) ToggleFavourite(trackID int64) error {
	if a.library == nil {
		return fmt.Errorf("library not initialized")
	}
	return a.library.ToggleFavourite(trackID)
}

// GetTrack returns a single library track by ID.
func (a *App) GetTrack(trackID int64) (*library.Track, error) {
	if a.library == nil {
		return nil, fmt.Errorf("library not initialized")
	}
	return a.library.GetTrack(trackID)
}

// DeleteLibraryTrack removes a track from the library DB, deletes its audio file from disk,
// and unselects/cancels it from any active torrents.
func (a *App) DeleteLibraryTrack(trackID int64, deleteFile bool) error {
	if a.library == nil {
		return fmt.Errorf("library not initialized")
	}

	track, err := a.library.GetTrack(trackID)
	if err != nil || track == nil {
		return fmt.Errorf("track not found")
	}

	// 1. If currently playing this track, stop playback so file handle is released
	if a.player != nil {
		status := a.player.Status()
		if status.Track != nil && (status.Track.FilePath == track.FilePath || status.Track.FileName == track.FileName) {
			a.player.Stop()
		}
	}

	// 2. Remove from active torrents, cache, and exported tracking
	if a.engine != nil {
		a.engine.RemoveFileFromAllTorrents(track.FilePath, track.FileName)
	}

	// 3. Delete file from disk
	if deleteFile && track.FilePath != "" {
		diskPath := track.FilePath
		if !filepath.IsAbs(diskPath) {
			diskPath = filepath.Join(a.GetDownloadDir(), diskPath)
		}
		_ = os.Remove(diskPath)
	}

	// 4. Remove from database
	return a.library.DeleteTrack(trackID)
}

// ScanLibrary scans downloadDir for all audio files (from completed torrents or manually placed
// by the user into Music/TorrentPlayer) and automatically registers them with ID3 tags into the library.
// It also cleans up any tracks whose files were deleted from disk and backfills duration and cover art.
func (a *App) ScanLibrary() (int, error) {
	if a.library == nil {
		return 0, fmt.Errorf("library not initialized")
	}

	a.scanMu.Lock()
	defer a.scanMu.Unlock()

	// 1. Remove deleted files from the database and backfill missing durations/covers
	existing, err := a.library.GetAllTracks()
	existingByPath := make(map[string]*library.Track)
	if err == nil {
		for _, t := range existing {
			if t.FilePath != "" {
				if _, statErr := os.Stat(t.FilePath); os.IsNotExist(statErr) {
					_ = a.library.DeleteTrack(t.ID)
					continue
				}

				if !isAudioExtension(t.FilePath) {
					_ = a.library.DeleteTrack(t.ID)
					continue
				}

				// Backfill missing duration using the player decoder
				if t.DurationSec <= 0 {
					if dur := audio.GetFileDuration(t.FilePath); dur > 0 {
						t.DurationSec = dur
						_ = a.library.UpdateTrackDuration(t.ID, dur)
					}
				}

				// Backfill missing cover art
				needCover := t.CoverPath == ""
				if !needCover {
					if _, cErr := os.Stat(t.CoverPath); os.IsNotExist(cErr) {
						needCover = true
					}
				}
				if needCover {
					if cov := findCoverInDir(filepath.Dir(t.FilePath)); cov != "" {
						t.CoverPath = cov
						_ = a.library.UpdateTrackCover(t.ID, cov)
					}
				}

				// Backfill missing album_artist from audio tags
				if t.AlbumArtist == "" {
					if tags, tagErr := metadata.ReadFile(t.FilePath); tagErr == nil && tags != nil && tags.AlbumArtist != "" {
						t.AlbumArtist = tags.AlbumArtist
						_ = a.library.UpdateTrackAlbumArtist(t.ID, tags.AlbumArtist)
					}
				}

				existingByPath[t.FilePath] = &t
			}
		}
	}

	// 2. Scan for new and completed audio files across all registered library folders
	folders, _ := a.library.ListFolders()
	var folderPaths []string
	for _, f := range folders {
		folderPaths = append(folderPaths, f.Path)
	}
	if len(folderPaths) == 0 {
		folderPaths = []string{a.GetDownloadDir()}
	}

	count := 0
	for _, fPath := range folderPaths {
		if _, statErr := os.Stat(fPath); os.IsNotExist(statErr) {
			continue
		}
		_ = filepath.WalkDir(fPath, func(path string, d os.DirEntry, walkErr error) error {
			if walkErr != nil || d.IsDir() {
				return nil
			}

			if !isAudioExtension(path) {
				return nil
			}

			fi, err := d.Info()
			if err != nil || fi.Size() == 0 {
				return nil
			}

			// If track is already indexed, keep existing (and potentially edited) metadata intact
			if _, exists := existingByPath[path]; exists {
				return nil
			}

			// Read ID3 or FLAC metadata
			tags, _ := metadata.ReadFile(path)
			if tags == nil {
				tags = &metadata.Tags{}
			}

			fileName := filepath.Base(path)
			artist, album, title, year := parseSmartAudioInfo(fPath, path, tags)

			var durationSec float64
			if ex, exists := existingByPath[path]; exists && ex.DurationSec > 0 {
				durationSec = ex.DurationSec
			} else {
				durationSec = audio.GetFileDuration(path)
			}

			coverPath := findCoverInDir(filepath.Dir(path))
			if coverPath == "" && tags != nil && len(tags.CoverData) > 0 {
				coverPath, _ = metadata.SaveCover(tags, path)
			}

			track := library.Track{
				InfoHash:    "local",
				FilePath:    path,
				FileName:    fileName,
				Title:       title,
				Artist:      artist,
				AlbumArtist: tags.AlbumArtist,
				Album:       album,
				Year:        year,
				Genre:       tags.Genre,
				SizeByes:    fi.Size(),
				DurationSec: durationSec,
				CoverPath:   coverPath,
			}

			_, addErr := a.library.AddTrack(track)
			if addErr == nil {
				count++
			}
			return nil
		})
	}

	return count, nil
}

// GetLibraryFolders returns all registered music library directories.
func (a *App) GetLibraryFolders() ([]library.Folder, error) {
	if a.library == nil {
		return nil, fmt.Errorf("library not initialized")
	}
	return a.library.ListFolders()
}

// AddLibraryFolder registers a directory for scanning into the music library.
func (a *App) AddLibraryFolder(path string) (*library.Folder, error) {
	if a.library == nil {
		return nil, fmt.Errorf("library not initialized")
	}
	id, err := a.library.AddFolder(path, false)
	if err != nil {
		return nil, err
	}
	go func() {
		_, _ = a.ScanLibrary()
	}()
	return a.library.GetFolder(id)
}

// RemoveLibraryFolder removes a folder from library scanning.
// If removeTracks is true, tracks from this folder are also deleted from the library.
func (a *App) RemoveLibraryFolder(id int64, removeTracks bool) error {
	if a.library == nil {
		return fmt.Errorf("library not initialized")
	}
	folderPath, err := a.library.RemoveFolder(id)
	if err != nil {
		return err
	}
	if removeTracks && folderPath != "" {
		_ = a.library.DeleteTracksInFolder(folderPath)
	}
	return nil
}

// ChooseLibraryFolderDialog opens the system folder selection dialog.
func (a *App) ChooseLibraryFolderDialog(title string) (string, error) {
	dialogTitle := strings.TrimSpace(title)
	if dialogTitle == "" {
		dialogTitle = "Выберите папку с музыкой / Select Music Folder"
	}
	return runtime.OpenDirectoryDialog(a.ctx, runtime.OpenDialogOptions{
		Title: dialogTitle,
	})
}

// ─── Playlists ────────────────────────────────────────────────────────────────

// CreatePlaylist creates a new playlist.
func (a *App) CreatePlaylist(name string) (int64, error) {
	if a.library == nil {
		return 0, fmt.Errorf("library not initialized")
	}
	return a.library.CreatePlaylist(name)
}

// ListPlaylists returns all playlists.
func (a *App) ListPlaylists() ([]library.Playlist, error) {
	if a.library == nil {
		return nil, fmt.Errorf("library not initialized")
	}
	return a.library.ListPlaylists()
}

// GetPlaylistTracks returns tracks in a playlist.
func (a *App) GetPlaylistTracks(playlistID int64) ([]library.Track, error) {
	if a.library == nil {
		return nil, fmt.Errorf("library not initialized")
	}
	return a.library.GetPlaylistTracks(playlistID)
}

// AddToPlaylist adds a track to a playlist.
func (a *App) AddToPlaylist(playlistID, trackID int64, position int) error {
	if a.library == nil {
		return fmt.Errorf("library not initialized")
	}
	return a.library.AddToPlaylist(playlistID, trackID, position)
}

// DeletePlaylist removes a playlist.
func (a *App) DeletePlaylist(playlistID int64) error {
	if a.library == nil {
		return fmt.Errorf("library not initialized")
	}
	return a.library.DeletePlaylist(playlistID)
}

// RemoveFromPlaylist removes a track from a playlist.
func (a *App) RemoveFromPlaylist(playlistID, trackID int64) error {
	if a.library == nil {
		return fmt.Errorf("library not initialized")
	}
	return a.library.RemoveFromPlaylist(playlistID, trackID)
}

// GetPlaylistsForTrack returns IDs of all playlists containing this track.
func (a *App) GetPlaylistsForTrack(trackID int64) ([]int64, error) {
	if a.library == nil {
		return nil, fmt.Errorf("library not initialized")
	}
	return a.library.GetPlaylistsForTrack(trackID)
}

// ExportPlaylist prompts the user to save the playlist to an .m3u8 file and writes it.
func (a *App) ExportPlaylist(playlistID int64) (string, error) {
	if a.library == nil {
		return "", fmt.Errorf("library not initialized")
	}
	p, err := a.library.GetPlaylist(playlistID)
	if err != nil {
		return "", fmt.Errorf("playlist not found: %w", err)
	}

	defaultName := strings.TrimSpace(p.Name)
	if defaultName == "" {
		defaultName = "playlist"
	}
	reg := regexp.MustCompile(`[\\/:*?"<>|]`)
	defaultName = reg.ReplaceAllString(defaultName, "_") + ".m3u8"

	filePath, err := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{
		Title:           "Экспорт плейлиста / Export Playlist",
		DefaultFilename: defaultName,
		Filters: []runtime.FileFilter{
			{DisplayName: "M3U8 Playlist (*.m3u8)", Pattern: "*.m3u8"},
			{DisplayName: "M3U Playlist (*.m3u)", Pattern: "*.m3u"},
		},
	})
	if err != nil || filePath == "" {
		return "", err
	}

	content, err := a.library.ExportPlaylistM3U(playlistID)
	if err != nil {
		return "", fmt.Errorf("generate m3u: %w", err)
	}

	if err := os.WriteFile(filePath, []byte(content), 0o644); err != nil {
		return "", fmt.Errorf("write file: %w", err)
	}

	return filePath, nil
}

// ImportPlaylist prompts the user to pick an .m3u / .m3u8 file and imports it into a new playlist.
func (a *App) ImportPlaylist() (*library.Playlist, error) {
	if a.library == nil {
		return nil, fmt.Errorf("library not initialized")
	}
	filePath, err := runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{
		Title: "Импорт плейлиста / Import Playlist",
		Filters: []runtime.FileFilter{
			{DisplayName: "Плейлисты (*.m3u, *.m3u8)", Pattern: "*.m3u;*.m3u8"},
		},
	})
	if err != nil || filePath == "" {
		return nil, err
	}

	data, err := os.ReadFile(filePath)
	if err != nil {
		return nil, fmt.Errorf("read playlist file: %w", err)
	}

	baseName := strings.TrimSuffix(filepath.Base(filePath), filepath.Ext(filePath))
	if baseName == "" {
		baseName = "Imported Playlist"
	}

	playlistID, err := a.library.CreatePlaylist(baseName)
	if err != nil {
		return nil, fmt.Errorf("create playlist: %w", err)
	}

	lines := strings.Split(string(data), "\n")
	var lastExtInfTitle string
	var lastExtInfArtist string
	position := 1
	dir := filepath.Dir(filePath)

	for _, rawLine := range lines {
		line := strings.TrimSpace(rawLine)
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "#EXTINF:") {
			infoPart := strings.TrimPrefix(line, "#EXTINF:")
			commaIdx := strings.Index(infoPart, ",")
			if commaIdx != -1 {
				trackName := strings.TrimSpace(infoPart[commaIdx+1:])
				if dashIdx := strings.Index(trackName, " - "); dashIdx != -1 {
					lastExtInfArtist = strings.TrimSpace(trackName[:dashIdx])
					lastExtInfTitle = strings.TrimSpace(trackName[dashIdx+3:])
				} else {
					lastExtInfArtist = ""
					lastExtInfTitle = trackName
				}
			}
			continue
		}
		if strings.HasPrefix(line, "#") {
			continue
		}

		trackFilePath := line
		if !filepath.IsAbs(trackFilePath) {
			trackFilePath = filepath.Join(dir, trackFilePath)
		}

		var matchedTrack *library.Track

		// 1. Try exact path match in library
		if t, err := a.library.GetTrackByPath(trackFilePath); err == nil && t != nil {
			matchedTrack = t
		}

		// 2. If not in library, check if file exists on disk and import it
		if matchedTrack == nil {
			if fi, statErr := os.Stat(trackFilePath); statErr == nil && !fi.IsDir() {
				if imported, impErr := a.ImportTrackToLibrary("", trackFilePath); impErr == nil {
					matchedTrack = &imported
				}
			}
		}

		// 3. If file not on disk (different computer/path), match by artist/title
		if matchedTrack == nil && (lastExtInfTitle != "" || lastExtInfArtist != "") {
			if t, findErr := a.library.FindTrackByTitleArtist(lastExtInfTitle, lastExtInfArtist); findErr == nil && t != nil {
				matchedTrack = t
			}
		}

		if matchedTrack != nil {
			_ = a.library.AddToPlaylist(playlistID, matchedTrack.ID, position)
			position++
		}

		lastExtInfTitle = ""
		lastExtInfArtist = ""
	}

	return a.library.GetPlaylist(playlistID)
}

// parseSmartAudioInfo extracts artist, album, title and year from metadata tags or from file path and naming heuristics.
func parseSmartAudioInfo(downloadDir, fullPath string, tags *metadata.Tags) (artist, album, title string, year int) {
	if tags != nil {
		artist = strings.TrimSpace(tags.Artist)
		album = strings.TrimSpace(tags.Album)
		title = strings.TrimSpace(tags.Title)
		year = tags.Year
		if tags.AlbumArtist != "" && (artist == "" || strings.Contains(artist, ";") || strings.Contains(artist, ",")) {
			artist = strings.TrimSpace(tags.AlbumArtist)
		}
	}

	fileName := filepath.Base(fullPath)
	base := strings.TrimSuffix(fileName, filepath.Ext(fileName))

	// If artist or title is missing, try parsing from filename (e.g. "01. Artist - Title" or "Artist - Title")
	cleanName := base
	reLead := regexp.MustCompile(`^(\d{1,3}[\.\-\s]+)+`)
	cleanName = strings.TrimSpace(reLead.ReplaceAllString(cleanName, ""))

	if strings.Contains(cleanName, " - ") {
		parts := strings.SplitN(cleanName, " - ", 2)
		pArtist := strings.TrimSpace(parts[0])
		pTitle := strings.TrimSpace(parts[1])
		if artist == "" && pArtist != "" {
			artist = pArtist
		}
		if title == "" && pTitle != "" {
			title = pTitle
		}
	}

	if title == "" {
		if cleanName != "" {
			title = cleanName
		} else {
			title = base
		}
	}

	// If artist or album is missing, deduce from folder hierarchy relative to downloadDir
	if rel, err := filepath.Rel(downloadDir, fullPath); err == nil && !strings.HasPrefix(rel, "..") {
		dirs := strings.Split(filepath.Dir(rel), string(filepath.Separator))
		var validDirs []string
		for _, d := range dirs {
			d = strings.TrimSpace(d)
			if d != "" && d != "." && d != "TorrentPlayer" && d != "Posluchac" {
				validDirs = append(validDirs, d)
			}
		}

		if len(validDirs) > 0 {
			if artist == "" {
				topDir := validDirs[0]
				reClean := regexp.MustCompile(`(?i)\s*(\[.*?\]|\(.*?\)|-\s*коллекция.*|-\s*discography.*)`)
				cleaned := strings.TrimSpace(reClean.ReplaceAllString(topDir, ""))
				if cleaned != "" {
					artist = cleaned
				} else {
					artist = topDir
				}
			}

			if album == "" && len(validDirs) >= 2 {
				lastDir := validDirs[len(validDirs)-1]
				if strings.EqualFold(lastDir, "cd1") || strings.EqualFold(lastDir, "cd2") || strings.EqualFold(lastDir, "single") {
					if len(validDirs) >= 3 {
						lastDir = validDirs[len(validDirs)-2]
					}
				}
				reDate := regexp.MustCompile(`^(\[\d{4}[\.\-]\d{2}[\.\-]\d{2}\]|\d{4}[\.\-]\d{2}[\.\-]\d{2})\s*`)
				if year == 0 {
					reYear := regexp.MustCompile(`\b(19\d\d|20\d\d)\b`)
					if m := reYear.FindString(lastDir); m != "" {
						if y, err := strconv.Atoi(m); err == nil {
							year = y
						}
					}
				}
				cleanedAlbum := strings.TrimSpace(reDate.ReplaceAllString(lastDir, ""))
				if cleanedAlbum != "" {
					album = cleanedAlbum
				}
			}
		}
	}

	// Leave artist empty if unknown so frontend can localize Unknown Artist
	return
}

// GetCover returns base64 Data URL for a cover image file, or empty string.
func (a *App) GetCover(coverPath string) string {
	if coverPath == "" {
		return ""
	}
	data, err := os.ReadFile(coverPath)
	if err != nil || len(data) == 0 {
		return ""
	}
	mime := "image/jpeg"
	ext := strings.ToLower(filepath.Ext(coverPath))
	switch ext {
	case ".png":
		mime = "image/png"
	case ".webp":
		mime = "image/webp"
	}
	return fmt.Sprintf("data:%s;base64,%s", mime, base64.StdEncoding.EncodeToString(data))
}

// findCoverInDir looks for cover.jpg/png/jpeg/folder.jpg in dir or parent dir.
func findCoverInDir(dir string) string {
	if dir == "" || dir == "." {
		return ""
	}

	candidates := []string{
		"cover.jpg", "cover.jpeg", "cover.png", "Cover.png", "cover.webp",
		"folder.jpg", "folder.jpeg", "folder.png",
		"front.jpg", "front.jpeg", "front.png",
		"albumart.jpg", "albumart.png", "albumartsmall.jpg",
		"artwork.jpg", "artwork.png",
		"обложка.jpg", "обложка.png",
	}

	entries, err := os.ReadDir(dir)
	if err == nil {
		lowerMap := make(map[string]string)
		var imageFiles []string
		for _, e := range entries {
			if e.IsDir() {
				continue
			}
			lower := strings.ToLower(e.Name())
			lowerMap[lower] = e.Name()
			ext := filepath.Ext(lower)
			if ext == ".jpg" || ext == ".jpeg" || ext == ".png" || ext == ".webp" {
				imageFiles = append(imageFiles, e.Name())
			}
		}

		// 1. Check exact candidate names
		for _, name := range candidates {
			if origName, ok := lowerMap[name]; ok {
				return filepath.Join(dir, origName)
			}
		}

		// 2. Check if any image name contains "cover", "front", "folder", "album"
		for _, img := range imageFiles {
			low := strings.ToLower(img)
			if strings.Contains(low, "cover") || strings.Contains(low, "front") ||
				strings.Contains(low, "folder") || strings.Contains(low, "обложк") ||
				strings.Contains(low, "album") {
				return filepath.Join(dir, img)
			}
		}

		// 3. Fallback to any image file in the directory
		if len(imageFiles) > 0 {
			return filepath.Join(dir, imageFiles[0])
		}
	}

	// 4. Check parent directory if not root (e.g. discography or CD1 folder)
	parent := filepath.Dir(dir)
	if parent != "" && parent != dir && filepath.Base(parent) != "TorrentPlayer" && filepath.Base(parent) != "Posluchac" && filepath.Base(parent) != "." {
		return findCoverInDir(parent)
	}

	return ""
}

func isAudioExtension(path string) bool {
	ext := strings.ToLower(filepath.Ext(path))
	return ext == ".mp3" || ext == ".flac" || ext == ".ogg" || ext == ".wav"
}
