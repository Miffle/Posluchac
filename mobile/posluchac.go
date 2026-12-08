// Package mobile exposes Posluchac's core Go services (sources, search, download-only torrenting,
// and lyrics) via gomobile-compatible JSON-based functions for the Android client.
package mobile

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/user/torrent-player/internal/library"
	"github.com/user/torrent-player/internal/logger"
	"github.com/user/torrent-player/internal/lyrics"
	"github.com/user/torrent-player/internal/search"
	"github.com/user/torrent-player/internal/share"
	"github.com/user/torrent-player/internal/sources"
	torrentpkg "github.com/user/torrent-player/internal/torrent"
)

var (
	mu      sync.Mutex
	inited  bool
	db      *library.DB
	srcMgr  *sources.Manager
	jackett *search.JackettManager
	scraper *sources.Scraper
	engine  *torrentpkg.Engine
	lyrCli  *lyrics.Client
)

// Init initializes the SQLite database, sources manager, and download-only torrent engine.
// Returns an empty string on success or an error description on failure.
func Init(dataDir, downloadDir string) string {
	mu.Lock()
	defer mu.Unlock()
	if inited {
		return ""
	}

	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return fmt.Sprintf("mkdir dataDir: %v", err)
	}
	if err := os.MkdirAll(downloadDir, 0o755); err != nil {
		return fmt.Sprintf("mkdir downloadDir: %v", err)
	}
	cacheDir := filepath.Join(dataDir, "torrent-cache")
	if err := os.MkdirAll(cacheDir, 0o755); err != nil {
		return fmt.Sprintf("mkdir cacheDir: %v", err)
	}

	var err error
	db, err = library.Open(filepath.Join(dataDir, "library.db"))
	if err != nil {
		return fmt.Sprintf("open library db: %v", err)
	}

	var sqlDB *sql.DB = db.SQLDB()
	srcMgr, err = sources.NewManager(sqlDB)
	if err != nil {
		return fmt.Sprintf("init sources: %v", err)
	}
	srcMgr.StartAutoSync()

	if jm, jErr := search.NewJackettManager(sqlDB); jErr != nil {
		logger.Warn("jackett", "init jackett manager: %v", jErr)
	} else {
		jackett = jm
	}

	scraper = sources.NewScraper()
	lyrCli = lyrics.NewClient()

	// Disable seeding/uploading on mobile (noUpload = true)
	engine, err = torrentpkg.NewEngineWithOptions(cacheDir, downloadDir, sqlDB, true)
	if err != nil {
		return fmt.Sprintf("init torrent engine: %v", err)
	}

	inited = true
	return ""
}

// Close shuts down the torrent engine, source auto-sync, and database.
func Close() {
	mu.Lock()
	defer mu.Unlock()
	if !inited {
		return
	}
	if srcMgr != nil {
		srcMgr.Stop()
	}
	if engine != nil {
		engine.Close()
	}
	if db != nil {
		_ = db.Close()
	}
	jackett = nil
	inited = false
}

