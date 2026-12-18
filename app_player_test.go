package main

import (
	"path/filepath"
	"testing"

	"github.com/user/torrent-player/internal/audio"
	"github.com/user/torrent-player/internal/library"
)

func TestVolumePersistenceInAppSettings(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "library.db")
	db, err := library.Open(dbPath)
	if err != nil {
		t.Fatalf("library.Open: %v", err)
	}
	defer db.Close()

	app := NewApp()
	app.library = db

	if got := app.GetSavedVolume(); got != -1 {
		t.Fatalf("expected -1 before volume saved, got %v", got)
	}

	app.SetVolume(0.35)
	if got := app.GetSavedVolume(); got != 0.35 {
		t.Fatalf("expected GetSavedVolume=0.35, got %v", got)
	}

	// Verify clamping
	app.SetVolume(1.5)
	if got := app.GetSavedVolume(); got != 1.0 {
		t.Fatalf("expected clamped volume 1.0, got %v", got)
	}
	app.SetVolume(-0.2)
	if got := app.GetSavedVolume(); got != 0.0 {
		t.Fatalf("expected clamped volume 0.0, got %v", got)
	}

	// Persist explicit value and verify DB roundtrip
	app.SetVolume(0.42)
	app.saveVolumeToDB(0.42)

	var stored string
	if err := db.SQLDB().QueryRow(`SELECT value FROM app_settings WHERE key = 'player_volume'`).Scan(&stored); err != nil {
		t.Fatalf("query saved player_volume: %v", err)
	}
	if stored != "0.4200" {
		t.Fatalf("expected stored '0.4200', got %q", stored)
	}

	// Verify GetStatus returns savedVolume even before player initialization
	st := app.GetStatus()
	if st.Volume != 0.42 {
		t.Fatalf("expected GetStatus().Volume=0.42 when player nil, got %v", st.Volume)
	}
}

func TestResolveLibraryTrackForStatusAndFavourite(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "library.db")
	db, err := library.Open(dbPath)
	if err != nil {
		t.Fatalf("library.Open: %v", err)
	}
	defer db.Close()

	trackPath := filepath.Join(t.TempDir(), "Artist", "song.mp3")
	id, err := db.AddTrack(library.Track{
		InfoHash: "local",
		FilePath: trackPath,
		FileName: "song.mp3",
		Title:    "Song",
		Artist:   "Artist",
	})
	if err != nil {
		t.Fatalf("AddTrack: %v", err)
	}

	app := NewApp()
	app.library = db

	st := audio.Status{
		State: audio.StatePlaying,
		Track: &audio.TrackInfo{
			InfoHash: "local",
			FilePath: trackPath,
			FileName: "song.mp3",
		},
	}

	resolved := app.resolveLibraryTrackForStatus(st)
	if resolved == nil || resolved.ID != id {
		t.Fatalf("expected resolved track ID %d, got %+v", id, resolved)
	}
	if resolved.Favourite {
		t.Fatalf("expected initial favourite to be false")
	}

	if err := db.ToggleFavourite(id); err != nil {
		t.Fatalf("ToggleFavourite: %v", err)
	}
	resolved = app.resolveLibraryTrackForStatus(st)
	if resolved == nil || !resolved.Favourite {
		t.Fatalf("expected favourite to be true after toggle")
	}
}
