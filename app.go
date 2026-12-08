// Package main contains the Wails App struct and all backend service methods
// exposed to the frontend via JS bindings.
package main

import (
	"context"
	"database/sql"
	"encoding/base64"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	goruntime "runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/anacrolix/torrent/metainfo"
	"github.com/user/torrent-player/internal/audio"
	"github.com/user/torrent-player/internal/discord"
	"github.com/user/torrent-player/internal/hotkeys"
	"github.com/user/torrent-player/internal/lan"
	"github.com/user/torrent-player/internal/library"
	"github.com/user/torrent-player/internal/logger"
	"github.com/user/torrent-player/internal/lyrics"
	"github.com/user/torrent-player/internal/metadata"
	"github.com/user/torrent-player/internal/search"
	"github.com/user/torrent-player/internal/share"
	"github.com/user/torrent-player/internal/sources"
	torrentpkg "github.com/user/torrent-player/internal/torrent"
	"github.com/user/torrent-player/internal/updater"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// App holds all backend services and is bound to the Wails runtime.
// Every exported method on App is callable from the frontend via JS.
type App struct {
	ctx          context.Context
	engine       *torrentpkg.Engine
	player       *audio.Player
	library      *library.DB
	sources      *sources.Manager
	scraper      *sources.Scraper
	searcher     *search.MultiSearcher
	jackett      *search.JackettManager
	jackettMu    sync.Mutex
	jackettErr   error
	rutracker    *search.RutrackerSearcher
	lyrics       *lyrics.Client
	hotkeys      *hotkeys.Manager
	discord      *discord.Client
	lanServer    *lan.Server
	dataDir         string
	downloadDirMu   sync.RWMutex
	downloadDir     string
	defaultDlDir    string
	readySources    chan struct{}
	deepLinkMu      sync.Mutex
	pendingDeepLink string
	libraryErr      error
	devMode         bool
}

func NewApp() *App {
	home, _ := os.UserHomeDir()

	dataDir := filepath.Join(home, ".posluchac")
	oldDataDir := filepath.Join(home, ".torrent-player")
	if _, err := os.Stat(dataDir); os.IsNotExist(err) {
		if _, oerr := os.Stat(oldDataDir); oerr == nil {
			dataDir = oldDataDir
		}
	}

	dlDir := filepath.Join(home, "Music", "Posluchac")
	oldDlDir := filepath.Join(home, "Music", "TorrentPlayer")
	if _, err := os.Stat(dlDir); os.IsNotExist(err) {
		if _, oerr := os.Stat(oldDlDir); oerr == nil {
			dlDir = oldDlDir
		}
	}

	return &App{
		dataDir:      dataDir,
		downloadDir:  dlDir,
		defaultDlDir: dlDir,
		lyrics:       lyrics.NewClient(),
		discord:      discord.NewClient(""),
		readySources: make(chan struct{}),
	}
}

// startup is called by Wails when the app starts.
func (a *App) startup(ctx context.Context) {
	a.ctx = ctx

	dlDir := a.GetDownloadDir()
	cacheDir := filepath.Join(a.dataDir, "torrent-cache")
	logDir := filepath.Join(a.dataDir, "logs")
	_ = os.MkdirAll(cacheDir, 0o755)
	_ = logger.Init(logDir)

	dbPath := filepath.Join(a.dataDir, "library.db")

	var err error
	a.library, err = library.Open(dbPath)
	if err != nil {
		a.libraryErr = err
		logger.Error("db", "library.Open(%s) failed: %v", dbPath, err)
		fmt.Println("library db error:", err)
	}

	var sqlDB *sql.DB
	if a.library != nil {
		sqlDB = a.library.SQLDB()
		if sqlDB != nil {
			var savedDlDir string
			if scanErr := sqlDB.QueryRow(`SELECT value FROM app_settings WHERE key = 'download_dir'`).Scan(&savedDlDir); scanErr == nil {
				cleaned := filepath.Clean(strings.TrimSpace(savedDlDir))
				if cleaned != "" && cleaned != "." {
					if mkErr := os.MkdirAll(cleaned, 0o755); mkErr == nil {
						dlDir = cleaned
						a.downloadDirMu.Lock()
						a.downloadDir = dlDir
						a.downloadDirMu.Unlock()
					}
				}
			}
		}
		_ = os.MkdirAll(dlDir, 0o755)
		_ = a.library.SetDefaultFolder(dlDir)

		// Initialize Jackett table before background AutoSync starts writing to SQLite
		a.jackett, a.jackettErr = search.NewJackettManager(sqlDB)
		if a.jackettErr != nil {
			logger.Error("jackett", "NewJackettManager failed: %v", a.jackettErr)
			fmt.Println("jackett manager error:", a.jackettErr)
		}

		var sErr error
		a.sources, sErr = sources.NewManager(sqlDB)
		if sErr != nil {
			logger.Error("sources", "sources.NewManager failed: %v", sErr)
			fmt.Println("sources manager error:", sErr)
		} else {
			// Start background auto-sync (refreshes stale sources every 24 h).
			a.sources.StartAutoSync()
		}
	} else {
		_ = os.MkdirAll(dlDir, 0o755)
	}
	logger.Info("app", "startup: version=%s os=%s/%s dataDir=%s downloadDir=%s devMode=%v", updater.CurrentVersion, goruntime.GOOS, goruntime.GOARCH, a.dataDir, dlDir, a.devMode)
	a.scraper = sources.NewScraper()
	close(a.readySources)

	a.engine, err = torrentpkg.NewEngine(cacheDir, dlDir, sqlDB)
	if err != nil {
		logger.Error("torrent", "NewEngine failed: %v", err)
		fmt.Println("torrent engine error:", err)
	} else {
		go a.engine.EnforceCacheLimit("")
	}

	a.player, err = audio.NewPlayer()
	if err != nil {
		logger.Error("audio", "NewPlayer failed: %v", err)
		fmt.Println("audio player error:", err)
	} else {
		a.player.SetOnTrackEnded(func() {
			if a.discord != nil {
				a.discord.ClearActivity()
			}
			if a.ctx != nil {
				runtime.EventsEmit(a.ctx, "player:ended")
			}
		})
	}

	// Build search backends
	rt, _ := search.NewRutrackerSearcher()
	a.rutracker = rt
	a.searcher = search.NewMultiSearcher(
		search.NewPirateBaySearcher(),
		search.NewX1337Searcher(),
		// Rutracker added after login via LoginRutracker()
	)

	// Start global media hotkeys listener (Fn+F7/F8/F9 etc.)
	a.hotkeys = hotkeys.Start(a.ctx)

	// Register posluchac:// URI protocol for browser-to-app deep links (non-fatal)
	_ = registerURLProtocol()

	// Load Discord RPC preferences from app_settings
	if sqlDB != nil {
		var rpcEnabledStr string
		if err := sqlDB.QueryRow(`SELECT value FROM app_settings WHERE key = 'discord_rpc_enabled'`).Scan(&rpcEnabledStr); err == nil {
			a.discord.SetEnabled(rpcEnabledStr != "false" && rpcEnabledStr != "0")
		}
	}

	// Initialize LAN remote/sync server from app_settings
	lanPin := ""
	lanEnabled := false
	if sqlDB != nil {
		_ = sqlDB.QueryRow(`SELECT value FROM app_settings WHERE key = 'lan_server_pin'`).Scan(&lanPin)
		if lanPin == "" {
			lanPin = lan.GeneratePin()
			_, _ = sqlDB.Exec(`INSERT INTO app_settings (key, value) VALUES ('lan_server_pin', ?) ON CONFLICT(key) DO UPDATE SET value = excluded.value`, lanPin)
		}
		var lanEnabledStr string
		if err := sqlDB.QueryRow(`SELECT value FROM app_settings WHERE key = 'lan_server_enabled'`).Scan(&lanEnabledStr); err == nil {
			lanEnabled = (lanEnabledStr == "1" || lanEnabledStr == "true")
		}
	}
	a.lanServer = lan.NewServer(a, lan.DefaultPort, lanPin)
	if lanEnabled {
		if err := a.lanServer.Start(); err != nil {
			fmt.Println("lan server start error:", err)
		}
	}

	// Run initial library scan and background watcher for Music/TorrentPlayer
	go func() {
		time.Sleep(1 * time.Second)
		_, _ = a.ScanLibrary()
		for {
			time.Sleep(4 * time.Second)
			_, _ = a.ScanLibrary()
		}
	}()
}

// shutdown is called by Wails when the app closes.
func (a *App) shutdown(_ context.Context) {
	trayRemoveIcon()
	if a.hotkeys != nil {
		a.hotkeys.Stop()
	}
	if a.sources != nil {
		a.sources.Stop()
	}
	if a.discord != nil {
		a.discord.Close()
	}
	if a.lanServer != nil {
		a.lanServer.Stop()
	}
	if a.player != nil {
		a.player.Stop()
	}
	if a.engine != nil {
		a.engine.Close()
	}
	if a.library != nil {
		_ = a.library.Close()
	}
	logger.Info("app", "shutdown complete")
	logger.Close()
}

// waitForSources waits for the sources manager to be initialized.
func (a *App) waitForSources() {
	if a.readySources == nil {
		return
	}
	select {
	case <-a.readySources:
	case <-time.After(5 * time.Second):
	}
}

// parseMagnetInfo inspects a query string to determine if it is a magnet link or infohash.
func parseMagnetInfo(raw string) (infoHash, title, magnetURI string, isMagnet bool) {
	trimmed := strings.TrimSpace(raw)
	lower := strings.ToLower(trimmed)

	if strings.HasPrefix(lower, "magnet:") {
		isMagnet = true
		magnetURI = trimmed

		if m, err := metainfo.ParseMagnetURI(trimmed); err == nil {
			infoHash = m.InfoHash.HexString()
			title = m.DisplayName
		}
		if title == "" {
			if u, err := url.Parse(trimmed); err == nil {
				title = u.Query().Get("dn")
			}
		}
		if title == "" {
			re := regexp.MustCompile(`(?i)[?&]dn=([^&]+)`)
			if matches := re.FindStringSubmatch(trimmed); len(matches) > 1 {
				if unescaped, err := url.QueryUnescape(strings.ReplaceAll(matches[1], "+", " ")); err == nil {
					title = unescaped
				} else {
					title = matches[1]
				}
			}
		}
		if title == "" {
			if infoHash != "" {
				prefix := infoHash
				if len(prefix) > 8 {
					prefix = prefix[:8]
				}
				title = "Magnet: " + prefix
			} else {
				title = "Magnet Torrent"
			}
		}
		return infoHash, title, magnetURI, true
	}

	// Check if bare hex hash (40 characters)
	if len(trimmed) == 40 {
		isHex := true
		for _, c := range trimmed {
			if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')) {
				isHex = false
				break
			}
		}
		if isHex {
			hash := strings.ToLower(trimmed)
			return hash, "Torrent " + hash[:8], "magnet:?xt=urn:btih:" + hash, true
		}
	}

	// Check if bare base32 hash (32 characters)
	if len(trimmed) == 32 {
		isBase32 := true
		for _, c := range strings.ToUpper(trimmed) {
			if !((c >= 'A' && c <= 'Z') || (c >= '2' && c <= '7')) {
				isBase32 = false
				break
			}
		}
		if isBase32 {
			hash := strings.ToUpper(trimmed)
			return hash, "Torrent " + hash[:8], "magnet:?xt=urn:btih:" + hash, true
		}
	}

	return "", "", "", false
}

