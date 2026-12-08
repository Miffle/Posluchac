package torrent

import (
	"database/sql"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/anacrolix/dht/v2"
	"github.com/anacrolix/dht/v2/krpc"
	"github.com/anacrolix/torrent"
	"github.com/anacrolix/torrent/storage"
	"github.com/user/torrent-player/internal/logger"
	"golang.org/x/time/rate"
)

const defaultUnlimitedBurst = 4 << 20

// Engine manages all torrent operations: selective downloading, streaming preview,
// seeding, bandwidth limits, and cache lifecycle.
type Engine struct {
	client            *torrent.Client
	storage           *pooledFileStorage
	torrents          map[string]*ManagedTorrent
	pendingTorrents   map[string]*torrent.Torrent
	mu                sync.RWMutex
	cacheDir          string
	exportDir         string
	db                *sql.DB
	noUpload          bool
	downloadLimiter   *rate.Limiter
	uploadLimiter     *rate.Limiter
	downloadLimitKBps int
	uploadLimitKBps   int
	cacheLimitMB      int
	cacheMu           sync.Mutex
	exportingMu       sync.Mutex
	exportingFiles    map[string]bool
	lastDiagLogAt     time.Time
	lastFullDiagLogAt time.Time
	onFileExported    func(string)
	dhtNodesMu        *sync.Mutex
	dhtNodes          map[string]struct{}
	dhtStopCh         chan struct{}
}

// NewEngine creates a new torrent engine and restores any previously active torrents from the database.
func NewEngine(cacheDir, exportDir string, db *sql.DB) (*Engine, error) {
	return NewEngineWithOptions(cacheDir, exportDir, db, false)
}