// Search queries local JSON sources (FTS5) and configured Jackett/Torznab endpoints in parallel,
// returning a JSON array of search.Result.
func Search(query, formatFilter string) string {
	if srcMgr == nil && jackett == nil {
		return "[]"
	}

	trimmed := strings.TrimSpace(query)
	cleanQuery, detectedFilter := sources.ParseQueryAndFilter(trimmed, formatFilter)
	if detectedFilter != "" {
		formatFilter = detectedFilter
	}
	isMagnetQuery := strings.HasPrefix(strings.ToLower(cleanQuery), "magnet:")

	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()

	var (
		wg             sync.WaitGroup
		srcResults     []search.Result
		jackettResults []search.Result
	)
	if srcMgr != nil {
		wg.Add(1)
		go func() {
			defer wg.Done()
			srcResults = srcMgr.Search(ctx, query, formatFilter, 50)
		}()
	}
	if jackett != nil && cleanQuery != "" && !isMagnetQuery {
		wg.Add(1)
		go func() {
			defer wg.Done()
			jackettQuery := cleanQuery
			if srcMgr != nil {
				if corrected, ok := srcMgr.CorrectQuery(ctx, cleanQuery); ok {
					jackettQuery = corrected
				}
			}
			if formatFilter == "lossless" || formatFilter == "flac" {
				jackettQuery += " flac"
			} else if formatFilter == "mp3_320" || formatFilter == "320" {
				jackettQuery += " 320"
			}
			jackettResults = jackett.SearchAll(ctx, jackettQuery, 40)
		}()
	}
	wg.Wait()

	if scraper != nil && len(srcResults) > 0 {
		limit := len(srcResults)
		if limit > 30 {
			limit = 30
		}
		trackerSet := map[string]bool{
			"udp://tracker.opentrackr.org:1337":     true,
			"udp://open.stealth.si:80":              true,
			"udp://tracker.openbittorrent.com:6969": true,
			"udp://exodus.desync.com:6969":          true,
			"udp://tracker.torrent.eu.org:451":      true,
		}
		var hexList []string
		seenHex := make(map[string]bool)
		for i := 0; i < limit; i++ {
			h := sources.ExtractInfoHash(srcResults[i].MagnetURI)
			if h != "" && !seenHex[h] {
				seenHex[h] = true
				hexList = append(hexList, h)
			}
			for _, tr := range sources.ExtractTrackers(srcResults[i].MagnetURI) {
				trackerSet[tr] = true
			}
		}
		if len(hexList) > 0 {
			var trackers []string
			for t := range trackerSet {
				trackers = append(trackers, t)
			}
			scraped := scraper.ScrapeSync(trackers, hexList)
			for i := range srcResults {
				h := sources.ExtractInfoHash(srcResults[i].MagnetURI)
				if sr, ok := scraped[h]; ok {
					if sr.Seeders > srcResults[i].Seeders {
						srcResults[i].Seeders = sr.Seeders
					}
					if sr.Leechers > srcResults[i].Leechers {
						srcResults[i].Leechers = sr.Leechers
					}
				}
			}
		}
	}

	results := mergeSearchResults(srcResults, jackettResults, cleanQuery, formatFilter)
	if len(results) == 0 {
		return "[]"
	}
	return toJSON(results)
}

func mergeSearchResults(srcResults, jackettResults []search.Result, cleanQuery, formatFilter string) []search.Result {
	if len(jackettResults) == 0 {
		return srcResults
	}

	seenHashes := make(map[string]bool, len(srcResults))
	seenURLs := make(map[string]bool)
	for _, r := range srcResults {
		if h := resultInfoHash(r); h != "" {
			seenHashes[h] = true
		}
	}

	var requiredTokens []string
	for _, tok := range sources.ExtractTokens(cleanQuery) {
		tLower := strings.ToLower(tok)
		if !sources.IsFormatStopword(tLower) && len(tok) >= 3 {
			requiredTokens = append(requiredTokens, tLower)
		}
	}

	results := make([]search.Result, 0, len(srcResults)+len(jackettResults))
	results = append(results, srcResults...)

	for _, r := range jackettResults {
		if formatFilter != "" && formatFilter != "all" {
			if !sources.MatchesFormat(r.Title, formatFilter) &&
				!(r.Category != "" && sources.MatchesFormat(r.Category, formatFilter)) {
				continue
			}
		}
		if len(requiredTokens) >= 2 {
			rTitleLower := strings.ToLower(r.Title)
			matchedAll := true
			for _, tok := range requiredTokens {
				if !strings.Contains(rTitleLower, tok) {
					matchedAll = false
					break
				}
			}
			if !matchedAll {
				continue
			}
		}
		if h := resultInfoHash(r); h != "" {
			if seenHashes[h] {
				continue
			}
			seenHashes[h] = true
		}
		if u := strings.ToLower(strings.TrimSpace(r.TorrentURL)); u != "" {
			if seenURLs[u] {
				continue
			}
			seenURLs[u] = true
		}
		results = append(results, r)
	}
	return results
}

func resultInfoHash(r search.Result) string {
	if h := sources.ExtractInfoHash(r.InfoHash); h != "" {
		return h
	}
	return sources.ExtractInfoHash(r.MagnetURI)
}

// ListSources returns a JSON array of configured JSON sources.
func ListSources() string {
	if srcMgr == nil {
		return "[]"
	}
	list, err := srcMgr.ListSources()
	if err != nil || list == nil {
		return "[]"
	}
	return toJSON(list)
}

// AddSource registers and syncs a new JSON source URL. Returns JSON {"source": ..., "error": "..."}.
func AddSource(url string) string {
	if srcMgr == nil {
		return toJSON(map[string]string{"error": "not initialized"})
	}
	src, err := srcMgr.AddSource(url)
	if err != nil {
		return toJSON(map[string]string{"error": err.Error()})
	}
	return toJSON(map[string]any{"source": src})
}