// Search queries all indexed JSON sources and torrent backends with optional format filtering.
func (a *App) Search(query string, formatFilter string) []search.Result {
	a.waitForSources()
	var results []search.Result

	trimmed := strings.TrimSpace(query)
	infoHash, magnetTitle, magnetURI, isMagnet := parseMagnetInfo(trimmed)

	cleanQuery, detectedFilter := sources.ParseQueryAndFilter(trimmed, formatFilter)
	if detectedFilter != "" {
		formatFilter = detectedFilter
	}

	if isMagnet {
		// First check indexed sources for this magnet or hash
		if a.sources != nil {
			sourceRes := a.sources.Search(a.ctx, magnetURI, formatFilter, 20)
			results = append(results, sourceRes...)
		}

		// Check if we already found an exact match in indexed sources
		hasExact := false
		for _, r := range results {
			if strings.EqualFold(r.MagnetURI, magnetURI) || (infoHash != "" && strings.Contains(strings.ToLower(r.MagnetURI), strings.ToLower(infoHash))) {
				hasExact = true
				break
			}
		}

		// If no exact item in sources, add the direct magnet result
		if !hasExact {
			results = append([]search.Result{{
				Title:     magnetTitle,
				MagnetURI: magnetURI,
				Source:    "magnet",
				Category:  "Music",
				Seeders:   0,
				Leechers:  0,
				Size:      "—",
				InfoHash:  infoHash,
			}}, results...)
		}

		// Do not query web scrapers for magnet links as they do not support them
		return results
	}

	if a.sources != nil {
		results = append(results, a.sources.Search(a.ctx, cleanQuery, formatFilter, 50)...)
	}

	// Prepare scraper query with typo correction from vocabulary if available
	scraperBase := cleanQuery
	if a.sources != nil {
		if corrected, ok := a.sources.CorrectQuery(a.ctx, cleanQuery); ok {
			scraperBase = corrected
		}
	}

	scraperQuery := scraperBase
	if formatFilter == "lossless" || formatFilter == "flac" {
		scraperQuery = scraperBase + " flac"
	} else if formatFilter == "mp3_320" || formatFilter == "320" {
		scraperQuery = scraperBase + " 320"
	}

	var (
		wg             sync.WaitGroup
		scraperResults []search.Result
		jackettResults []search.Result
	)
	wg.Add(1)
	go func() {
		defer wg.Done()
		if a.searcher != nil {
			scraperResults = a.searcher.Search(a.ctx, scraperQuery, 30)
		}
	}()
	if jm, _ := a.ensureJackett(); jm != nil {
		wg.Add(1)
		go func() {
			defer wg.Done()
			jackettResults = jm.SearchAll(a.ctx, scraperQuery, 40)
		}()
	}
	wg.Wait()

	combinedExternal := append(jackettResults, scraperResults...)

	// Filter external scraper & Jackett results for relevance and format constraints
	queryTokens := sources.ExtractTokens(cleanQuery)
	var requiredTokens []string
	for _, tok := range queryTokens {
		tLower := strings.ToLower(tok)
		if !sources.IsFormatStopword(tLower) && len(tok) >= 3 {
			requiredTokens = append(requiredTokens, tLower)
		}
	}

	seenHashes := make(map[string]bool)
	for _, r := range results {
		if h := strings.ToLower(strings.TrimSpace(r.InfoHash)); h != "" {
			seenHashes[h] = true
		}
	}

	var validScraperResults []search.Result
	for _, r := range combinedExternal {
		if formatFilter != "" && formatFilter != "all" && !sources.MatchesFormat(r.Title, formatFilter) {
			continue
		}
		// For multi-word queries (e.g. "Baby Cute"), ensure all required tokens are present in the title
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
		if h := strings.ToLower(strings.TrimSpace(r.InfoHash)); h != "" {
			if seenHashes[h] {
				continue
			}
			seenHashes[h] = true
		}
		validScraperResults = append(validScraperResults, r)
	}

	results = append(results, validScraperResults...)
	logger.Debug("search", "query=%q filter=%q total=%d (external_valid=%d)", cleanQuery, formatFilter, len(results), len(validScraperResults))
	return results
}