// NewEngineWithOptions creates a torrent engine with optional upload/seeding disabled (for mobile).
func NewEngineWithOptions(cacheDir, exportDir string, db *sql.DB, noUpload bool) (*Engine, error) {
	if err := os.MkdirAll(cacheDir, 0o755); err != nil {
		return nil, fmt.Errorf("create cache dir: %w", err)
	}
	if err := os.MkdirAll(exportDir, 0o755); err != nil {
		return nil, fmt.Errorf("create export dir: %w", err)
	}

	var defaultStorage storage.ClientImplCloser
	pooledStore, storageErr := newPooledFileStorage(cacheDir)
	if storageErr != nil {
		logger.Warn("torrent", "newPooledFileStorage failed, falling back to storage.NewFile: %v", storageErr)
		defaultStorage = storage.NewFile(cacheDir)
	} else {
		defaultStorage = pooledStore
	}

	downloadLimiter := rate.NewLimiter(rate.Inf, defaultUnlimitedBurst)
	uploadLimiter := rate.NewLimiter(rate.Inf, defaultUnlimitedBurst)

	dhtNodesPath := filepath.Join(cacheDir, "dht-nodes.json")
	dhtNodesMap := make(map[string]struct{})
	dhtNodesMu := &sync.Mutex{}

	hashers := runtime.NumCPU()
	if hashers < 4 {
		hashers = 4
	} else if hashers > 8 {
		hashers = 8
	}

	cfg := torrent.NewDefaultClientConfig()
	cfg.DefaultStorage = defaultStorage
	cfg.NoDHT = false
	cfg.PeriodicallyAnnounceTorrentsToDht = true
	cfg.DhtStartingNodes = func(network string) dht.StartingNodesGetter {
		return func() ([]dht.Addr, error) {
			return loadDHTStartingNodes(dhtNodesPath, network)
		}
	}
	cfg.DHTOnQuery = func(_ *krpc.Msg, source net.Addr) bool {
		if source != nil {
			addrStr := source.String()
			dhtNodesMu.Lock()
			if len(dhtNodesMap) < 512 {
				dhtNodesMap[addrStr] = struct{}{}
			}
			dhtNodesMu.Unlock()
		}
		return true
	}
	cfg.DisablePEX = false
	cfg.DisableUTP = false
	cfg.DisableIPv6 = !hasGlobalIPv6()
	cfg.NoDefaultPortForwarding = false
	cfg.HeaderObfuscationPolicy = torrent.HeaderObfuscationPolicy{
		Preferred:        true,
		RequirePreferred: false,
	}
	cfg.EstablishedConnsPerTorrent = downloadConnLimit
	cfg.HalfOpenConnsPerTorrent = 30
	cfg.TotalHalfOpenConns = 100
	cfg.TorrentPeersHighWater = 1000
	cfg.TorrentPeersLowWater = 100
	cfg.NominalDialTimeout = 7 * time.Second
	cfg.MinDialTimeout = 2 * time.Second
	cfg.HandshakesTimeout = 4 * time.Second
	cfg.DialRateLimiter = rate.NewLimiter(30, 30)
	cfg.MaxAllocPeerRequestDataPerConn = 4 << 20
	cfg.MaxUnverifiedBytes = 256 << 20
	cfg.PieceHashersPerTorrent = hashers
	cfg.Seed = !noUpload
	cfg.NoUpload = noUpload
	cfg.DownloadRateLimiter = downloadLimiter
	cfg.UploadRateLimiter = uploadLimiter

	client, err := torrent.NewClient(cfg)
	if err != nil {
		cfg.ListenPort = 0
		client, err = torrent.NewClient(cfg)
		if err != nil {
			if pooledStore != nil {
				_ = pooledStore.Close()
			}
			return nil, fmt.Errorf("create torrent client: %w", err)
		}
	}

	e := &Engine{
		client:          client,
		storage:         pooledStore,
		torrents:        make(map[string]*ManagedTorrent),
		pendingTorrents: make(map[string]*torrent.Torrent),
		cacheDir:        cacheDir,
		exportDir:       exportDir,
		db:              db,
		noUpload:        noUpload,
		downloadLimiter: downloadLimiter,
		uploadLimiter:   uploadLimiter,
		exportingFiles:  make(map[string]bool),
		dhtNodesMu:      dhtNodesMu,
		dhtNodes:        dhtNodesMap,
		dhtStopCh:       make(chan struct{}),
	}

	go dhtSaveLoop(e.dhtStopCh, dhtNodesPath, client, dhtNodesMu, dhtNodesMap)

	if db != nil {
		e.initDB()
		e.restoreTorrents()
		e.restoreSpeedLimits()
		e.restoreCacheLimit()
	}

	logger.Info("torrent", "engine started: listenPort=%d disableUTP=%v disableIPv6=%v noUpload=%v maxAllocPerConn=%d conns=%d halfOpen=%d hashers=%d dlLimit=%dKB/s ulLimit=%dKB/s",
		client.LocalPort(), cfg.DisableUTP, cfg.DisableIPv6, noUpload, cfg.MaxAllocPeerRequestDataPerConn,
		cfg.EstablishedConnsPerTorrent, cfg.HalfOpenConnsPerTorrent, cfg.PieceHashersPerTorrent,
		e.downloadLimitKBps, e.uploadLimitKBps)

	return e, nil
}

// Close shuts down the torrent engine gracefully and persists DHT routing nodes.
func (e *Engine) Close() {
	if e == nil {
		return
	}
	if e.dhtStopCh != nil {
		select {
		case <-e.dhtStopCh:
		default:
			close(e.dhtStopCh)
		}
	}
	saveDHTNodes(filepath.Join(e.cacheDir, "dht-nodes.json"), e.client, e.dhtNodesMu, e.dhtNodes)
	if e.client != nil {
		e.client.Close()
	}
}

// SetOnFileExported registers a callback invoked whenever an audio file finishes exporting to disk.
func (e *Engine) SetOnFileExported(cb func(path string)) {
	e.mu.Lock()
	e.onFileExported = cb
	e.mu.Unlock()
}

func (e *Engine) notifyFileExported(path string) {
	if !isAudioFile(path) {
		return
	}
	e.mu.RLock()
	cb := e.onFileExported
	e.mu.RUnlock()
	if cb != nil {
		cb(path)
	}
}

// GetDownloadDir returns the user-facing export directory.
func (e *Engine) GetDownloadDir() string {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return e.exportDir
}

