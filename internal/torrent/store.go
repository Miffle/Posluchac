package torrent

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/anacrolix/torrent"
)

type storedTorrent struct {
	infoHash    string
	name        string
	magnetURI   string
	selected    []string
	downloadAll bool
	state       TorrentState
	addedAt     time.Time
}

func (e *Engine) initDB() {
	if e.db == nil {
		return
	}
	schema := `
	CREATE TABLE IF NOT EXISTS managed_torrents (
		info_hash TEXT PRIMARY KEY,
		name TEXT NOT NULL,
		magnet_uri TEXT NOT NULL DEFAULT '',
		selected_paths TEXT NOT NULL DEFAULT '[]',
		download_all INTEGER NOT NULL DEFAULT 0,
		state TEXT NOT NULL DEFAULT 'downloading',
		created_at DATETIME DEFAULT CURRENT_TIMESTAMP
	);
	CREATE TABLE IF NOT EXISTS app_settings (
		key TEXT PRIMARY KEY,
		value TEXT NOT NULL
	);
	DELETE FROM managed_torrents WHERE state = 'queued';
	`
	_, _ = e.db.Exec(schema)

	// Migrate legacy databases created before download_all existed.
	if !e.hasColumn("managed_torrents", "download_all") {
		if _, err := e.db.Exec(`ALTER TABLE managed_torrents ADD COLUMN download_all INTEGER NOT NULL DEFAULT 0`); err == nil {
			_, _ = e.db.Exec(`UPDATE managed_torrents SET download_all = 1 WHERE (selected_paths = '[]' OR selected_paths = '') AND state IN ('downloading', 'seeding')`)
		}
	}
}

func (e *Engine) hasColumn(table, column string) bool {
	if e.db == nil {
		return false
	}
	rows, err := e.db.Query(`PRAGMA table_info(` + table + `)`)
	if err != nil {
		return false
	}
	defer rows.Close()
	for rows.Next() {
		var cid int
		var name, ctype string
		var notNull, pk int
		var dflt any
		if rows.Scan(&cid, &name, &ctype, &notNull, &dflt, &pk) == nil {
			if strings.EqualFold(name, column) {
				return true
			}
		}
	}
	return false
}

func (e *Engine) saveTorrent(infoHash, name, magnetURI string, selectedPaths []string, downloadAll bool, state TorrentState, addedAt time.Time) {
	if e.db == nil {
		return
	}
	pathsJSON, _ := json.Marshal(selectedPaths)
	dlAllInt := 0
	if downloadAll {
		dlAllInt = 1
	}
	tsStr := addedAt.UTC().Format("2006-01-02 15:04:05")
	if addedAt.IsZero() {
		tsStr = time.Now().UTC().Format("2006-01-02 15:04:05")
	}
	_, _ = e.db.Exec(`
		INSERT INTO managed_torrents (info_hash, name, magnet_uri, selected_paths, download_all, state, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(info_hash) DO UPDATE SET
			name = CASE WHEN excluded.name != '' THEN excluded.name ELSE managed_torrents.name END,
			magnet_uri = CASE WHEN excluded.magnet_uri != '' THEN excluded.magnet_uri ELSE managed_torrents.magnet_uri END,
			selected_paths = excluded.selected_paths,
			download_all = excluded.download_all,
			state = excluded.state,
			created_at = excluded.created_at
	`, infoHash, name, magnetURI, string(pathsJSON), dlAllInt, string(state), tsStr)
}

func (e *Engine) updateTorrentSelection(infoHash string, selectedPaths []string, downloadAll bool) {
	if e.db == nil {
		return
	}
	pathsJSON, _ := json.Marshal(selectedPaths)
	dlAllInt := 0
	if downloadAll {
		dlAllInt = 1
	}
	_, _ = e.db.Exec(`UPDATE managed_torrents SET selected_paths = ?, download_all = ? WHERE info_hash = ?`,
		string(pathsJSON), dlAllInt, infoHash)
}

func (e *Engine) updateTorrentState(infoHash string, state TorrentState) {
	if e.db == nil {
		return
	}
	_, _ = e.db.Exec(`UPDATE managed_torrents SET state = ? WHERE info_hash = ?`, string(state), infoHash)
}

func (e *Engine) deleteTorrent(infoHash string) {
	if e.db == nil {
		return
	}
	_, _ = e.db.Exec(`DELETE FROM managed_torrents WHERE info_hash = ?`, infoHash)
}

func (e *Engine) loadStoredTorrents() []storedTorrent {
	if e.db == nil {
		return nil
	}
	rows, err := e.db.Query(`
		SELECT info_hash, name, magnet_uri, selected_paths, download_all, state, COALESCE(created_at, CURRENT_TIMESTAMP)
		FROM managed_torrents
		ORDER BY created_at DESC
	`)
	if err != nil {
		return nil
	}
	defer rows.Close()

	var list []storedTorrent
	for rows.Next() {
		var (
			hash, name, magnet, selJSON, stateStr, createdStr string
			dlAllInt                                          int
		)
		if err := rows.Scan(&hash, &name, &magnet, &selJSON, &dlAllInt, &stateStr, &createdStr); err != nil {
			continue
		}
		var paths []string
		_ = json.Unmarshal([]byte(selJSON), &paths)

		addedAt := time.Now()
		if t, err := time.Parse("2006-01-02 15:04:05", createdStr); err == nil {
			addedAt = t
		} else if t, err := time.Parse(time.RFC3339, createdStr); err == nil {
			addedAt = t
		}

		downloadAll := dlAllInt != 0 || (len(paths) == 0 && (stateStr == string(StateDownloading) || stateStr == string(StateSeeding)))
		list = append(list, storedTorrent{
			infoHash:    hash,
			name:        name,
			magnetURI:   magnet,
			selected:    paths,
			downloadAll: downloadAll,
			state:       TorrentState(stateStr),
			addedAt:     addedAt,
		})
	}
	return list
}