// AddSource downloads and indexes a remote JSON source (e.g. from GitHub Raw).
func (a *App) AddSource(url string) (*sources.Source, error) {
	a.waitForSources()
	if a.sources == nil {
		return nil, fmt.Errorf("источники ещё инициализируются")
	}
	return a.sources.AddSource(url)
}

// DeleteSource removes a source and its indexed downloads from the database.
func (a *App) DeleteSource(id int64) error {
	a.waitForSources()
	if a.sources == nil {
		return fmt.Errorf("источники ещё инициализируются")
	}
	return a.sources.DeleteSource(id)
}

// ListSources returns all registered download sources.
func (a *App) ListSources() ([]sources.Source, error) {
	a.waitForSources()
	if a.sources == nil {
		return nil, fmt.Errorf("источники ещё инициализируются")
	}
	return a.sources.ListSources()
}

// SyncSources updates all sources from their remote URLs.
func (a *App) SyncSources() error {
	a.waitForSources()
	if a.sources == nil {
		return nil
	}
	return a.sources.SyncAll()
}

func (a *App) ensureJackett() (*search.JackettManager, error) {
	a.jackettMu.Lock()
	defer a.jackettMu.Unlock()

	if a.jackett != nil {
		return a.jackett, nil
	}
	if a.library == nil {
		if a.libraryErr != nil {
			return nil, fmt.Errorf("база данных не открыта: %w", a.libraryErr)
		}
		return nil, fmt.Errorf("база данных не инициализирована")
	}
	jm, err := search.NewJackettManager(a.library.SQLDB())
	if err != nil {
		a.jackettErr = err
		return nil, fmt.Errorf("Jackett-менеджер не инициализирован: %w", err)
	}
	a.jackett = jm
	a.jackettErr = nil
	return jm, nil
}

