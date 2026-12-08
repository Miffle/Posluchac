package library

import (
	"path/filepath"
	"testing"
)

func TestUpdateTrackMetadata(t *testing.T) {
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "test_library.db")

	db, err := Open(dbPath)
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}
	defer db.Close()

	track := Track{
		FilePath: "C:\\Music\\song.mp3",
		FileName: "song.mp3",
		Title:    "Original Title",
		Artist:   "Original Artist",
		Album:    "Original Album",
		Year:     2020,
		Genre:    "Pop",
	}

	savedID, err := db.AddTrack(track)
	if err != nil {
		t.Fatalf("AddTrack failed: %v", err)
	}

	// Update metadata
	err = db.UpdateTrackMetadata(savedID, "New Title", "New Artist", "New Album", 2024, "Rock")
	if err != nil {
		t.Fatalf("UpdateTrackMetadata failed: %v", err)
	}

	updated, err := db.GetTrack(savedID)
	if err != nil {
		t.Fatalf("GetTrack failed: %v", err)
	}

	if updated.Title != "New Title" {
		t.Errorf("expected Title 'New Title', got '%s'", updated.Title)
	}
	if updated.Artist != "New Artist" {
		t.Errorf("expected Artist 'New Artist', got '%s'", updated.Artist)
	}
	if updated.Album != "New Album" {
		t.Errorf("expected Album 'New Album', got '%s'", updated.Album)
	}
	if updated.Year != 2024 {
		t.Errorf("expected Year 2024, got %d", updated.Year)
	}
	if updated.Genre != "Rock" {
		t.Errorf("expected Genre 'Rock', got '%s'", updated.Genre)
	}
}

func TestSetDefaultFolder(t *testing.T) {
	tmpDir := t.TempDir()
	db, err := Open(filepath.Join(tmpDir, "test_folders.db"))
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}
	defer db.Close()

	dirA := filepath.Join(tmpDir, "MusicA")
	dirB := filepath.Join(tmpDir, "MusicB")

	if err := db.SetDefaultFolder(dirA); err != nil {
		t.Fatalf("SetDefaultFolder(dirA): %v", err)
	}
	if err := db.SetDefaultFolder(dirB); err != nil {
		t.Fatalf("SetDefaultFolder(dirB): %v", err)
	}

	folders, err := db.ListFolders()
	if err != nil {
		t.Fatalf("ListFolders: %v", err)
	}
	if len(folders) != 2 {
		t.Fatalf("expected 2 folders kept in library, got %d", len(folders))
	}

	defaultCount := 0
	var defaultPath string
	for _, f := range folders {
		if f.IsDefault {
			defaultCount++
			defaultPath = f.Path
		}
	}
	if defaultCount != 1 || defaultPath != filepath.Clean(dirB) {
		t.Fatalf("expected sole default folder %q, got count=%d path=%q", dirB, defaultCount, defaultPath)
	}

	if err := db.SetDefaultFolder("   "); err == nil {
		t.Errorf("expected error for empty folder path")
	}
}