// SetExportDir updates the user-facing export directory at runtime and ensures it exists.
func (e *Engine) SetExportDir(dir string) error {
	clean := filepath.Clean(strings.TrimSpace(dir))
	if clean == "" || clean == "." {
		return fmt.Errorf("empty export directory")
	}
	if err := os.MkdirAll(clean, 0o755); err != nil {
		return fmt.Errorf("create export dir: %w", err)
	}
	e.mu.Lock()
	e.exportDir = clean
	e.mu.Unlock()
	logger.Info("torrent", "exportDir updated to %s", clean)
	return nil
}

// GetCacheStats returns the current size of cacheDir in bytes and the configured limit in MB (0 = unlimited).
func (e *Engine) GetCacheStats() CacheStats {
	e.mu.RLock()
	limitMB := e.cacheLimitMB
	e.mu.RUnlock()

	var total int64
	_ = filepath.Walk(e.cacheDir, func(_ string, info os.FileInfo, err error) error {
		if err != nil || info == nil || info.IsDir() {
			return nil
		}
		total += info.Size()
		return nil
	})
	return CacheStats{
		SizeBytes: total,
		LimitMB:   limitMB,
	}
}

// SetCacheLimitMB sets the maximum torrent cache size in MB (0 = unlimited) and enforces it immediately.
func (e *Engine) SetCacheLimitMB(limitMB int) error {
	if limitMB < 0 {
		limitMB = 0
	}
	e.mu.Lock()
	e.cacheLimitMB = limitMB
	e.mu.Unlock()

	if err := e.saveSetting("cache_limit_mb", strconv.Itoa(limitMB)); err != nil {
		return err
	}
	e.EnforceCacheLimit("")
	return nil
}

// EnforceCacheLimit removes oldest inactive cached files when cacheDir exceeds cacheLimitMB.
// Active downloading and seeding torrents are protected.
func (e *Engine) EnforceCacheLimit(activeInfoHash string) {
	e.mu.RLock()
	limitMB := e.cacheLimitMB
	e.mu.RUnlock()
	if limitMB <= 0 {
		return
	}
	limitBytes := int64(limitMB) * 1024 * 1024
	_, _ = e.pruneCache(activeInfoHash, limitBytes, true)
}

// ClearCache removes all inactive cached files from cacheDir and returns freed bytes.
// Only active downloading torrents and activeInfoHash are protected.
func (e *Engine) ClearCache(activeInfoHash string) (int64, error) {
	return e.pruneCache(activeInfoHash, 0, false)
}