// DeleteSource removes a JSON source by ID. Returns empty string on success or error text.
func DeleteSource(id int64) string {
	if srcMgr == nil {
		return "not initialized"
	}
	if err := srcMgr.DeleteSource(id); err != nil {
		return err.Error()
	}
	return ""
}

// SyncSources refreshes all configured JSON sources. Returns empty string on success or error text.
func SyncSources() string {
	if srcMgr == nil {
		return "not initialized"
	}
	if err := srcMgr.SyncAll(); err != nil {
		return err.Error()
	}
	return ""
}

// ListJackettSources returns a JSON array of configured Jackett / Torznab endpoints.
func ListJackettSources() string {
	if jackett == nil {
		return "[]"
	}
	list, err := jackett.ListSources()
	if err != nil || len(list) == 0 {
		return "[]"
	}
	return toJSON(list)
}

// AddJackettSource validates and registers a Jackett / Torznab endpoint.
// Returns JSON {"source": ..., "error": "..."}.
func AddJackettSource(rawURL, apiKey, name string) string {
	if jackett == nil {
		return toJSON(map[string]string{"error": "not initialized"})
	}
	src, err := jackett.AddSource(rawURL, apiKey, name)
	if err != nil {
		return toJSON(map[string]string{"error": err.Error()})
	}
	return toJSON(map[string]any{"source": src})
}

// DeleteJackettSource removes a Jackett / Torznab endpoint by ID.
// Returns empty string on success or error text.
func DeleteJackettSource(id int64) string {
	if jackett == nil {
		return "not initialized"
	}
	if err := jackett.DeleteSource(id); err != nil {
		return err.Error()
	}
	return ""
}

// AddFromResultPending inspects a torrent magnet, infohash, or HTTP(S) .torrent URL
// and returns its audio file list as JSON.
func AddFromResultPending(magnetOrURL, title string) string {
	if engine == nil {
		return toJSON(map[string]string{"error": "torrent engine not initialized"})
	}

	trimmed := strings.TrimSpace(magnetOrURL)
	lower := strings.ToLower(trimmed)

	var (
		infoHash string
		files    []torrentpkg.FileInfo
		err      error
	)
	if strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") {
		ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
		defer cancel()

		resolvedMagnet, data, dlErr := search.ResolveTorrentURL(ctx, trimmed)
		if dlErr != nil {
			return toJSON(map[string]string{"error": dlErr.Error()})
		}
		if resolvedMagnet != "" {
			infoHash, files, err = engine.AddMagnetPending(resolvedMagnet)
		} else {
			infoHash, files, err = addTorrentBytesPending(data)
		}
	} else {
		infoHash, files, err = engine.AddMagnetPending(magnetOrURL)
	}

	if err != nil {
		return toJSON(map[string]string{"error": err.Error()})
	}
	if title == "" {
		title = infoHash
	}
	return toJSON(map[string]any{
		"infoHash": infoHash,
		"name":     title,
		"files":    files,
	})
}

func addTorrentBytesPending(data []byte) (string, []torrentpkg.FileInfo, error) {
	tmp, err := os.CreateTemp("", "posluchac-*.torrent")
	if err != nil {
		return "", nil, err
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)

	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return "", nil, err
	}
	if err := tmp.Close(); err != nil {
		return "", nil, err
	}
	return engine.AddTorrentFilePending(tmpPath)
}

// DownloadSelectedFiles starts downloading the chosen files (JSON string array of paths).
func DownloadSelectedFiles(infoHash, selectedPathsJSON string) string {
	if engine == nil {
		return "torrent engine not initialized"
	}
	var paths []string
	if selectedPathsJSON != "" {
		if err := json.Unmarshal([]byte(selectedPathsJSON), &paths); err != nil {
			return err.Error()
		}
	}
	if err := engine.DownloadSelectedFiles(infoHash, paths); err != nil {
		return err.Error()
	}
	return ""
}

// CancelPendingTorrent cancels a pending magnet inspection.
func CancelPendingTorrent(infoHash string) {
	if engine != nil && strings.TrimSpace(infoHash) != "" {
		engine.CancelPendingTorrent(infoHash)
	}
}

// GetProgress returns a JSON array of active torrent downloads.
func GetProgress() string {
	if engine == nil {
		return "[]"
	}
	return toJSON(engine.GetProgress())
}

// PauseTorrent pauses a torrent by infoHash.
func PauseTorrent(infoHash string) string {
	if engine == nil {
		return "not initialized"
	}
	if err := engine.PauseTorrent(infoHash); err != nil {
		return err.Error()
	}
	return ""
}

