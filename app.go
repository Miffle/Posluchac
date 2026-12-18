// Package main contains the Wails App struct and all backend service methods
// exposed to the frontend via JS bindings.
package main

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	goruntime "runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/user/torrent-player/internal/audio"
	"github.com/user/torrent-player/internal/discord"
	"github.com/user/torrent-player/internal/hotkeys"
	"github.com/user/torrent-player/internal/lan"
	"github.com/user/torrent-player/internal/library"
	"github.com/user/torrent-player/internal/logger"
	"github.com/user/torrent-player/internal/lyrics"
	"github.com/user/torrent-player/internal/search"
	"github.com/user/torrent-player/internal/sources"
	torrentpkg "github.com/user/torrent-player/internal/torrent"
	"github.com/user/torrent-player/internal/updater"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// App holds all backend services and is bound to the Wails runtime.
// Every exported method on App is callable from the frontend via JS.
type App struct {
	ctx             context.Context
	engine          *torrentpkg.Engine
	player          *audio.Player
	library         *library.DB
	sources         *sources.Manager
	scraper         *sources.Scraper
	searcher        *search.MultiSearcher
	jackett         *search.JackettManager
	jackettMu       sync.Mutex
	jackettErr      error
	rutracker       *search.RutrackerSearcher
	lyrics          *lyrics.Client
	hotkeys         *hotkeys.Manager
	discord         *discord.Client
	lanServer       *lan.Server
	dataDir         string
	downloadDirMu   sync.RWMutex
	downloadDir     string
	defaultDlDir    string
	readySources    chan struct{}
	deepLinkMu      sync.Mutex
	pendingDeepLink string
	libraryErr      error
	devMode         bool
	scanTimerMu     sync.Mutex
	scanTimer       *time.Timer
	scanMu          sync.Mutex
	volumeMu        sync.Mutex
	savedVolume     float64
	hasSavedVolume  bool
	volumeSaveTimer *time.Timer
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
		savedVolume:  0.8,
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
		a.engine.SetOnFileExported(func(_ string) {
			a.triggerLibraryScan()
		})
		go a.engine.EnforceCacheLimit("")
	}

	if sqlDB != nil {
		var volStr string
		if volErr := sqlDB.QueryRow(`SELECT value FROM app_settings WHERE key = 'player_volume'`).Scan(&volStr); volErr == nil {
			if v, parseErr := strconv.ParseFloat(strings.TrimSpace(volStr), 64); parseErr == nil && v >= 0 && v <= 1 {
				a.volumeMu.Lock()
				if !a.hasSavedVolume {
					a.savedVolume = v
					a.hasSavedVolume = true
				}
				a.volumeMu.Unlock()
			}
		}
	}

	a.player, err = audio.NewPlayer()
	if err != nil {
		logger.Error("audio", "NewPlayer failed: %v", err)
		fmt.Println("audio player error:", err)
	} else {
		a.volumeMu.Lock()
		initialVol := a.savedVolume
		a.volumeMu.Unlock()
		a.player.SetVolume(initialVol)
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

	// Run initial library scan and gentle safety background scan (primary updates are event-driven via SetOnFileExported)
	go func(runCtx context.Context) {
		time.Sleep(1 * time.Second)
		_, _ = a.ScanLibrary()
		ticker := time.NewTicker(3 * time.Minute)
		defer ticker.Stop()
		for {
			if runCtx != nil {
				select {
				case <-runCtx.Done():
					return
				case <-ticker.C:
					_, _ = a.ScanLibrary()
				}
			} else {
				<-ticker.C
				_, _ = a.ScanLibrary()
			}
		}
	}(ctx)
}

// triggerLibraryScan debounces library scans so burst track exports trigger a single scan.
func (a *App) triggerLibraryScan() {
	a.scanTimerMu.Lock()
	defer a.scanTimerMu.Unlock()
	if a.scanTimer != nil {
		a.scanTimer.Stop()
	}
	a.scanTimer = time.AfterFunc(1200*time.Millisecond, func() {
		_, _ = a.ScanLibrary()
	})
}

// shutdown is called by Wails when the app closes.
func (a *App) shutdown(_ context.Context) {
	trayRemoveIcon()
	a.scanTimerMu.Lock()
	if a.scanTimer != nil {
		a.scanTimer.Stop()
		a.scanTimer = nil
	}
	a.scanTimerMu.Unlock()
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
	a.volumeMu.Lock()
	if a.volumeSaveTimer != nil {
		a.volumeSaveTimer.Stop()
		a.volumeSaveTimer = nil
	}
	volToSave := a.savedVolume
	shouldSaveVol := a.hasSavedVolume
	if a.player != nil {
		volToSave = a.player.Status().Volume
		shouldSaveVol = true
	}
	a.volumeMu.Unlock()
	if shouldSaveVol {
		a.saveVolumeToDB(volToSave)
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

// OpenTorrentFolder opens Explorer pointing to the torrent's downloaded file or release folder.
func (a *App) OpenTorrentFolder(infoHash string) error {
	if a.engine != nil {
		filePath, dirPath := a.engine.GetTorrentDiskPath(infoHash)
		if filePath != "" {
			return exec.Command("explorer", "/select,", filePath).Start()
		}
		if dirPath != "" {
			return exec.Command("explorer", dirPath).Start()
		}
	}
	return a.OpenDownloadFolder()
}