func (e *Engine) pruneCache(activeInfoHash string, targetMaxBytes int64, protectSeeding bool) (int64, error) {
	e.cacheMu.Lock()
	defer e.cacheMu.Unlock()

	protectedRel := make(map[string]bool)
	protectedHashes := make(map[string]bool)
	activeLower := strings.ToLower(activeInfoHash)
	if activeLower != "" {
		protectedHashes[activeLower] = true
	}

	e.mu.RLock()
	for hash, mt := range e.torrents {
		hLower := strings.ToLower(hash)
		isProtectedState := mt.State == StateDownloading || (protectSeeding && mt.State == StateSeeding)
		if isProtectedState || (activeLower != "" && hLower == activeLower) {
			protectedHashes[hLower] = true
			if mt.T != nil {
				for _, f := range mt.T.Files() {
					protectedRel[filepath.Clean(f.Path())] = true
				}
			}
		}
	}
	for hash, pt := range e.pendingTorrents {
		hLower := strings.ToLower(hash)
		if activeLower != "" && hLower == activeLower {
			protectedHashes[hLower] = true
			if pt != nil {
				for _, f := range pt.Files() {
					protectedRel[filepath.Clean(f.Path())] = true
				}
			}
		}
	}
	e.mu.RUnlock()

	type cachedEntry struct {
		absPath string
		size    int64
		modTime time.Time
		evict   bool
	}

	var entries []cachedEntry
	var totalSize int64

	_ = filepath.Walk(e.cacheDir, func(path string, info os.FileInfo, err error) error {
		if err != nil || info == nil || info.IsDir() {
			return nil
		}
		rel, relErr := filepath.Rel(e.cacheDir, path)
		if relErr != nil {
			return nil
		}
		relClean := filepath.Clean(rel)
		size := info.Size()
		totalSize += size

		base := filepath.Base(path)
		evictable := true
		if strings.HasSuffix(strings.ToLower(base), ".db") || strings.EqualFold(base, "dht-nodes.json") {
			evictable = false
		} else if strings.HasSuffix(strings.ToLower(base), ".torrent") {
			h := strings.ToLower(strings.TrimSuffix(base, ".torrent"))
			if protectedHashes[h] {
				evictable = false
			}
		} else if protectedRel[relClean] {
			evictable = false
		}

		entries = append(entries, cachedEntry{
			absPath: path,
			size:    size,
			modTime: info.ModTime(),
			evict:   evictable,
		})
		return nil
	})

	if targetMaxBytes > 0 && totalSize <= targetMaxBytes {
		return 0, nil
	}

	sort.Slice(entries, func(i, j int) bool {
		return entries[i].modTime.Before(entries[j].modTime)
	})

	var freed int64
	for _, ent := range entries {
		if targetMaxBytes > 0 && totalSize <= targetMaxBytes {
			break
		}
		if !ent.evict {
			continue
		}
		if e.storage != nil {
			e.storage.ReleaseFile(ent.absPath)
		}
		if err := os.Remove(ent.absPath); err == nil {
			totalSize -= ent.size
			freed += ent.size
		}
	}

	// Remove empty subdirectories inside cacheDir.
	var dirs []string
	_ = filepath.Walk(e.cacheDir, func(path string, info os.FileInfo, err error) error {
		if err == nil && info != nil && info.IsDir() && path != e.cacheDir {
			dirs = append(dirs, path)
		}
		return nil
	})
	for i := len(dirs) - 1; i >= 0; i-- {
		_ = os.Remove(dirs[i])
	}

	return freed, nil
}

func (e *Engine) setSpeedLimit(limiter *rate.Limiter, target *int, settingKey string, kbytesPerSec int) {
	if kbytesPerSec < 0 {
		kbytesPerSec = 0
	}
	e.mu.Lock()
	*target = kbytesPerSec
	if kbytesPerSec <= 0 {
		limiter.SetBurst(defaultUnlimitedBurst)
		limiter.SetLimit(rate.Inf)
	} else {
		bytesPerSec := kbytesPerSec * 1024
		burst := bytesPerSec / 2
		if burst < 64*1024 {
			burst = 64 * 1024
		}
		limiter.SetBurst(burst)
		limiter.SetLimit(rate.Limit(bytesPerSec))
	}
	e.mu.Unlock()

	_ = e.saveSetting(settingKey, strconv.Itoa(kbytesPerSec))
}

// SetDownloadLimit configures the download speed limit in KB/s. 0 disables the limit.
func (e *Engine) SetDownloadLimit(kbytesPerSec int) {
	e.setSpeedLimit(e.downloadLimiter, &e.downloadLimitKBps, "download_limit_kbps", kbytesPerSec)
}

// SetUploadLimit configures the upload speed limit in KB/s. 0 disables the limit.
func (e *Engine) SetUploadLimit(kbytesPerSec int) {
	e.setSpeedLimit(e.uploadLimiter, &e.uploadLimitKBps, "upload_limit_kbps", kbytesPerSec)
}

// GetSpeedLimits returns the active download and upload limits in KB/s (0 = unlimited).
func (e *Engine) GetSpeedLimits() (downloadKBps, uploadKBps int) {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return e.downloadLimitKBps, e.uploadLimitKBps
}

// DiagnosticStatus returns a human-readable snapshot of the torrent client, active peers, and queues.
func (e *Engine) DiagnosticStatus() string {
	if e == nil || e.client == nil {
		return "torrent engine not initialized"
	}
	var sb strings.Builder
	e.client.WriteStatus(&sb)
	out := sb.String()
	const maxDiagBytes = 16 * 1024
	if len(out) > maxDiagBytes {
		out = out[:maxDiagBytes] + "\n... [truncated]"
	}
	return out
}