func (e *Engine) saveSetting(key, value string) error {
	if e.db == nil {
		return nil
	}
	_, err := e.db.Exec(`
		INSERT INTO app_settings (key, value) VALUES (?, ?)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value`, key, value)
	return err
}

func (e *Engine) restoreSpeedLimits() {
	if e.db == nil {
		return
	}
	var val string
	if e.db.QueryRow(`SELECT value FROM app_settings WHERE key = 'download_limit_kbps'`).Scan(&val) == nil {
		if dl, err := strconv.Atoi(val); err == nil && dl >= 0 {
			e.SetDownloadLimit(dl)
		}
	}
	if e.db.QueryRow(`SELECT value FROM app_settings WHERE key = 'upload_limit_kbps'`).Scan(&val) == nil {
		if ul, err := strconv.Atoi(val); err == nil && ul >= 0 {
			e.SetUploadLimit(ul)
		}
	}
}

func (e *Engine) restoreCacheLimit() {
	if e.db == nil {
		return
	}
	var val string
	if e.db.QueryRow(`SELECT value FROM app_settings WHERE key = 'cache_limit_mb'`).Scan(&val) == nil {
		if mb, err := strconv.Atoi(val); err == nil && mb >= 0 {
			e.mu.Lock()
			e.cacheLimitMB = mb
			e.mu.Unlock()
		}
	}
}

// saveTorrentMetainfo persists the .torrent file in cacheDir so restarts resolve files instantaneously.
func (e *Engine) saveTorrentMetainfo(t *torrent.Torrent) {
	if t == nil || t.Info() == nil {
		return
	}
	infoHash := t.InfoHash().HexString()
	metaPath := filepath.Join(e.cacheDir, infoHash+".torrent")
	if _, err := os.Stat(metaPath); err == nil {
		return
	}
	tmpPath := metaPath + ".tmp"
	f, err := os.Create(tmpPath)
	if err != nil {
		return
	}
	mi := t.Metainfo()
	writeErr := mi.Write(f)
	closeErr := f.Close()
	if writeErr != nil || closeErr != nil {
		_ = os.Remove(tmpPath)
		return
	}
	_ = os.Rename(tmpPath, metaPath)
}

// exportFile places a completed cached file into dst (typically inside exportDir).
// It attempts a zero-copy NTFS hard link first, falling back to an atomic copy across volumes.
func (e *Engine) exportFile(src, dst string) error {
	if src == "" || dst == "" {
		return fmt.Errorf("empty export path")
	}
	srcFi, err := os.Stat(src)
	if err != nil {
		return err
	}
	if dstFi, err := os.Stat(dst); err == nil && dstFi.Size() >= srcFi.Size() && srcFi.Size() > 0 {
		return nil
	}

	_ = os.MkdirAll(filepath.Dir(dst), 0o755)
	if e.storage != nil {
		e.storage.ReleaseFile(src)
	}
	// Remove stale/partial destination if present before hardlinking.
	if _, err := os.Stat(dst); err == nil {
		_ = os.Remove(dst)
	}
	if err := os.Link(src, dst); err == nil {
		return nil
	}

	return copyFileAtomic(src, dst)
}

// syncExportToCache ensures completed files from exportDir are also linked into cacheDir
// so anacrolix/torrent can verify and seed them without re-downloading.
func (e *Engine) syncExportToCache(t *torrent.Torrent) bool {
	if t == nil || t.Info() == nil {
		return false
	}
	exportDir := e.GetDownloadDir()
	imported := false
	for _, f := range t.Files() {
		fLen := f.Length()
		if fLen <= 0 {
			continue
		}
		dstInCache := filepath.Join(e.cacheDir, f.Path())
		srcInExport := filepath.Join(exportDir, f.Path())

		cacheFi, cacheErr := os.Stat(dstInCache)
		exportFi, exportErr := os.Stat(srcInExport)

		if (os.IsNotExist(cacheErr) || (cacheErr == nil && cacheFi.Size() < fLen)) &&
			(exportErr == nil && exportFi.Size() >= fLen) {
			_ = os.MkdirAll(filepath.Dir(dstInCache), 0o755)
			if e.storage != nil {
				e.storage.ReleaseFile(dstInCache)
			}
			if cacheErr == nil {
				_ = os.Remove(dstInCache)
			}
			if os.Link(srcInExport, dstInCache) == nil || copyFileAtomic(srcInExport, dstInCache) == nil {
				imported = true
			}
		}
	}
	return imported
}

func copyFileAtomic(src, dst string) error {
	_ = os.MkdirAll(filepath.Dir(dst), 0o755)
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()

	tmp := fmt.Sprintf("%s.tmp-%d", dst, time.Now().UnixNano())
	out, err := os.Create(tmp)
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(out, in)
	closeErr := out.Close()
	if copyErr != nil {
		_ = os.Remove(tmp)
		return copyErr
	}
	if closeErr != nil {
		_ = os.Remove(tmp)
		return closeErr
	}
	if err := os.Rename(tmp, dst); err != nil {
		_ = os.Remove(dst)
		if renameErr := os.Rename(tmp, dst); renameErr != nil {
			_ = os.Remove(tmp)
			return renameErr
		}
	}
	return nil
}
