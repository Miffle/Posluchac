package library

import (
	"path/filepath"
	"strings"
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

	// Legacy/direct AddFolder(..., true) and case-variant paths must keep exactly one default folder.
	dirC := filepath.Join(tmpDir, "MusicC")
	if _, err := db.AddFolder(dirC, true); err != nil {
		t.Fatalf("AddFolder(dirC, true): %v", err)
	}
	if _, err := db.AddFolder(strings.ToLower(dirC), false); err != nil {
		t.Fatalf("AddFolder(lower dirC, false): %v", err)
	}
	folders, err = db.ListFolders()
	if err != nil {
		t.Fatalf("ListFolders after AddFolder: %v", err)
	}
	defaultCount = 0
	for _, f := range folders {
		if f.IsDefault {
			defaultCount++
			defaultPath = f.Path
		}
	}
	if defaultCount != 1 || !strings.EqualFold(defaultPath, filepath.Clean(dirC)) {
		t.Fatalf("expected sole default folder %q after AddFolder, got count=%d path=%q", dirC, defaultCount, defaultPath)
	}
	if len(folders) != 3 {
		t.Fatalf("expected 3 unique folders (case-insensitive dedup), got %d", len(folders))
	}
}

func TestMoveTracksDirectory(t *testing.T) {
	tmpDir := t.TempDir()
	db, err := Open(filepath.Join(tmpDir, "test_move.db"))
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}
	defer db.Close()

	oldDir := filepath.Join(tmpDir, "OldMusic")
	newDir := filepath.Join(tmpDir, "NewMusic")

	id1, err := db.AddTrack(Track{
		InfoHash:  "h1",
		FilePath:  filepath.Join(oldDir, "Artist", "01.flac"),
		FileName:  "01.flac",
		CoverPath: filepath.Join(oldDir, "Artist", "cover.jpg"),
	})
	if err != nil {
		t.Fatalf("AddTrack 1: %v", err)
	}
	otherPath := filepath.Join(tmpDir, "Other", "02.mp3")
	id2, err := db.AddTrack(Track{
		InfoHash: "h2",
		FilePath: otherPath,
		FileName: "02.mp3",
	})
	if err != nil {
		t.Fatalf("AddTrack 2: %v", err)
	}

	if err := db.MoveTracksDirectory(oldDir, newDir); err != nil {
		t.Fatalf("MoveTracksDirectory: %v", err)
	}

	tr1, err := db.GetTrack(id1)
	if err != nil {
		t.Fatalf("GetTrack 1: %v", err)
	}
	wantFP := filepath.Join(newDir, "Artist", "01.flac")
	wantCP := filepath.Join(newDir, "Artist", "cover.jpg")
	if tr1.FilePath != wantFP || tr1.CoverPath != wantCP {
		t.Fatalf("expected moved track paths (%q, %q), got (%q, %q)", wantFP, wantCP, tr1.FilePath, tr1.CoverPath)
	}

	tr2, err := db.GetTrack(id2)
	if err != nil {
		t.Fatalf("GetTrack 2: %v", err)
	}
	if tr2.FilePath != otherPath {
		t.Fatalf("expected untouched track path %q, got %q", otherPath, tr2.FilePath)
	}
}
