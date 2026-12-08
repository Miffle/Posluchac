// Package logger provides a thread-safe in-memory ring buffer and rotating file
// logger with automatic secret masking and an optional Dev Mode debug toggle.
package logger

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const (
	LevelDebug = "DEBUG"
	LevelInfo  = "INFO"
	LevelWarn  = "WARN"
	LevelError = "ERROR"

	maxEntries     = 1000
	maxLogFileSize = 3 * 1024 * 1024 // 3 MiB before rotation
)

// Entry represents a single structured log line.
type Entry struct {
	Timestamp string `json:"timestamp"`
	Level     string `json:"level"`
	Scope     string `json:"scope"`
	Message   string `json:"message"`
}

var (
	devMode    atomic.Bool
	echoStdout atomic.Bool

	mu      sync.Mutex
	entries []Entry
	logFile *os.File
	logDir  string
	logPath string

	secretParamRe  = regexp.MustCompile(`(?i)([?&](?:apikey|api_key|jackett_apikey|pin|passkey|password|token|secret|pk|uk|auth)=)([^&\s]+)`)
	cookieHeaderRe = regexp.MustCompile(`(?i)(cookie:\s*)([^\r\n]+)`)
)

// Init initializes file logging inside dir (creating dir if needed).
// Safe to call multiple times or skip in unit tests (falls back to memory-only).
func Init(dir string) error {
	mu.Lock()
	defer mu.Unlock()

	if dir == "" {
		return nil
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create logs dir: %w", err)
	}

	if logFile != nil {
		_ = logFile.Close()
		logFile = nil
	}

	logDir = dir
	logPath = filepath.Join(dir, "posluchac.log")

	if fi, err := os.Stat(logPath); err == nil && fi.Size() >= maxLogFileSize {
		prevPath := filepath.Join(dir, "posluchac.prev.log")
		_ = os.Remove(prevPath)
		_ = os.Rename(logPath, prevPath)
	}

	f, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return fmt.Errorf("open log file: %w", err)
	}
	logFile = f
	return nil
}

// Close closes the underlying log file handle.
func Close() {
	mu.Lock()
	defer mu.Unlock()
	if logFile != nil {
		_ = logFile.Close()
		logFile = nil
	}
}

// SetDevMode enables or disables verbose DEBUG logging.
func SetDevMode(enabled bool) {
	prev := devMode.Swap(enabled)
	if prev != enabled {
		Info("dev", "Dev Mode set to %v", enabled)
	}
}

// IsDevMode reports whether verbose DEBUG logging is active.
func IsDevMode() bool {
	return devMode.Load()
}

// SetEchoStdout enables mirroring log lines to standard output (used in --dev mode).
func SetEchoStdout(enabled bool) {
	echoStdout.Store(enabled)
}

// SanitizeSecrets masks sensitive query parameters and cookie headers in log messages.
func SanitizeSecrets(s string) string {
	s = secretParamRe.ReplaceAllStringFunc(s, func(match string) string {
		parts := secretParamRe.FindStringSubmatch(match)
		if len(parts) < 3 {
			return match
		}
		prefix, val := parts[1], parts[2]
		if len(val) > 4 {
			return prefix + "••••" + val[len(val)-4:]
		}
		return prefix + "••••"
	})
	s = cookieHeaderRe.ReplaceAllString(s, "${1}[REDACTED]")
	return s
}

func logf(level, scope, format string, args ...any) {
	if level == LevelDebug && !devMode.Load() {
		return
	}

	msg := format
	if len(args) > 0 {
		msg = fmt.Sprintf(format, args...)
	}
	msg = strings.TrimSpace(SanitizeSecrets(msg))
	if msg == "" {
		return
	}

	now := time.Now()
	entry := Entry{
		Timestamp: now.Format("15:04:05.000"),
		Level:     level,
		Scope:     scope,
		Message:   msg,
	}

	line := fmt.Sprintf("%s [%s] [%s] %s\n", now.Format("2006-01-02 15:04:05.000"), level, scope, msg)

	mu.Lock()
	defer mu.Unlock()

	entries = append(entries, entry)
	if len(entries) > maxEntries {
		drop := len(entries) - maxEntries
		entries = entries[drop:]
	}

	if logFile != nil {
		if fi, err := logFile.Stat(); err == nil && fi.Size() >= maxLogFileSize && logDir != "" {
			_ = logFile.Close()
			prevPath := filepath.Join(logDir, "posluchac.prev.log")
			_ = os.Remove(prevPath)
			_ = os.Rename(logPath, prevPath)
			if f, openErr := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644); openErr == nil {
				logFile = f
			} else {
				logFile = nil
			}
		}
		if logFile != nil {
			_, _ = logFile.WriteString(line)
		}
	}
	if echoStdout.Load() {
		_, _ = os.Stdout.WriteString(line)
	}
}

// Debug logs a diagnostic message only when Dev Mode is enabled.
func Debug(scope, format string, args ...any) {
	logf(LevelDebug, scope, format, args...)
}

// Info logs an informational event.
func Info(scope, format string, args ...any) {
	logf(LevelInfo, scope, format, args...)
}

// Warn logs a non-fatal warning.
func Warn(scope, format string, args ...any) {
	logf(LevelWarn, scope, format, args...)
}

// Error logs an error event.
func Error(scope, format string, args ...any) {
	logf(LevelError, scope, format, args...)
}

// Entries returns up to limit most recent entries (or all buffered entries if limit <= 0).
func Entries(limit int) []Entry {
	mu.Lock()
	defer mu.Unlock()

	n := len(entries)
	if limit <= 0 || limit >= n {
		out := make([]Entry, n)
		copy(out, entries)
		return out
	}
	out := make([]Entry, limit)
	copy(out, entries[n-limit:])
	return out
}

// Clear clears the in-memory ring buffer and truncates the active log file.
func Clear() error {
	mu.Lock()
	defer mu.Unlock()

	entries = nil
	if logFile != nil {
		_ = logFile.Close()
		logFile = nil
	}
	if logPath != "" {
		f, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
		if err != nil {
			return err
		}
		logFile = f
	}
	return nil
}

// Dir returns the directory path where log files are stored.
func Dir() string {
	mu.Lock()
	defer mu.Unlock()
	return logDir
}