// AddJackettSource validates and registers a Jackett / Torznab search endpoint.
func (a *App) AddJackettSource(rawURL, apiKey, name string) (*search.JackettSource, error) {
	a.waitForSources()
	jm, err := a.ensureJackett()
	if err != nil {
		return nil, err
	}
	return jm.AddSource(rawURL, apiKey, name)
}

// ListJackettSources returns all configured Jackett / Torznab endpoints.
func (a *App) ListJackettSources() ([]search.JackettSource, error) {
	a.waitForSources()
	jm, err := a.ensureJackett()
	if err != nil {
		return nil, nil
	}
	return jm.ListSources()
}

// DeleteJackettSource removes a saved Jackett / Torznab endpoint.
func (a *App) DeleteJackettSource(id int64) error {
	a.waitForSources()
	jm, err := a.ensureJackett()
	if err != nil {
		return err
	}
	return jm.DeleteSource(id)
}

// ScrapeSeederResult is returned per-hash by ScrapeSeeders.
type ScrapeSeederResult struct {
	InfoHash  string `json:"infoHash"`
	MagnetURI string `json:"magnetUri"` // original magnet URI passed by caller
	Seeders   int    `json:"seeders"`
	Leechers  int    `json:"leechers"`
	Completed int    `json:"completed"`
}

// ScrapeSeeders fetches real seeder/leecher counts from public UDP trackers
// for the supplied magnet URIs or hex info-hashes.
//
// The call blocks for up to ~3 seconds while trackers are queried in parallel,
// then returns the best result found across all trackers. Already-cached
// results (fresh within 30 min) are returned immediately without re-scraping.
func (a *App) ScrapeSeeders(magnetOrHashes []string) []ScrapeSeederResult {
	if a.scraper == nil || len(magnetOrHashes) == 0 {
		return nil
	}

	publicTrackers := []string{
		"udp://tracker.opentrackr.org:1337",
		"udp://open.stealth.si:80",
		"udp://tracker.openbittorrent.com:6969",
		"udp://exodus.desync.com:6969",
		"udp://tracker.torrent.eu.org:451",
	}

	// Deduplicate and extract hex infohashes; keep original magnet for response.
	type entry struct {
		hex    string
		magnet string
	}
	var entries []entry
	seen := make(map[string]bool)
	for _, raw := range magnetOrHashes {
		h := sources.ExtractInfoHash(raw)
		if h == "" || seen[h] {
			continue
		}
		seen[h] = true
		entries = append(entries, entry{hex: h, magnet: raw})
	}
	if len(entries) == 0 {
		return nil
	}

	hexList := make([]string, len(entries))
	for i, e := range entries {
		hexList[i] = e.hex
	}

	trackerSet := make(map[string]bool)
	for _, t := range publicTrackers {
		trackerSet[t] = true
	}
	for _, raw := range magnetOrHashes {
		for _, tr := range sources.ExtractTrackers(raw) {
			trackerSet[tr] = true
		}
	}
	allTrackers := make([]string, 0, len(trackerSet))
	for t := range trackerSet {
		allTrackers = append(allTrackers, t)
	}

	// Synchronous scrape — blocks until all trackers respond or 2s timeout.
	scraped := a.scraper.ScrapeSync(allTrackers, hexList)

	out := make([]ScrapeSeederResult, 0, len(entries))
	for _, e := range entries {
		r := ScrapeSeederResult{InfoHash: e.hex, MagnetURI: e.magnet}
		if sr, ok := scraped[e.hex]; ok {
			r.Seeders = sr.Seeders
			r.Leechers = sr.Leechers
			r.Completed = sr.Completed
		}
		out = append(out, r)
	}
	return out
}

// LoginRutracker authenticates with Rutracker via username/password and enables Rutracker in search.
func (a *App) LoginRutracker(username, password string) error {
	if err := a.rutracker.Login(username, password); err != nil {
		return err
	}
	a.rebuildSearcher()
	return nil
}

