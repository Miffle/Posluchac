package search

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/user/torrent-player/internal/logger"
)

const (
	jackettCapsTimeout     = 8 * time.Second
	jackettSearchTimeout   = 10 * time.Second
	jackettDownloadTimeout = 20 * time.Second
	jackettMaxResponseSize = 10 * 1024 * 1024 // 10 MB
)

// JackettSource represents a user-configured Jackett / Torznab endpoint stored in SQLite.
type JackettSource struct {
	ID        int64     `json:"id"`
	Name      string    `json:"name"`
	URL       string    `json:"url"` // Masked URL safe for display in UI
	CreatedAt time.Time `json:"createdAt"`

	rawURL string // Full Torznab endpoint including apikey
}

// JackettManager manages persisted Jackett/Torznab search endpoints and executes concurrent searches.
type JackettManager struct {
	db     *sql.DB
	client *http.Client
	mu     sync.RWMutex
}

// NewJackettManager initializes the jackett_sources table in SQLite and returns a manager.
func NewJackettManager(db *sql.DB) (*JackettManager, error) {
	if db == nil {
		return nil, fmt.Errorf("nil database")
	}
	jm := &JackettManager{
		db: db,
		client: &http.Client{
			Timeout: jackettSearchTimeout,
		},
	}
	if err := jm.initSchema(); err != nil {
		return nil, err
	}
	return jm, nil
}

func (jm *JackettManager) initSchema() error {
	_, err := jm.db.Exec(`
		CREATE TABLE IF NOT EXISTS jackett_sources (
			id         INTEGER PRIMARY KEY AUTOINCREMENT,
			name       TEXT NOT NULL,
			url        TEXT NOT NULL UNIQUE,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP
		);
	`)
	return err
}

// AddSource validates, probes (via t=caps), and saves a Jackett/Torznab feed URL.
func (jm *JackettManager) AddSource(rawURL, apiKey, customName string) (*JackettSource, error) {
	endpointURL, inferredName, err := NormalizeJackettURL(rawURL, apiKey)
	if err != nil {
		return nil, err
	}

	serverTitle, err := jm.verifyCaps(endpointURL)
	if err != nil {
		logger.Warn("jackett", "AddSource verifyCaps failed for %s: %v", endpointURL, err)
		return nil, err
	}
	logger.Info("jackett", "AddSource verified %s (server=%q)", endpointURL, serverTitle)

	name := strings.TrimSpace(customName)
	if name == "" {
		if inferredName != "" {
			name = inferredName
		} else if serverTitle != "" {
			name = serverTitle
		} else {
			name = "Jackett"
		}
	}

	jm.mu.Lock()
	defer jm.mu.Unlock()

	_, err = jm.db.Exec(`
		INSERT INTO jackett_sources (name, url)
		VALUES (?, ?)
		ON CONFLICT(url) DO UPDATE SET name = excluded.name
	`, name, endpointURL)
	if err != nil {
		return nil, fmt.Errorf("save jackett source: %w", err)
	}

	var src JackettSource
	var raw string
	err = jm.db.QueryRow(`SELECT id, name, url, created_at FROM jackett_sources WHERE url = ?`, endpointURL).
		Scan(&src.ID, &src.Name, &raw, &src.CreatedAt)
	if err != nil {
		return nil, err
	}
	src.rawURL = raw
	src.URL = MaskJackettURL(raw)
	return &src, nil
}

