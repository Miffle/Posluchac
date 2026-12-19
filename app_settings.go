package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	goruntime "runtime"
	"strings"
	"time"

	"github.com/user/torrent-player/internal/audio"
	"github.com/user/torrent-player/internal/discord"
	"github.com/user/torrent-player/internal/lan"
	"github.com/user/torrent-player/internal/logger"
	"github.com/user/torrent-player/internal/share"
	"github.com/user/torrent-player/internal/updater"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// ─── Discord RPC & Auto-Start ────────────────────────────────────────────────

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
	if enabled && a.player != nil {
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

// ─── Share Links & Deep Linking ──────────────────────────────────────────────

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

// ─── Auto-Updater ────────────────────────────────────────────────────────────

// GetAppVersion returns the current application version.
func (a *App) GetAppVersion() string {
	return updater.CurrentVersion
}

// GetVersion returns the current application version string.
func (a *App) GetVersion() string {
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
	return updater.ApplyUpdateWithProgress(downloadURL, func(p updater.DownloadProgress) {
		if a.ctx != nil {
			runtime.EventsEmit(a.ctx, "updater:progress", p)
		}
	})
}

// OpenExternalURL opens a URL in the user's default browser.
func (a *App) OpenExternalURL(url string) error {
	return updater.OpenURL(url)
}

// ─── LAN Remote & Sync Server ────────────────────────────────────────────────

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
