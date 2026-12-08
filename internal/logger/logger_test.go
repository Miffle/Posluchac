package logger

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSanitizeSecrets(t *testing.T) {
	raw := "GET http://127.0.0.1:9117/api?apikey=6298yu7hsh77e533skw8j1r7t6g80jsf&t=search Cookie: bb_session=secret123"
	got := SanitizeSecrets(raw)
	if strings.Contains(got, "6298yu7hsh77e533skw8j1r7t6g80jsf") {
		t.Fatalf("apikey was not masked: %q", got)
	}
	if !strings.Contains(got, "••••0jsf") {
		t.Fatalf("expected masked apikey suffix in %q", got)
	}
	if strings.Contains(got, "bb_session=secret123") {
		t.Fatalf("cookie header was not redacted: %q", got)
	}
}

func TestDevModeFilteringAndFileWrite(t *testing.T) {
	tmp := t.TempDir()
	if err := Init(tmp); err != nil {
		t.Fatalf("Init failed: %v", err)
	}
	defer Close()
	_ = Clear()

	SetDevMode(false)
	Debug("test", "hidden debug line")
	Info("test", "visible info line")

	list := Entries(0)
	if len(list) != 1 || list[0].Message != "visible info line" {
		t.Fatalf("expected only info entry when devMode=false, got %+v", list)
	}

	SetDevMode(true)
	Debug("test", "visible debug line")
	list = Entries(0)
	if len(list) != 3 { // info + dev mode toggle info + debug
		t.Fatalf("expected 3 entries with devMode=true, got %d (%+v)", len(list), list)
	}
	SetDevMode(false)

	data, err := os.ReadFile(filepath.Join(tmp, "posluchac.log"))
	if err != nil {
		t.Fatalf("read log file: %v", err)
	}
	if !strings.Contains(string(data), "visible debug line") {
		t.Fatalf("log file missing debug line: %q", string(data))
	}
}
