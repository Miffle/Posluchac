// Package library manages the local music library: tracks, playlists,
// favourites, and download history, all stored in SQLite.
package library

import (
	"database/sql"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

// Track represents a single audio track in the library.
type Track struct {
	ID          int64     `json:"id"`
	InfoHash    string    `json:"infoHash"`
	FilePath    string    `json:"filePath"`
	FileName    string    `json:"fileName"`
	Title       string    `json:"title"`
	Artist      string    `json:"artist"`
	AlbumArtist string    `json:"albumArtist,omitempty"`
	Album       string    `json:"album"`
	Year        int       `json:"year"`
	Genre       string    `json:"genre"`
	DurationSec float64   `json:"durationSec"`
	SizeByes    int64     `json:"sizeBytes"`
	CoverPath   string    `json:"coverPath,omitempty"`
	Favourite   bool      `json:"favourite"`
	AddedAt     time.Time `json:"addedAt"`
}

// Playlist is an ordered collection of tracks.
type Playlist struct {
	ID        int64     `json:"id"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"createdAt"`
	Tracks    []Track   `json:"tracks,omitempty"`
}

// Folder represents a registered directory indexed by the library.
type Folder struct {
	ID        int64     `json:"id"`
	Path      string    `json:"path"`
	IsDefault bool      `json:"isDefault"`
	AddedAt   time.Time `json:"addedAt"`
}

// DB wraps a SQLite database for library operations.
type DB struct {
	db *sql.DB
}

// SQLDB returns the underlying *sql.DB connection.
func (l *DB) SQLDB() *sql.DB {
	return l.db
}

// Open opens (or creates) the library database at the given path.
func Open(path string) (*DB, error) {
	dsn := path
	if path != ":memory:" && !strings.Contains(path, "?") {
		dsn = path + "?_pragma=busy_timeout(10000)&_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)"
	}
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open library db: %w", err)
	}
	l := &DB{db: db}
	if err := l.migrate(); err != nil {
		return nil, err
	}
	return l, nil
}

// migrate applies the schema if it doesn't exist yet.
func (l *DB) migrate() error {
	schema := `
	CREATE TABLE IF NOT EXISTS tracks (
		id          INTEGER PRIMARY KEY AUTOINCREMENT,
		info_hash   TEXT NOT NULL,
		file_path   TEXT NOT NULL UNIQUE,
		file_name   TEXT NOT NULL,
		title        TEXT DEFAULT '',
		artist       TEXT DEFAULT '',
		album_artist TEXT DEFAULT '',
		album        TEXT DEFAULT '',
		year        INTEGER DEFAULT 0,
		genre       TEXT DEFAULT '',
		duration_sec REAL DEFAULT 0,
		size_bytes  INTEGER DEFAULT 0,
		cover_path  TEXT DEFAULT '',
		favourite   INTEGER DEFAULT 0,
		added_at    DATETIME DEFAULT CURRENT_TIMESTAMP
	);

	CREATE TABLE IF NOT EXISTS playlists (
		id         INTEGER PRIMARY KEY AUTOINCREMENT,
		name       TEXT NOT NULL,
		created_at DATETIME DEFAULT CURRENT_TIMESTAMP
	);

	CREATE TABLE IF NOT EXISTS playlist_tracks (
		playlist_id INTEGER NOT NULL REFERENCES playlists(id) ON DELETE CASCADE,
		track_id    INTEGER NOT NULL REFERENCES tracks(id) ON DELETE CASCADE,
		position    INTEGER NOT NULL,
		PRIMARY KEY (playlist_id, track_id)
	);

	CREATE TABLE IF NOT EXISTS library_folders (
		id         INTEGER PRIMARY KEY AUTOINCREMENT,
		path       TEXT NOT NULL UNIQUE,
		is_default INTEGER DEFAULT 0,
		added_at   DATETIME DEFAULT CURRENT_TIMESTAMP
	);

	CREATE TABLE IF NOT EXISTS app_settings (
		key   TEXT PRIMARY KEY,
		value TEXT DEFAULT ''
	);

	CREATE INDEX IF NOT EXISTS idx_tracks_info_hash ON tracks(info_hash);
	CREATE INDEX IF NOT EXISTS idx_tracks_artist    ON tracks(artist);
	`
	if _, err := l.db.Exec(schema); err != nil {
		return err
	}
	return l.ensureAlbumArtistColumn()
}

