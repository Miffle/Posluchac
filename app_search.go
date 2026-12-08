package main

import (
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/anacrolix/torrent/metainfo"
	"github.com/user/torrent-player/internal/logger"
	"github.com/user/torrent-player/internal/search"
	"github.com/user/torrent-player/internal/sources"
)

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
	if a.rutracker == nil {
		return fmt.Errorf("rutracker searcher not initialized")
	}
	if err := a.rutracker.Login(username, password); err != nil {
		return err
	}
	a.rebuildSearcher()
	return nil
}

// SetRutrackerCookie authenticates using browser cookies (e.g. bb_data or cf_clearance)
// and enables Rutracker in search.
func (a *App) SetRutrackerCookie(cookie string) error {
	if a.rutracker == nil {
		return fmt.Errorf("rutracker searcher not initialized")
	}
	if err := a.rutracker.SetCookie(cookie); err != nil {
		return err
	}
	a.rebuildSearcher()
	return nil
}

// SetRutrackerMirror sets custom mirror (e.g. https://rutracker.net).
func (a *App) SetRutrackerMirror(mirror string) {
	if a.rutracker != nil {
		a.rutracker.SetBaseURL(mirror)
	}
}

// RutrackerStatus returns whether the user is currently logged in to Rutracker.
func (a *App) RutrackerStatus() bool {
	return a.rutracker != nil && a.rutracker.IsLoggedIn()
}

func (a *App) rebuildSearcher() {
	a.searcher = search.NewMultiSearcher(
		search.NewPirateBaySearcher(),
		search.NewX1337Searcher(),
		a.rutracker,
	)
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