// ListSources returns all saved Jackett sources with masked API keys.
func (jm *JackettManager) ListSources() ([]JackettSource, error) {
	jm.mu.RLock()
	defer jm.mu.RUnlock()

	rows, err := jm.db.Query(`SELECT id, name, url, created_at FROM jackett_sources ORDER BY id ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []JackettSource
	for rows.Next() {
		var s JackettSource
		var raw string
		if err := rows.Scan(&s.ID, &s.Name, &raw, &s.CreatedAt); err != nil {
			return nil, err
		}
		s.rawURL = raw
		s.URL = MaskJackettURL(raw)
		out = append(out, s)
	}
	return out, rows.Err()
}

// DeleteSource removes a configured Jackett source by ID.
func (jm *JackettManager) DeleteSource(id int64) error {
	jm.mu.Lock()
	defer jm.mu.Unlock()
	_, err := jm.db.Exec(`DELETE FROM jackett_sources WHERE id = ?`, id)
	return err
}

func (jm *JackettManager) listRawSources() []JackettSource {
	jm.mu.RLock()
	defer jm.mu.RUnlock()

	rows, err := jm.db.Query(`SELECT id, name, url, created_at FROM jackett_sources ORDER BY id ASC`)
	if err != nil {
		return nil
	}
	defer rows.Close()

	var out []JackettSource
	for rows.Next() {
		var s JackettSource
		if err := rows.Scan(&s.ID, &s.Name, &s.rawURL, &s.CreatedAt); err != nil {
			continue
		}
		s.URL = MaskJackettURL(s.rawURL)
		out = append(out, s)
	}
	return out
}

// SearchAll fans out the search query to all configured Jackett endpoints concurrently.
func (jm *JackettManager) SearchAll(ctx context.Context, query string, limit int) []Result {
	sources := jm.listRawSources()
	if len(sources) == 0 || strings.TrimSpace(query) == "" {
		return nil
	}
	if limit <= 0 {
		limit = 40
	}

	searchCtx, cancel := context.WithTimeout(ctx, jackettSearchTimeout)
	defer cancel()

	type partial struct {
		results []Result
	}
	ch := make(chan partial, len(sources))

	for _, src := range sources {
		go func(s JackettSource) {
			res, err := jm.searchSource(searchCtx, s, query, limit)
			if err != nil {
				ch <- partial{}
				return
			}
			ch <- partial{results: res}
		}(src)
	}

	var all []Result
	for range sources {
		p := <-ch
		all = append(all, p.results...)
	}

	sortBySeederDesc(all)
	return all
}

// NormalizeJackettURL normalizes user input (full Torznab Feed URL, indexer API URL, or base Jackett server URL)
// into a clean Torznab API endpoint and derives a friendly default display name.
func NormalizeJackettURL(rawURL, apiKey string) (endpointURL string, inferredName string, err error) {
	trimmed := strings.TrimSpace(rawURL)
	if trimmed == "" {
		return "", "", fmt.Errorf("укажите ссылку на Jackett")
	}

	lower := strings.ToLower(trimmed)
	if !strings.HasPrefix(lower, "http://") && !strings.HasPrefix(lower, "https://") {
		trimmed = "http://" + trimmed
	}

	u, err := url.Parse(trimmed)
	if err != nil || u.Host == "" {
		return "", "", fmt.Errorf("некорректный URL Jackett")
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return "", "", fmt.Errorf("поддерживаются только http:// и https:// ссылки")
	}
	u.Fragment = ""

	// Normalize common Jackett UI / API path variations to Torznab /api endpoint
	p := strings.TrimRight(u.Path, "/")
	pLower := strings.ToLower(p)
	switch {
	case p == "" || pLower == "/ui" || pLower == "/ui/dashboard":
		u.Path = "/api/v2.0/indexers/all/results/torznab/api"
	case strings.HasSuffix(pLower, "/ui/dashboard"):
		prefix := p[:len(p)-len("/UI/Dashboard")]
		u.Path = prefix + "/api/v2.0/indexers/all/results/torznab/api"
	case strings.HasSuffix(pLower, "/torznab"):
		u.Path = p + "/api"
	case strings.Contains(pLower, "/api/v2.0/indexers/") && strings.HasSuffix(pLower, "/results"):
		u.Path = p + "/torznab/api"
	}

	// Normalize query parameters: keep apikey & optional cat, strip one-off test params
	rawQuery := u.Query()
	cleanQuery := url.Values{}

	var keyFromURL string
	for k, vals := range rawQuery {
		if len(vals) == 0 {
			continue
		}
		switch strings.ToLower(k) {
		case "apikey", "api_key":
			if v := strings.TrimSpace(vals[0]); v != "" {
				keyFromURL = v
			}
		case "cat":
			if v := strings.TrimSpace(vals[0]); v != "" {
				cleanQuery.Set("cat", v)
			}
		case "t", "q", "limit", "offset", "extended":
			// Strip ephemeral Torznab query args
		default:
			cleanQuery.Set(k, vals[0])
		}
	}

	if k := strings.TrimSpace(apiKey); k != "" {
		cleanQuery.Set("apikey", k)
	} else if keyFromURL != "" {
		cleanQuery.Set("apikey", keyFromURL)
	}

	u.RawQuery = cleanQuery.Encode()
	inferredName = inferJackettName(u.Path)
	return u.String(), inferredName, nil
}

func inferJackettName(urlPath string) string {
	const marker = "/indexers/"
	lower := strings.ToLower(urlPath)
	idx := strings.Index(lower, marker)
	if idx == -1 {
		return ""
	}
	rest := urlPath[idx+len(marker):]
	seg, _, _ := strings.Cut(rest, "/")
	seg = strings.TrimSpace(seg)
	if seg == "" || strings.EqualFold(seg, "all") {
		return "Jackett"
	}
	return "Jackett · " + seg
}

// MaskJackettURL hides the apikey parameter for safe UI display.
func MaskJackettURL(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil {
		return rawURL
	}
	q := u.Query()
	if key := q.Get("apikey"); key != "" {
		if len(key) > 4 {
			q.Set("apikey", "••••"+key[len(key)-4:])
		} else {
			q.Set("apikey", "••••")
		}
		// Keep mask readable without percent-encoding bullets into %E2%80%A2
		u.RawQuery = strings.ReplaceAll(q.Encode(), "%E2%80%A2", "•")
	}
	return u.String()
}

func (jm *JackettManager) verifyCaps(endpointURL string) (string, error) {
	u, err := url.Parse(endpointURL)
	if err != nil {
		return "", err
	}
	q := u.Query()
	q.Set("t", "caps")
	u.RawQuery = q.Encode()

	ctx, cancel := context.WithTimeout(context.Background(), jackettCapsTimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "Posluchac/1.8 (Torznab)")

	resp, err := jm.client.Do(req)
	if err != nil {
		return "", fmt.Errorf("не удалось подключиться к Jackett: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, jackettMaxResponseSize))
	if err != nil {
		return "", fmt.Errorf("ошибка чтения ответа Jackett: %w", err)
	}

	if errMsg := parseTorznabError(body); errMsg != "" {
		return "", fmt.Errorf("Jackett: %s", errMsg)
	}
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return "", fmt.Errorf("Jackett отклонил запрос (%d): проверьте API Key", resp.StatusCode)
	}
	if resp.StatusCode >= 400 {
		return "", fmt.Errorf("Jackett вернул HTTP %d", resp.StatusCode)
	}

	var caps torznabCaps
	if err := xml.Unmarshal(body, &caps); err != nil {
		trimmed := strings.TrimSpace(string(body))
		if strings.HasPrefix(strings.ToLower(trimmed), "<!doctype") || strings.HasPrefix(strings.ToLower(trimmed), "<html") {
			return "", fmt.Errorf("получен HTML вместо Torznab XML — проверьте путь /torznab/api и API Key")
		}
		return "", fmt.Errorf("некорректный Torznab ответ: %w", err)
	}

	return strings.TrimSpace(caps.Server.Title), nil
}

func (jm *JackettManager) searchSource(ctx context.Context, src JackettSource, query string, limit int) ([]Result, error) {
	u, err := url.Parse(src.rawURL)
	if err != nil {
		return nil, err
	}

	q := u.Query()
	hasExplicitCat := q.Has("cat")
	catVal := strings.TrimSpace(q.Get("cat"))

	applyCat := true
	if hasExplicitCat && (catVal == "" || catVal == "0" || strings.EqualFold(catVal, "all")) {
		q.Del("cat")
		applyCat = false
	} else if !hasExplicitCat {
		// Standard Torznab Audio category (3000)
		q.Set("cat", "3000")
	}

	res, errCode, err := jm.executeTorznabSearch(ctx, u, q, query, limit, src.Name)
	if err != nil && !hasExplicitCat && applyCat && isCategoryError(errCode, err.Error()) {
		logger.Debug("jackett", "indexer %q rejected cat=3000 (%s), retrying without cat", src.Name, errCode)
		// Retry without cat filter if a custom indexer rejects cat=3000
		q.Del("cat")
		res, _, err = jm.executeTorznabSearch(ctx, u, q, query, limit, src.Name)
	}
	if err != nil {
		logger.Warn("jackett", "search %q on %s failed: %v", query, src.URL, err)
	} else {
		logger.Debug("jackett", "search %q on %s returned %d results", query, src.URL, len(res))
	}
	return res, err
}

func (jm *JackettManager) executeTorznabSearch(
	ctx context.Context,
	baseURL *url.URL,
	params url.Values,
	query string,
	limit int,
	sourceName string,
) ([]Result, string, error) {
	u := *baseURL
	q := cloneValues(params)
	q.Set("t", "search")
	q.Set("q", query)
	if limit > 0 {
		q.Set("limit", strconv.Itoa(limit))
	}
	u.RawQuery = q.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, "", err
	}
	req.Header.Set("User-Agent", "Posluchac/1.8 (Torznab)")

	resp, err := jm.client.Do(req)
	if err != nil {
		return nil, "", err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, jackettMaxResponseSize))
	if err != nil {
		return nil, "", err
	}

	if code, desc := parseTorznabErrorDetails(body); desc != "" || code != "" {
		return nil, code, fmt.Errorf("%s", desc)
	}
	if resp.StatusCode >= 400 {
		return nil, strconv.Itoa(resp.StatusCode), fmt.Errorf("HTTP %d", resp.StatusCode)
	}

	results, err := parseTorznabRSS(body, sourceName)
	if err != nil {
		return nil, "", err
	}
	return results, "", nil
}

func cloneValues(in url.Values) url.Values {
	out := make(url.Values, len(in))
	for k, v := range in {
		cp := make([]string, len(v))
		copy(cp, v)
		out[k] = cp
	}
	return out
}

func isCategoryError(code, msg string) bool {
	if code == "201" || code == "202" || code == "203" {
		return true
	}
	lower := strings.ToLower(msg)
	return strings.Contains(lower, "category") || strings.Contains(lower, "incorrect parameter")
}

// parseTorznabRSS parses Torznab/Newznab XML search responses into Posluchac search.Result items.
func parseTorznabRSS(data []byte, defaultSourceName string) ([]Result, error) {
	var rss torznabRSS
	if err := xml.Unmarshal(data, &rss); err != nil {
		return nil, err
	}

	out := make([]Result, 0, len(rss.Channel.Items))
	for _, item := range rss.Channel.Items {
		title := strings.TrimSpace(item.Title)
		if title == "" {
			continue
		}

		var magnetURI, infoHash, torrentURL string
		var seeders, leechers, peers int
		var attrSize int64

		for _, attr := range item.Attrs {
			val := strings.TrimSpace(attr.Value)
			switch strings.ToLower(strings.TrimSpace(attr.Name)) {
			case "magneturl":
				if strings.HasPrefix(strings.ToLower(val), "magnet:") {
					magnetURI = val
				}
			case "infohash":
				infoHash = strings.ToLower(val)
			case "seeders":
				seeders, _ = strconv.Atoi(val)
			case "leechers":
				leechers, _ = strconv.Atoi(val)
			case "peers":
				peers, _ = strconv.Atoi(val)
			case "size":
				if attrSize <= 0 {
					attrSize, _ = strconv.ParseInt(val, 10, 64)
				}
			}
		}

		// Check standard RSS link / enclosure / guid for magnet or .torrent URL
		candidates := []string{
			strings.TrimSpace(item.Enclosure.URL),
			strings.TrimSpace(item.Link),
			strings.TrimSpace(item.GUID),
		}
		for _, c := range candidates {
			if c == "" {
				continue
			}
			cl := strings.ToLower(c)
			if magnetURI == "" && strings.HasPrefix(cl, "magnet:") {
				magnetURI = c
			} else if torrentURL == "" && (strings.HasPrefix(cl, "http://") || strings.HasPrefix(cl, "https://")) {
				torrentURL = c
			}
		}

		if magnetURI == "" && torrentURL == "" && infoHash != "" {
			magnetURI = "magnet:?xt=urn:btih:" + infoHash + "&dn=" + url.QueryEscape(title)
		}
		if magnetURI == "" && torrentURL == "" {
			continue
		}

		if leechers == 0 && peers > seeders {
			leechers = peers - seeders
		}

		sizeBytes, _ := strconv.ParseInt(strings.TrimSpace(item.Size), 10, 64)
		if sizeBytes <= 0 {
			sizeBytes, _ = strconv.ParseInt(strings.TrimSpace(item.Enclosure.Length), 10, 64)
		}
		if sizeBytes <= 0 {
			sizeBytes = attrSize
		}
		sizeStr := "—"
		if sizeBytes > 0 {
			sizeStr = formatSize(sizeBytes)
		}

		srcLabel := formatJackettSourceLabel(item.Indexer.Name, defaultSourceName)
		catLabel := formatTorznabCategory(item.Categories)

		out = append(out, Result{
			Title:      title,
			MagnetURI:  magnetURI,
			TorrentURL: torrentURL,
			Seeders:    seeders,
			Leechers:   leechers,
			Size:       sizeStr,
			Source:     srcLabel,
			Category:   catLabel,
			InfoHash:   infoHash,
		})
	}
	return out, nil
}

func formatJackettSourceLabel(indexerName, defaultSourceName string) string {
	idx := strings.TrimSpace(indexerName)
	def := strings.TrimSpace(defaultSourceName)
	if idx != "" {
		if strings.HasPrefix(strings.ToLower(idx), "jackett") {
			return idx
		}
		return "Jackett · " + idx
	}
	if def != "" {
		return def
	}
	return "Jackett"
}

func formatTorznabCategory(cats []string) string {
	for _, raw := range cats {
		c := strings.TrimSpace(raw)
		switch c {
		case "3040":
			return "Lossless"
		case "3010":
			return "MP3"
		case "3030":
			return "Audiobook"
		}
	}
	for _, raw := range cats {
		c := strings.TrimSpace(raw)
		if c == "" {
			continue
		}
		if _, err := strconv.Atoi(c); err != nil {
			return c
		}
	}
	return "Audio"
}

func parseTorznabError(body []byte) string {
	_, desc := parseTorznabErrorDetails(body)
	return desc
}

func parseTorznabErrorDetails(body []byte) (string, string) {
	var e torznabError
	if err := xml.Unmarshal(bytes.TrimSpace(body), &e); err == nil && e.XMLName.Local == "error" {
		if e.Description != "" {
			return e.Code, e.Description
		}
		if e.Code != "" {
			return e.Code, "error code " + e.Code
		}
	}
	return "", ""
}

type errMagnetRedirect struct {
	magnetURI string
}

func (e errMagnetRedirect) Error() string {
	return "redirect to magnet"
}

// ResolveTorrentURL fetches a Jackett/HTTP .torrent download URL.
// Many Jackett indexers respond with an HTTP 302 redirect to a magnet: URI;
// this method captures magnet redirects without failing, or returns raw .torrent bytes.
func ResolveTorrentURL(ctx context.Context, rawURL string) (magnetURI string, torrentData []byte, err error) {
	trimmed := strings.TrimSpace(rawURL)
	if trimmed == "" {
		return "", nil, fmt.Errorf("empty torrent URL")
	}
	if strings.HasPrefix(strings.ToLower(trimmed), "magnet:") {
		return trimmed, nil, nil
	}

	client := &http.Client{
		Timeout: jackettDownloadTimeout,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if strings.EqualFold(req.URL.Scheme, "magnet") {
				return errMagnetRedirect{magnetURI: req.URL.String()}
			}
			if len(via) >= 10 {
				return fmt.Errorf("too many redirects")
			}
			return nil
		},
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, trimmed, nil)
	if err != nil {
		return "", nil, err
	}
	req.Header.Set("User-Agent", "Posluchac/1.8 (Torznab)")

	resp, err := client.Do(req)
	if err != nil {
		var mr errMagnetRedirect
		if errors.As(err, &mr) {
			logger.Debug("jackett", "ResolveTorrentURL %s redirected to magnet", trimmed)
			return mr.magnetURI, nil, nil
		}
		var urlErr *url.Error
		if errors.As(err, &urlErr) && strings.HasPrefix(strings.ToLower(urlErr.URL), "magnet:") {
			logger.Debug("jackett", "ResolveTorrentURL %s redirected to magnet", trimmed)
			return urlErr.URL, nil, nil
		}
		logger.Warn("jackett", "ResolveTorrentURL %s failed: %v", trimmed, err)
		return "", nil, fmt.Errorf("download torrent from URL: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		return "", nil, fmt.Errorf("download torrent returned HTTP %d", resp.StatusCode)
	}

	data, err := io.ReadAll(io.LimitReader(resp.Body, jackettMaxResponseSize))
	if err != nil {
		return "", nil, err
	}
	if len(data) == 0 {
		return "", nil, fmt.Errorf("empty torrent response")
	}

	// Detect accidental HTML error page instead of bencoded .torrent file
	leading := bytes.TrimSpace(data)
	if len(leading) > 0 && leading[0] != 'd' {
		low := strings.ToLower(string(leading[:minInt(len(leading), 64)]))
		if strings.HasPrefix(low, "magnet:") {
			return string(leading), nil, nil
		}
		if strings.HasPrefix(low, "<html") || strings.HasPrefix(low, "<!doctype") || strings.HasPrefix(low, "<error") {
			if desc := parseTorznabError(data); desc != "" {
				return "", nil, fmt.Errorf("Jackett: %s", desc)
			}
			return "", nil, fmt.Errorf("server returned HTML/XML instead of .torrent file")
		}
	}

	logger.Debug("jackett", "ResolveTorrentURL %s downloaded %d bytes", trimmed, len(data))
	return "", data, nil
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// XML types for Torznab RSS & capabilities responses
type torznabAttr struct {
	Name  string `xml:"name,attr"`
	Value string `xml:"value,attr"`
}

type torznabEnclosure struct {
	URL    string `xml:"url,attr"`
	Length string `xml:"length,attr"`
	Type   string `xml:"type,attr"`
}

type torznabIndexer struct {
	ID   string `xml:"id,attr"`
	Name string `xml:",chardata"`
}

type torznabItem struct {
	Title      string           `xml:"title"`
	GUID       string           `xml:"guid"`
	Link       string           `xml:"link"`
	Size       string           `xml:"size"`
	Categories []string         `xml:"category"`
	Indexer    torznabIndexer   `xml:"jackettindexer"`
	Enclosure  torznabEnclosure `xml:"enclosure"`
	Attrs      []torznabAttr    `xml:"attr"`
}

type torznabChannel struct {
	Title string        `xml:"title"`
	Items []torznabItem `xml:"item"`
}

type torznabRSS struct {
	XMLName xml.Name       `xml:"rss"`
	Channel torznabChannel `xml:"channel"`
}

type torznabError struct {
	XMLName     xml.Name `xml:"error"`
	Code        string   `xml:"code,attr"`
	Description string   `xml:"description,attr"`
}

type torznabCaps struct {
	XMLName xml.Name `xml:"caps"`
	Server  struct {
		Title string `xml:"title,attr"`
	} `xml:"server"`
}