// ResumeTorrent resumes a torrent by infoHash.
func ResumeTorrent(infoHash string) string {
	if engine == nil {
		return "not initialized"
	}
	if err := engine.ResumeTorrent(infoHash); err != nil {
		return err.Error()
	}
	return ""
}

// RemoveTorrent removes a torrent by infoHash.
func RemoveTorrent(infoHash string, deleteFiles bool) string {
	if engine == nil {
		return "not initialized"
	}
	if err := engine.RemoveTorrent(infoHash, deleteFiles); err != nil {
		return err.Error()
	}
	return ""
}

// GetLyrics fetches synchronized or plain lyrics for a track and returns JSON lyrics.Result.
func GetLyrics(artist, title, album string, durationSec float64, filePath string, force bool) string {
	if lyrCli == nil {
		lyrCli = lyrics.NewClient()
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	res, err := lyrCli.GetLyrics(ctx, artist, title, album, durationSec, filePath, force)
	if err != nil || res == nil {
		return toJSON(&lyrics.Result{Found: false})
	}
	return toJSON(res)
}

// GetCacheStats returns JSON {"sizeBytes": ..., "limitMB": ...}.
func GetCacheStats() string {
	if engine == nil {
		return `{"sizeBytes":0,"limitMB":0}`
	}
	return toJSON(engine.GetCacheStats())
}

// SetCacheLimitMB sets the maximum torrent cache size in MB (0 = unlimited).
func SetCacheLimitMB(limitMB int) string {
	if engine == nil {
		return "not initialized"
	}
	if err := engine.SetCacheLimitMB(limitMB); err != nil {
		return err.Error()
	}
	return ""
}

// ClearCache deletes inactive cached files and returns JSON {"freedBytes": ..., "error": "..."}.
func ClearCache() string {
	if engine == nil {
		return `{"freedBytes":0,"error":"not initialized"}`
	}
	freed, err := engine.ClearCache("")
	if err != nil {
		return toJSON(map[string]any{"freedBytes": freed, "error": err.Error()})
	}
	return toJSON(map[string]any{"freedBytes": freed})
}

// BuildShareLink creates a web share URL for a torrent track.
func BuildShareLink(infoHash, filePath, artist, title string) string {
	u, err := share.BuildWebURL(share.Payload{
		InfoHash: infoHash,
		FilePath: filePath,
		Artist:   artist,
		Title:    title,
	})
	if err != nil {
		return toJSON(map[string]string{"error": err.Error()})
	}
	return toJSON(map[string]string{"url": u})
}

// ParseShareLink parses a posluchac:// or https:// share link into JSON Payload.
func ParseShareLink(rawURL string) string {
	p, err := share.ParseLink(rawURL)
	if err != nil {
		return toJSON(map[string]string{"error": err.Error()})
	}
	return toJSON(p)
}

// DownloadSharedTrack parses a share link, fetches torrent metadata, and downloads only the shared file.
func DownloadSharedTrack(rawURL string) string {
	if engine == nil {
		return toJSON(map[string]string{"error": "torrent engine not initialized"})
	}
	p, err := share.ParseLink(rawURL)
	if err != nil {
		return toJSON(map[string]string{"error": err.Error()})
	}

	magnet := "magnet:?xt=urn:btih:" + p.InfoHash
	infoHash, files, err := engine.AddMagnetPending(magnet)
	if err != nil {
		return toJSON(map[string]string{"error": err.Error()})
	}

	matchedPath := ""
	targetBase := filepath.Base(p.FilePath)
	for _, f := range files {
		if f.Path == p.FilePath || filepath.Base(f.Path) == targetBase {
			matchedPath = f.Path
			break
		}
	}
	if matchedPath == "" {
		engine.CancelPendingTorrent(infoHash)
		return toJSON(map[string]string{"error": "shared file not found in torrent"})
	}

	if err := engine.DownloadSelectedFiles(infoHash, []string{matchedPath}); err != nil {
		return toJSON(map[string]string{"error": err.Error()})
	}

	return toJSON(map[string]string{
		"infoHash": infoHash,
		"filePath": matchedPath,
		"artist":   p.Artist,
		"title":    p.Title,
	})
}

func toJSON(v any) string {
	data, err := json.Marshal(v)
	if err != nil {
		return "{}"
	}
	return string(data)
}

// Ensure search package type is referenced for gomobile dependency tracking.
var _ search.Result