// SetRutrackerCookie authenticates using browser cookies (e.g. bb_data or cf_clearance)
// and enables Rutracker in search.
func (a *App) SetRutrackerCookie(cookie string) error {
	if err := a.rutracker.SetCookie(cookie); err != nil {
		return err
	}
	a.rebuildSearcher()
	return nil
}

// SetRutrackerMirror sets custom mirror (e.g. https://rutracker.net).
func (a *App) SetRutrackerMirror(mirror string) {
	a.rutracker.SetBaseURL(mirror)
}

func (a *App) rebuildSearcher() {
	a.searcher = search.NewMultiSearcher(
		search.NewPirateBaySearcher(),
		search.NewX1337Searcher(),
		a.rutracker,
	)
}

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

// RutrackerStatus returns whether the user is currently logged in to Rutracker.
func (a *App) RutrackerStatus() bool {
	return a.rutracker != nil && a.rutracker.IsLoggedIn()
}

// AddFromResult is kept for compatibility (magnet-only quick add).
func (a *App) AddFromResult(result search.Result) (string, error) {
	pt, err := a.AddFromResultPending(result)
	if err != nil {
		return "", err
	}
	// Auto-download all files
	if err := a.engine.DownloadSelectedFiles(pt.InfoHash, nil); err != nil {
		return "", err
	}
	return pt.InfoHash, nil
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

// ─── Playback ────────────────────────────────────────────────────────────────

// PlayTrack streams and plays a file from a torrent or local disk file.
// SetInitialDeepLink stores a posluchac:// URI passed on cold start.
func (a *App) SetInitialDeepLink(rawURL string) {
	a.deepLinkMu.Lock()
	a.pendingDeepLink = strings.TrimSpace(rawURL)
	a.deepLinkMu.Unlock()
}

// ConsumePendingDeepLink returns and clears any cold-start deep link, then opens it.
func (a *App) ConsumePendingDeepLink() bool {
	a.deepLinkMu.Lock()
	u := a.pendingDeepLink
	a.pendingDeepLink = ""
	a.deepLinkMu.Unlock()
	if u == "" {
		return false
	}
	go func() {
		_ = a.HandleDeepLink(u)
	}()
	return true
}

// BuildShareLink creates a web share URL for a torrent track.
// If infoHash is empty or "local", it attempts to resolve the matching torrent from active/completed downloads.
func (a *App) BuildShareLink(infoHash, filePath, artist, title string) (string, error) {
	resolvedHash := strings.TrimSpace(infoHash)
	resolvedPath := strings.TrimSpace(filePath)

	if (resolvedHash == "" || strings.EqualFold(resolvedHash, "local")) && a.engine != nil {
		if h, p, ok := a.engine.FindTorrentForLocalFile(resolvedPath, a.GetDownloadDir()); ok {
			resolvedHash = h
			resolvedPath = p
			if a.library != nil && a.library.SQLDB() != nil {
				_, _ = a.library.SQLDB().Exec(`UPDATE tracks SET info_hash = ? WHERE file_path = ?`, resolvedHash, filePath)
			}
		}
	}

	return share.BuildWebURL(share.Payload{
		InfoHash: resolvedHash,
		FilePath: resolvedPath,
		Artist:   artist,
		Title:    title,
	})
}

// HandleDeepLink parses a posluchac:// or https:// share URL, streams/caches the single track,
// and notifies the frontend queue.
func (a *App) HandleDeepLink(rawURL string) error {
	payload, err := share.ParseLink(rawURL)
	if err != nil {
		return err
	}
	if a.ctx != nil {
		runtime.EventsEmit(a.ctx, "deeplink:opening", payload)
	}

	targetPath := payload.FilePath
	if err := a.PlayTrack(payload.InfoHash, targetPath); err != nil {
		// Torrent not yet in engine — fetch metadata as pending and retry once
		if a.engine == nil {
			if a.ctx != nil {
				runtime.EventsEmit(a.ctx, "deeplink:error", err.Error())
			}
			return err
		}
		magnet := "magnet:?xt=urn:btih:" + payload.InfoHash
		_, files, addErr := a.engine.AddMagnetPending(magnet)
		if addErr != nil {
			if a.ctx != nil {
				runtime.EventsEmit(a.ctx, "deeplink:error", addErr.Error())
			}
			return addErr
		}
		targetBase := filepath.Base(payload.FilePath)
		for _, f := range files {
			if f.Path == payload.FilePath || filepath.Base(f.Path) == targetBase {
				targetPath = f.Path
				break
			}
		}
		if playErr := a.PlayTrack(payload.InfoHash, targetPath); playErr != nil {
			if a.ctx != nil {
				runtime.EventsEmit(a.ctx, "deeplink:error", playErr.Error())
			}
			return playErr
		}
	}

	if a.ctx != nil {
		runtime.EventsEmit(a.ctx, "deeplink:opened", map[string]string{
			"infoHash": payload.InfoHash,
			"filePath": targetPath,
			"fileName": filepath.Base(targetPath),
			"artist":   payload.Artist,
			"title":    payload.Title,
		})
	}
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

func (a *App) openAndLoadTrack(infoHash, filePath string, paused bool, positionSec float64) error {
	var r io.ReadSeekCloser
	var err error

	// Check if this file already exists locally on disk in Music/TorrentPlayer
	diskPath := filePath
	if !filepath.IsAbs(diskPath) {
		diskPath = filepath.Join(a.GetDownloadDir(), filePath)
	}

	if fi, statErr := os.Stat(diskPath); statErr == nil && !fi.IsDir() && fi.Size() > 0 {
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
	if a.library != nil {
		if t, err := a.library.GetTrackByPath(diskPath); err == nil && t != nil {
			coverPath = t.CoverPath
			title = t.Title
			artist = t.Artist
			album = t.Album
		} else if t, err := a.library.GetTrackByPath(filePath); err == nil && t != nil {
			coverPath = t.CoverPath
			title = t.Title
			artist = t.Artist
			album = t.Album
		}
	}
	if (title == "" || artist == "") && diskPath != "" {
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

	if coverPath == "" {
		coverPath = findCoverInDir(filepath.Dir(diskPath))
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
	a.player.Stop()
	if a.discord != nil {
		a.discord.ClearActivity()
	}
}

// GetDiscordRPCEnabled returns true if Discord Rich Presence is enabled.
func (a *App) GetDiscordRPCEnabled() bool {
	if a.discord == nil {
		return false
	}
	return a.discord.IsEnabled()
}

// GetAutoStart returns true if Windows startup autostart is enabled.
func (a *App) GetAutoStart() bool {
	return getAutoStartEnabled()
}

// SetAutoStart enables or disables Windows startup autostart.
func (a *App) SetAutoStart(enabled bool) error {
	return setAutoStartEnabled(enabled)
}

// SetDiscordRPCEnabled enables or disables Discord Rich Presence and saves the preference.
func (a *App) SetDiscordRPCEnabled(enabled bool) error {
	if a.discord != nil {
		a.discord.SetEnabled(enabled)
	}
	if a.library != nil && a.library.SQLDB() != nil {
		val := "1"
		if !enabled {
			val = "0"
		}
		_, _ = a.library.SQLDB().Exec(`
			INSERT INTO app_settings (key, value) VALUES ('discord_rpc_enabled', ?)
			ON CONFLICT(key) DO UPDATE SET value = excluded.value`, val)
	}
	if enabled {
		st := a.player.Status()
		if st.State == audio.StatePlaying && st.Track != nil {
			go a.updateDiscordActivity(st.Track, st.PositionSec, st.DurationSec)
		}
	}
	return nil
}

func (a *App) updateDiscordActivity(track *audio.TrackInfo, pos, dur float64) {
	if a.discord == nil || track == nil {
		return
	}
	_ = a.discord.SetActivity(discord.TrackActivity{
		Title:       track.Title,
		Artist:      track.Artist,
		Album:       track.Album,
		CoverURL:    track.CoverPath,
		PositionSec: pos,
		DurationSec: dur,
	})
}

// SeekTo seeks to the given position in seconds.
func (a *App) SeekTo(seconds float64) error {
	err := a.player.SeekTo(seconds)
	if err == nil {
		st := a.player.Status()
		if a.discord != nil && st.State == audio.StatePlaying && st.Track != nil {
			go a.updateDiscordActivity(st.Track, seconds, st.DurationSec)
		}
	}
	return err
}

// SetVolume sets volume in [0.0, 1.0].
func (a *App) SetVolume(v float64) { a.player.SetVolume(v) }

// GetStatus returns the current playback status.
func (a *App) GetStatus() audio.Status { return a.player.Status() }

// ─── Library ─────────────────────────────────────────────────────────────────

// GetLibrary returns all tracks in the library.
func (a *App) GetLibrary() ([]library.Track, error) {
	return a.library.GetAllTracks()
}

// SearchLibrary searches the local library.
func (a *App) SearchLibrary(query string) ([]library.Track, error) {
	return a.library.SearchTracks(query)
}

// GetFavourites returns all favourite tracks.
func (a *App) GetFavourites() ([]library.Track, error) {
	return a.library.GetFavourites()
}

// ToggleFavourite flips the favourite flag for a track.
func (a *App) ToggleFavourite(trackID int64) error {
	return a.library.ToggleFavourite(trackID)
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
	st := a.player.Status()
	if st.Track != nil && (st.Track.FilePath == track.FilePath || st.Track.FileName == track.FileName) {
		st.Track.Title = title
		st.Track.Artist = artist
		st.Track.Album = album
		if a.discord != nil && st.State == audio.StatePlaying {
			go a.updateDiscordActivity(st.Track, st.PositionSec, st.DurationSec)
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
	st := a.player.Status()
	if st.Track == nil || a.library == nil {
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

// SaveCurrentStreamedTrack completely downloads the currently streamed torrent track,
// exports it to the music directory, and registers it in the library.
func (a *App) SaveCurrentStreamedTrack() (*library.Track, error) {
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

// ─── Playlists ────────────────────────────────────────────────────────────────

// CreatePlaylist creates a new playlist.
func (a *App) CreatePlaylist(name string) (int64, error) {
	return a.library.CreatePlaylist(name)
}

// ListPlaylists returns all playlists.
func (a *App) ListPlaylists() ([]library.Playlist, error) {
	return a.library.ListPlaylists()
}

// GetPlaylistTracks returns tracks in a playlist.
func (a *App) GetPlaylistTracks(playlistID int64) ([]library.Track, error) {
	return a.library.GetPlaylistTracks(playlistID)
}

// AddToPlaylist adds a track to a playlist.
func (a *App) AddToPlaylist(playlistID, trackID int64, position int) error {
	return a.library.AddToPlaylist(playlistID, trackID, position)
}

// DeletePlaylist removes a playlist.
func (a *App) DeletePlaylist(playlistID int64) error {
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

// ─── Files and Folders ────────────────────────────────────────────────────────

// GetDownloadDir returns the music downloads folder path.
func (a *App) GetDownloadDir() string {
	a.downloadDirMu.RLock()
	defer a.downloadDirMu.RUnlock()
	return a.downloadDir
}

// GetDefaultDownloadDir returns the built-in default music downloads folder path.
func (a *App) GetDefaultDownloadDir() string {
	return a.defaultDlDir
}

// ChooseDownloadDirDialog opens the system directory picker to select a new download folder.
func (a *App) ChooseDownloadDirDialog() (string, error) {
	opts := runtime.OpenDialogOptions{
		Title: "Выберите папку для загрузок / Select Download Folder",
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
	cleaned := filepath.Clean(strings.TrimSpace(dir))
	if cleaned == "" || cleaned == "." {
		return "", fmt.Errorf("invalid download directory")
	}
	if err := os.MkdirAll(cleaned, 0o755); err != nil {
		return "", fmt.Errorf("cannot create directory: %w", err)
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

	logger.Info("app", "downloadDir updated to %s", cleaned)
	go func() {
		_, _ = a.ScanLibrary()
	}()
	return cleaned, nil
}

// ResetDownloadDir restores the download folder to the default Music/Posluchac directory.
func (a *App) ResetDownloadDir() (string, error) {
	return a.SetDownloadDir(a.defaultDlDir)
}

// OpenDownloadFolder opens the music downloads folder in Windows Explorer.
func (a *App) OpenDownloadFolder() error {
	dlDir := a.GetDownloadDir()
	_ = os.MkdirAll(dlDir, 0o755)
	return exec.Command("explorer", dlDir).Start()
}

// OpenFileInFolder opens Explorer and highlights the downloaded file.
func (a *App) OpenFileInFolder(infoHash, filePath string) error {
	if a.engine != nil {
		fullPath := a.engine.GetFileDiskPath(infoHash, filePath)
		if fullPath != "" {
			if _, err := os.Stat(fullPath); err == nil {
				return exec.Command("explorer", "/select,", fullPath).Start()
			}
		}
	}
	return a.OpenDownloadFolder()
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
	status := a.player.Status()
	if status.Track != nil && (status.Track.FilePath == track.FilePath || status.Track.FileName == track.FileName) {
		a.player.Stop()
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
func (a *App) ChooseLibraryFolderDialog() (string, error) {
	return runtime.OpenDirectoryDialog(a.ctx, runtime.OpenDialogOptions{
		Title: "Выберите папку с музыкой / Select Music Folder",
	})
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

// ─── Auto-Updater ────────────────────────────────────────────────────────────

// GetAppVersion returns the current application version.
func (a *App) GetAppVersion() string {
	return updater.CurrentVersion
}

// GetBetaUpdatesEnabled returns true if pre-release (beta) updates are enabled.
func (a *App) GetBetaUpdatesEnabled() bool {
	if a.library == nil || a.library.SQLDB() == nil {
		return false
	}
	var val string
	if err := a.library.SQLDB().QueryRow(`SELECT value FROM app_settings WHERE key = 'beta_updates_enabled'`).Scan(&val); err == nil {
		return val == "1" || val == "true"
	}
	return false
}

// SetBetaUpdatesEnabled saves whether pre-release (beta) updates should be checked.
func (a *App) SetBetaUpdatesEnabled(enabled bool) error {
	if a.library == nil || a.library.SQLDB() == nil {
		return fmt.Errorf("database not initialized")
	}
	val := "0"
	if enabled {
		val = "1"
	}
	_, err := a.library.SQLDB().Exec(`
		INSERT INTO app_settings (key, value) VALUES ('beta_updates_enabled', ?)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value`, val)
	return err
}

// CheckForUpdates checks GitHub Releases for new versions of Posluchac.
func (a *App) CheckForUpdates() (*updater.UpdateInfo, error) {
	return updater.CheckForUpdatesWithChannel(a.GetBetaUpdatesEnabled())
}

// ApplyUpdate downloads the new version executable and restarts Posluchac.
func (a *App) ApplyUpdate(downloadURL string) error {
	return updater.ApplyUpdate(downloadURL)
}

// OpenExternalURL opens a URL in the user's default browser.
func (a *App) OpenExternalURL(url string) error {
	return updater.OpenURL(url)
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

// ─── LAN Remote & Sync Server ────────────────────────────────────────────────

// EmitMediaAction dispatches a media control event to the frontend player store.
func (a *App) EmitMediaAction(action string) {
	if a.ctx != nil {
		runtime.EventsEmit(a.ctx, action)
	}
}

// GetTrack returns a single library track by ID.
func (a *App) GetTrack(trackID int64) (*library.Track, error) {
	if a.library == nil {
		return nil, fmt.Errorf("library not initialized")
	}
	return a.library.GetTrack(trackID)
}

// GetVersion returns the current application version string.
func (a *App) GetVersion() string {
	return updater.CurrentVersion
}

// GetLANServerInfo returns the current LAN server status, port, PIN, and local IP addresses.
func (a *App) GetLANServerInfo() lan.Info {
	if a.lanServer == nil {
		return lan.Info{Port: lan.DefaultPort}
	}
	return a.lanServer.Info()
}

// SetLANServerEnabled starts or stops the LAN server and persists the preference.
func (a *App) SetLANServerEnabled(enabled bool) (lan.Info, error) {
	if a.lanServer == nil {
		return lan.Info{Port: lan.DefaultPort}, fmt.Errorf("lan server not initialized")
	}
	if enabled {
		if err := a.lanServer.Start(); err != nil {
			return a.lanServer.Info(), err
		}
	} else {
		a.lanServer.Stop()
	}
	if a.library != nil && a.library.SQLDB() != nil {
		val := "0"
		if enabled {
			val = "1"
		}
		_, _ = a.library.SQLDB().Exec(`
			INSERT INTO app_settings (key, value) VALUES ('lan_server_enabled', ?)
			ON CONFLICT(key) DO UPDATE SET value = excluded.value`, val)
	}
	return a.lanServer.Info(), nil
}

// RegenerateLANPin generates a new 4-digit PIN for LAN authentication and persists it.
func (a *App) RegenerateLANPin() (lan.Info, error) {
	if a.lanServer == nil {
		return lan.Info{Port: lan.DefaultPort}, fmt.Errorf("lan server not initialized")
	}
	pin := lan.GeneratePin()
	a.lanServer.SetPin(pin)
	if a.library != nil && a.library.SQLDB() != nil {
		_, _ = a.library.SQLDB().Exec(`
			INSERT INTO app_settings (key, value) VALUES ('lan_server_pin', ?)
			ON CONFLICT(key) DO UPDATE SET value = excluded.value`, pin)
	}
	return a.lanServer.Info(), nil
}

// ─── Dev Mode & Diagnostic Logging ───────────────────────────────────────────

// IsDevMode returns true when Posluchac was launched with --dev (or enabled in-session).
func (a *App) IsDevMode() bool {
	return a.devMode
}

// SetDevMode enables or disables Dev Mode (verbose logging and Dev UI).
func (a *App) SetDevMode(enabled bool) {
	a.devMode = enabled
	logger.SetDevMode(enabled)
	if a.ctx != nil {
		runtime.EventsEmit(a.ctx, "devmode:changed", enabled)
	}
}

// GetLogs returns up to limit most recent log entries from the ring buffer.
func (a *App) GetLogs(limit int) []logger.Entry {
	return logger.Entries(limit)
}

// ClearLogs clears the in-memory log buffer and truncates posluchac.log.
func (a *App) ClearLogs() error {
	return logger.Clear()
}

// OpenLogsFolder opens the directory containing posluchac.log in Windows Explorer.
func (a *App) OpenLogsFolder() error {
	dir := logger.Dir()
	if dir == "" {
		dir = filepath.Join(a.dataDir, "logs")
	}
	_ = os.MkdirAll(dir, 0o755)
	return exec.Command("explorer", dir).Start()
}

// LogFrontend forwards unhandled JS/Vue errors and diagnostics into the unified logger.
func (a *App) LogFrontend(level, scope, message string) {
	msg := strings.TrimSpace(message)
	if msg == "" {
		return
	}
	sc := "ui"
	if strings.TrimSpace(scope) != "" {
		sc = "ui:" + strings.TrimSpace(scope)
	}
	switch strings.ToUpper(strings.TrimSpace(level)) {
	case logger.LevelError:
		logger.Error(sc, "%s", msg)
	case logger.LevelWarn:
		logger.Warn(sc, "%s", msg)
	case logger.LevelDebug:
		logger.Debug(sc, "%s", msg)
	default:
		logger.Info(sc, "%s", msg)
	}
}

// ExportDiagnosticReport builds a shareable diagnostic summary (system info, speed/cache limits,
// live BitTorrent peer diagnostics, and recent sanitized logs).
func (a *App) ExportDiagnosticReport() string {
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("Posluchac v%s (%s/%s)\n", updater.CurrentVersion, goruntime.GOOS, goruntime.GOARCH))
	sb.WriteString(fmt.Sprintf("Generated: %s | DevMode: %v | Verbose: %v\n", time.Now().Format(time.RFC3339), a.devMode, logger.IsDevMode()))
	sb.WriteString(fmt.Sprintf("DataDir: %s | DownloadDir: %s\n", a.dataDir, a.GetDownloadDir()))

	if a.engine != nil {
		dl, ul := a.engine.GetSpeedLimits()
		cs := a.engine.GetCacheStats()
		sb.WriteString(fmt.Sprintf("SpeedLimits: dl=%d KB/s, ul=%d KB/s | Cache: %d bytes (limit=%d MB)\n",
			dl, ul, cs.SizeBytes, cs.LimitMB))
	}
	if a.jackett != nil {
		if jList, err := a.jackett.ListSources(); err == nil {
			sb.WriteString(fmt.Sprintf("JackettSources: %d\n", len(jList)))
			for _, js := range jList {
				sb.WriteString(fmt.Sprintf("  - %s: %s\n", js.Name, js.URL))
			}
		}
	}
	if a.engine != nil {
		sb.WriteString("\n=== Torrent Client Status ===\n")
		sb.WriteString(a.engine.DiagnosticStatus())
		sb.WriteString("\n")
	}

	sb.WriteString("\n=== Recent Logs ===\n")
	for _, entry := range logger.Entries(400) {
		sb.WriteString(fmt.Sprintf("%s [%s] [%s] %s\n", entry.Timestamp, entry.Level, entry.Scope, entry.Message))
	}
	return logger.SanitizeSecrets(sb.String())
}