func (l *DB) ensureAlbumArtistColumn() error {
	rows, err := l.db.Query(`PRAGMA table_info(tracks)`)
	if err != nil {
		return err
	}
	defer rows.Close()

	for rows.Next() {
		var cid int
		var name, ctype string
		var notnull, pk int
		var dflt sql.NullString
		if err := rows.Scan(&cid, &name, &ctype, &notnull, &dflt, &pk); err != nil {
			return err
		}
		if name == "album_artist" {
			return nil
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	_, err = l.db.Exec(`ALTER TABLE tracks ADD COLUMN album_artist TEXT DEFAULT ''`)
	return err
}

// AddTrack inserts or replaces a track in the library.
func (l *DB) AddTrack(t Track) (int64, error) {
	res, err := l.db.Exec(`
		INSERT INTO tracks
			(info_hash, file_path, file_name, title, artist, album_artist, album, year, genre,
			 duration_sec, size_bytes, cover_path, favourite)
		VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?)
		ON CONFLICT(file_path) DO UPDATE SET
			title=excluded.title, artist=excluded.artist,
			album_artist=CASE WHEN excluded.album_artist != '' THEN excluded.album_artist ELSE tracks.album_artist END,
			album=excluded.album,
			year=excluded.year, genre=excluded.genre,
			duration_sec=CASE WHEN excluded.duration_sec > 0 THEN excluded.duration_sec ELSE tracks.duration_sec END,
			cover_path=CASE WHEN excluded.cover_path != '' THEN excluded.cover_path ELSE tracks.cover_path END`,
		t.InfoHash, t.FilePath, t.FileName, t.Title, t.Artist, t.AlbumArtist, t.Album,
		t.Year, t.Genre, t.DurationSec, t.SizeByes, t.CoverPath, t.Favourite,
	)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// GetAllTracks returns all tracks sorted by artist + album + title.
func (l *DB) GetAllTracks() ([]Track, error) {
	rows, err := l.db.Query(`
		SELECT id, info_hash, file_path, file_name, title, artist, album_artist, album,
		       year, genre, duration_sec, size_bytes, cover_path, favourite, added_at
		FROM tracks ORDER BY artist, album, title`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanTracks(rows)
}

// SearchTracks returns tracks matching query in title, artist, album, or file name.
// Fully supports case-insensitive Unicode (Cyrillic, Latin, etc.) and multi-word queries.
func (l *DB) SearchTracks(query string) ([]Track, error) {
	query = strings.TrimSpace(strings.ToLower(query))
	if query == "" {
		return l.GetAllTracks()
	}

	all, err := l.GetAllTracks()
	if err != nil {
		return nil, err
	}

	words := strings.Fields(query)
	var matches []Track
	for _, t := range all {
		tTitle := strings.ToLower(t.Title)
		tArtist := strings.ToLower(t.Artist)
		tAlbum := strings.ToLower(t.Album)
		tFile := strings.ToLower(t.FileName)

		allWordsMatch := true
		for _, w := range words {
			if !strings.Contains(tTitle, w) &&
				!strings.Contains(tArtist, w) &&
				!strings.Contains(tAlbum, w) &&
				!strings.Contains(tFile, w) {
				allWordsMatch = false
				break
			}
		}
		if allWordsMatch {
			matches = append(matches, t)
		}
	}
	return matches, nil
}

// GetFavourites returns all favourite tracks.
func (l *DB) GetFavourites() ([]Track, error) {
	rows, err := l.db.Query(`
		SELECT id, info_hash, file_path, file_name, title, artist, album_artist, album,
		       year, genre, duration_sec, size_bytes, cover_path, favourite, added_at
		FROM tracks WHERE favourite = 1 ORDER BY artist, title`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanTracks(rows)
}

// ToggleFavourite flips the favourite flag for the given track.
func (l *DB) ToggleFavourite(trackID int64) error {
	_, err := l.db.Exec(`UPDATE tracks SET favourite = NOT favourite WHERE id = ?`, trackID)
	return err
}

// DeleteTrack removes a track from the library and any playlists.
func (l *DB) DeleteTrack(trackID int64) error {
	_, _ = l.db.Exec(`DELETE FROM playlist_tracks WHERE track_id = ?`, trackID)
	_, err := l.db.Exec(`DELETE FROM tracks WHERE id = ?`, trackID)
	return err
}

// GetTrack returns a track by its ID.
func (l *DB) GetTrack(trackID int64) (*Track, error) {
	row := l.db.QueryRow(`
		SELECT id, info_hash, file_path, file_name, title, artist, album_artist, album,
		       year, genre, duration_sec, size_bytes, cover_path, favourite, added_at
		FROM tracks WHERE id = ?`, trackID)
	t := &Track{}
	err := row.Scan(&t.ID, &t.InfoHash, &t.FilePath, &t.FileName, &t.Title, &t.Artist, &t.AlbumArtist, &t.Album,
		&t.Year, &t.Genre, &t.DurationSec, &t.SizeByes, &t.CoverPath, &t.Favourite, &t.AddedAt)
	if err != nil {
		return nil, err
	}
	return t, nil
}

// GetTrackByPath returns a track by its file path (exact match first, then case-insensitive fallback).
func (l *DB) GetTrackByPath(filePath string) (*Track, error) {
	cleaned := filepath.Clean(strings.TrimSpace(filePath))
	const query = `
		SELECT id, info_hash, file_path, file_name, title, artist, album_artist, album,
		       year, genre, duration_sec, size_bytes, cover_path, favourite, added_at
		FROM tracks WHERE `
	row := l.db.QueryRow(query+`file_path = ?`, cleaned)
	t := &Track{}
	err := row.Scan(&t.ID, &t.InfoHash, &t.FilePath, &t.FileName, &t.Title, &t.Artist, &t.AlbumArtist, &t.Album,
		&t.Year, &t.Genre, &t.DurationSec, &t.SizeByes, &t.CoverPath, &t.Favourite, &t.AddedAt)
	if err == sql.ErrNoRows {
		row = l.db.QueryRow(query+`LOWER(file_path) = LOWER(?) LIMIT 1`, cleaned)
		err = row.Scan(&t.ID, &t.InfoHash, &t.FilePath, &t.FileName, &t.Title, &t.Artist, &t.AlbumArtist, &t.Album,
			&t.Year, &t.Genre, &t.DurationSec, &t.SizeByes, &t.CoverPath, &t.Favourite, &t.AddedAt)
	}
	if err != nil {
		return nil, err
	}
	return t, nil
}

// HasTrack checks whether a track with given filePath or infoHash+fileName already exists in the library.
func (l *DB) HasTrack(infoHash, filePath string) bool {
	if filePath == "" && infoHash == "" {
		return false
	}
	base := filepath.Base(filePath)
	var count int
	_ = l.db.QueryRow(`
		SELECT COUNT(1) FROM tracks
		WHERE file_path = ? OR file_path LIKE ? OR (info_hash != '' AND info_hash = ? AND (file_name = ? OR file_path = ?))`,
		filePath, "%"+base, infoHash, base, filePath).Scan(&count)
	return count > 0
}

// FindTrackByFileName returns a track matching the given filename.
func (l *DB) FindTrackByFileName(fileName string) (*Track, error) {
	row := l.db.QueryRow(`
		SELECT id, info_hash, file_path, file_name, title, artist, album_artist, album,
		       year, genre, duration_sec, size_bytes, cover_path, favourite, added_at
		FROM tracks WHERE file_name = ? LIMIT 1`, fileName)
	t := &Track{}
	err := row.Scan(&t.ID, &t.InfoHash, &t.FilePath, &t.FileName, &t.Title, &t.Artist, &t.AlbumArtist, &t.Album,
		&t.Year, &t.Genre, &t.DurationSec, &t.SizeByes, &t.CoverPath, &t.Favourite, &t.AddedAt)
	if err != nil {
		return nil, err
	}
	return t, nil
}

// UpdateTrackDuration updates duration_sec for a track.
func (l *DB) UpdateTrackDuration(id int64, durationSec float64) error {
	_, err := l.db.Exec(`UPDATE tracks SET duration_sec = ? WHERE id = ?`, durationSec, id)
	return err
}

// UpdateTrackDurationByPath updates duration_sec for a track by file path.
func (l *DB) UpdateTrackDurationByPath(filePath string, durationSec float64) error {
	_, err := l.db.Exec(`UPDATE tracks SET duration_sec = ? WHERE file_path = ?`, durationSec, filePath)
	return err
}

// UpdateTrackCover updates cover_path for a track.
func (l *DB) UpdateTrackCover(id int64, coverPath string) error {
	_, err := l.db.Exec(`UPDATE tracks SET cover_path = ? WHERE id = ?`, coverPath, id)
	return err
}

// UpdateTrackAlbumArtist updates album_artist for a track.
func (l *DB) UpdateTrackAlbumArtist(id int64, albumArtist string) error {
	_, err := l.db.Exec(`UPDATE tracks SET album_artist = ? WHERE id = ?`, albumArtist, id)
	return err
}

// UpdateTrackMetadata updates title, artist, album, year, and genre in the tracks table.
func (l *DB) UpdateTrackMetadata(id int64, title, artist, album string, year int, genre string) error {
	_, err := l.db.Exec(`
		UPDATE tracks
		SET title = ?, artist = ?, album = ?, year = ?, genre = ?
		WHERE id = ?`,
		title, artist, album, year, genre, id)
	return err
}

// CreatePlaylist creates a new empty playlist.
func (l *DB) CreatePlaylist(name string) (int64, error) {
	res, err := l.db.Exec(`INSERT INTO playlists (name) VALUES (?)`, name)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// AddToPlaylist appends a track to a playlist at the given position. If position <= 0, it places it at the end.
func (l *DB) AddToPlaylist(playlistID, trackID int64, position int) error {
	var count int
	_ = l.db.QueryRow(`SELECT COUNT(*) FROM playlist_tracks WHERE playlist_id = ? AND track_id = ?`, playlistID, trackID).Scan(&count)
	if count > 0 {
		return nil
	}

	if position <= 0 {
		row := l.db.QueryRow(`SELECT COALESCE(MAX(position), 0) + 1 FROM playlist_tracks WHERE playlist_id = ?`, playlistID)
		_ = row.Scan(&position)
	}
	_, err := l.db.Exec(`
		INSERT OR IGNORE INTO playlist_tracks (playlist_id, track_id, position)
		VALUES (?, ?, ?)`, playlistID, trackID, position)
	return err
}

// RemoveFromPlaylist removes a track from a playlist.
func (l *DB) RemoveFromPlaylist(playlistID, trackID int64) error {
	_, err := l.db.Exec(`DELETE FROM playlist_tracks WHERE playlist_id = ? AND track_id = ?`, playlistID, trackID)
	return err
}

// GetPlaylistsForTrack returns IDs of all playlists containing the track.
func (l *DB) GetPlaylistsForTrack(trackID int64) ([]int64, error) {
	rows, err := l.db.Query(`SELECT playlist_id FROM playlist_tracks WHERE track_id = ?`, trackID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// GetPlaylistTracks returns all tracks in a playlist ordered by position.
func (l *DB) GetPlaylistTracks(playlistID int64) ([]Track, error) {
	rows, err := l.db.Query(`
		SELECT t.id, t.info_hash, t.file_path, t.file_name, t.title, t.artist, t.album_artist, t.album,
		       t.year, t.genre, t.duration_sec, t.size_bytes, t.cover_path, t.favourite, t.added_at
		FROM tracks t
		JOIN playlist_tracks pt ON pt.track_id = t.id
		WHERE pt.playlist_id = ?
		ORDER BY pt.position`, playlistID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanTracks(rows)
}

// ListPlaylists returns all playlists (without tracks populated).
func (l *DB) ListPlaylists() ([]Playlist, error) {
	rows, err := l.db.Query(`SELECT id, name, created_at FROM playlists ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var playlists []Playlist
	for rows.Next() {
		var p Playlist
		if err := rows.Scan(&p.ID, &p.Name, &p.CreatedAt); err != nil {
			return nil, err
		}
		playlists = append(playlists, p)
	}
	return playlists, nil
}

// DeletePlaylist removes a playlist and all its track associations.
func (l *DB) DeletePlaylist(playlistID int64) error {
	_, err := l.db.Exec(`DELETE FROM playlists WHERE id = ?`, playlistID)
	return err
}

// GetPlaylist returns a playlist with its tracks.
func (l *DB) GetPlaylist(playlistID int64) (*Playlist, error) {
	row := l.db.QueryRow(`SELECT id, name, created_at FROM playlists WHERE id = ?`, playlistID)
	var p Playlist
	if err := row.Scan(&p.ID, &p.Name, &p.CreatedAt); err != nil {
		return nil, err
	}
	tracks, err := l.GetPlaylistTracks(playlistID)
	if err == nil {
		p.Tracks = tracks
	}
	return &p, nil
}

// ExportPlaylistM3U formats the playlist as Extended M3U text (UTF-8).
func (l *DB) ExportPlaylistM3U(playlistID int64) (string, error) {
	tracks, err := l.GetPlaylistTracks(playlistID)
	if err != nil {
		return "", err
	}
	var sb strings.Builder
	sb.WriteString("#EXTM3U\n")
	for _, t := range tracks {
		duration := int(t.DurationSec)
		if duration <= 0 {
			duration = -1
		}
		displayName := t.Title
		if displayName == "" {
			displayName = t.FileName
		}
		if t.Artist != "" {
			displayName = fmt.Sprintf("%s - %s", t.Artist, displayName)
		}
		sb.WriteString(fmt.Sprintf("#EXTINF:%d,%s\n", duration, displayName))
		sb.WriteString(t.FilePath + "\n")
	}
	return sb.String(), nil
}

// FindTrackByTitleArtist searches for a track by artist and title in the local library.
func (l *DB) FindTrackByTitleArtist(title, artist string) (*Track, error) {
	title = strings.TrimSpace(title)
	artist = strings.TrimSpace(artist)
	if title == "" && artist == "" {
		return nil, sql.ErrNoRows
	}

	var row *sql.Row
	if title != "" && artist != "" {
		row = l.db.QueryRow(`
			SELECT id, info_hash, file_path, file_name, title, artist, album_artist, album,
			       year, genre, duration_sec, size_bytes, cover_path, favourite, added_at
			FROM tracks
			WHERE LOWER(title) = LOWER(?) AND LOWER(artist) = LOWER(?)
			LIMIT 1`, title, artist)
	} else if title != "" {
		row = l.db.QueryRow(`
			SELECT id, info_hash, file_path, file_name, title, artist, album_artist, album,
			       year, genre, duration_sec, size_bytes, cover_path, favourite, added_at
			FROM tracks
			WHERE LOWER(title) = LOWER(?) OR LOWER(file_name) LIKE LOWER(?)
			LIMIT 1`, title, "%"+title+"%")
	}
	if row == nil {
		return nil, sql.ErrNoRows
	}
	t := &Track{}
	err := row.Scan(&t.ID, &t.InfoHash, &t.FilePath, &t.FileName, &t.Title, &t.Artist, &t.AlbumArtist, &t.Album,
		&t.Year, &t.Genre, &t.DurationSec, &t.SizeByes, &t.CoverPath, &t.Favourite, &t.AddedAt)
	if err != nil {
		return nil, err
	}
	return t, nil
}

// SetDefaultFolder marks path as the sole default library folder (adding it if missing).
// Previous default folders remain registered as non-default library folders so existing music stays indexed.
func (l *DB) SetDefaultFolder(path string) error {
	path = filepath.Clean(strings.TrimSpace(path))
	if path == "" || path == "." {
		return fmt.Errorf("empty folder path")
	}
	tx, err := l.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if _, err := tx.Exec(`UPDATE library_folders SET is_default = 0 WHERE is_default != 0`); err != nil {
		return err
	}

	var existingID int64
	err = tx.QueryRow(`SELECT id FROM library_folders WHERE LOWER(path) = LOWER(?) LIMIT 1`, path).Scan(&existingID)
	if err == nil {
		if _, err := tx.Exec(`UPDATE library_folders SET path = ?, is_default = 1 WHERE id = ?`, path, existingID); err != nil {
			return err
		}
	} else if err == sql.ErrNoRows {
		if _, err := tx.Exec(`INSERT INTO library_folders (path, is_default) VALUES (?, 1)`, path); err != nil {
			return err
		}
	} else {
		return err
	}
	return tx.Commit()
}

// AddFolder adds a new library folder to scan.
// If isDefault is true, it guarantees that only this folder remains marked as default.
func (l *DB) AddFolder(path string, isDefault bool) (int64, error) {
	path = filepath.Clean(strings.TrimSpace(path))
	if path == "" || path == "." {
		return 0, fmt.Errorf("empty folder path")
	}
	if isDefault {
		if err := l.SetDefaultFolder(path); err != nil {
			return 0, err
		}
		var id int64
		if err := l.db.QueryRow(`SELECT id FROM library_folders WHERE LOWER(path) = LOWER(?) LIMIT 1`, path).Scan(&id); err != nil {
			return 0, err
		}
		return id, nil
	}

	var existingID int64
	err := l.db.QueryRow(`SELECT id FROM library_folders WHERE LOWER(path) = LOWER(?) LIMIT 1`, path).Scan(&existingID)
	if err == nil {
		return existingID, nil
	}
	if err != sql.ErrNoRows {
		return 0, err
	}

	res, err := l.db.Exec(`INSERT INTO library_folders (path, is_default) VALUES (?, 0)`, path)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// RemoveFolder removes a library folder by ID.
func (l *DB) RemoveFolder(id int64) (string, error) {
	var folderPath string
	var isDefault int
	err := l.db.QueryRow(`SELECT path, is_default FROM library_folders WHERE id = ?`, id).Scan(&folderPath, &isDefault)
	if err != nil {
		return "", err
	}
	if isDefault == 1 {
		return "", fmt.Errorf("cannot remove default library folder")
	}
	_, err = l.db.Exec(`DELETE FROM library_folders WHERE id = ?`, id)
	return folderPath, err
}

// GetFolder returns a library folder by ID.
func (l *DB) GetFolder(id int64) (*Folder, error) {
	var f Folder
	var isDef int
	err := l.db.QueryRow(`SELECT id, path, is_default, added_at FROM library_folders WHERE id = ?`, id).Scan(&f.ID, &f.Path, &isDef, &f.AddedAt)
	if err != nil {
		return nil, err
	}
	f.IsDefault = (isDef == 1)
	return &f, nil
}

// ListFolders returns all registered library folders.
func (l *DB) ListFolders() ([]Folder, error) {
	rows, err := l.db.Query(`SELECT id, path, is_default, added_at FROM library_folders ORDER BY is_default DESC, added_at ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var folders []Folder
	for rows.Next() {
		var f Folder
		var isDef int
		if err := rows.Scan(&f.ID, &f.Path, &isDef, &f.AddedAt); err != nil {
			return nil, err
		}
		f.IsDefault = (isDef == 1)
		folders = append(folders, f)
	}
	return folders, nil
}

// DeleteTracksInFolder removes all tracks belonging to a folder path from the library database.
func (l *DB) DeleteTracksInFolder(folderPath string) error {
	folderPath = filepath.Clean(folderPath)
	sep := string(filepath.Separator)
	prefix := folderPath
	if !strings.HasSuffix(prefix, sep) {
		prefix += sep
	}
	_, _ = l.db.Exec(`
		DELETE FROM playlist_tracks WHERE track_id IN (
			SELECT id FROM tracks WHERE file_path LIKE ? || '%'
		)
	`, prefix)
	_, err := l.db.Exec(`DELETE FROM tracks WHERE file_path LIKE ? || '%'`, prefix)
	return err
}

// MoveTracksDirectory rewrites stored file_path and cover_path prefixes from oldDir to newDir
// inside a single transaction when migrating downloaded music between folders.
func (l *DB) MoveTracksDirectory(oldDir, newDir string) error {
	oldClean := filepath.Clean(strings.TrimSpace(oldDir))
	newClean := filepath.Clean(strings.TrimSpace(newDir))
	if oldClean == "" || newClean == "" || strings.EqualFold(oldClean, newClean) {
		return nil
	}

	tx, err := l.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	rows, err := tx.Query(`SELECT id, file_path, cover_path FROM tracks`)
	if err != nil {
		return err
	}
	type trackUpdate struct {
		id        int64
		filePath  string
		coverPath string
	}
	var updates []trackUpdate
	sep := string(filepath.Separator)

	replacePrefix := func(p string) (string, bool) {
		if p == "" {
			return p, false
		}
		clean := filepath.Clean(p)
		if strings.EqualFold(clean, oldClean) {
			return newClean, true
		}
		oldPrefix := oldClean + sep
		if len(clean) > len(oldPrefix) && strings.EqualFold(clean[:len(oldPrefix)], oldPrefix) {
			return filepath.Join(newClean, clean[len(oldPrefix):]), true
		}
		return p, false
	}

	for rows.Next() {
		var id int64
		var fp, cp string
		if scanErr := rows.Scan(&id, &fp, &cp); scanErr != nil {
			rows.Close()
			return scanErr
		}
		newFP, okFP := replacePrefix(fp)
		newCP, okCP := replacePrefix(cp)
		if okFP || okCP {
			updates = append(updates, trackUpdate{id: id, filePath: newFP, coverPath: newCP})
		}
	}
	rows.Close()

	for _, u := range updates {
		if _, err := tx.Exec(`UPDATE tracks SET file_path = ?, cover_path = ? WHERE id = ?`, u.filePath, u.coverPath, u.id); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// Close closes the database connection.
func (l *DB) Close() error { return l.db.Close() }

func scanTracks(rows *sql.Rows) ([]Track, error) {
	var tracks []Track
	for rows.Next() {
		var t Track
		err := rows.Scan(
			&t.ID, &t.InfoHash, &t.FilePath, &t.FileName,
			&t.Title, &t.Artist, &t.AlbumArtist, &t.Album, &t.Year, &t.Genre,
			&t.DurationSec, &t.SizeByes, &t.CoverPath, &t.Favourite, &t.AddedAt,
		)
		if err != nil {
			return nil, err
		}
		tracks = append(tracks, t)
	}
	return tracks, rows.Err()
}
