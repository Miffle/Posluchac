package torrent

import (
	"bytes"
	"database/sql"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/anacrolix/torrent"
	"github.com/anacrolix/torrent/bencode"
	"github.com/anacrolix/torrent/metainfo"
	"github.com/anacrolix/torrent/storage"
	"golang.org/x/time/rate"
	_ "modernc.org/sqlite"
)

type testFileSpec struct {
	relParts []string
	data     []byte
}

func buildTestMetaInfo(t *testing.T, name string, pieceLen int64, specs []testFileSpec) *metainfo.MetaInfo {
	t.Helper()

	info := metainfo.Info{
		Name:        name,
		PieceLength: pieceLen,
		Files:       make([]metainfo.FileInfo, 0, len(specs)),
	}
	dataByPath := make(map[string][]byte, len(specs))
	for _, s := range specs {
		info.Files = append(info.Files, metainfo.FileInfo{
			Path:   append([]string(nil), s.relParts...),
			Length: int64(len(s.data)),
		})
		dataByPath[strings.Join(s.relParts, "/")] = s.data
	}

	if err := info.GeneratePieces(func(fi metainfo.FileInfo) (io.ReadCloser, error) {
		key := strings.Join(fi.BestPath(), "/")
		b, ok := dataByPath[key]
		if !ok {
			return nil, fmt.Errorf("missing test data for %q", key)
		}
		return io.NopCloser(bytes.NewReader(b)), nil
	}); err != nil {
		t.Fatalf("GeneratePieces failed: %v", err)
	}

	infoBytes, err := bencode.Marshal(info)
	if err != nil {
		t.Fatalf("bencode.Marshal(info) failed: %v", err)
	}
	return &metainfo.MetaInfo{InfoBytes: infoBytes}
}

func newOfflineClient(t *testing.T, store storage.ClientImplCloser) *torrent.Client {
	t.Helper()

	cfg := torrent.NewDefaultClientConfig()
	cfg.DefaultStorage = store
	cfg.NoDHT = true
	cfg.DisableTrackers = true
	cfg.DisablePEX = true
	cfg.DisableUTP = true
	cfg.DisableIPv6 = true
	cfg.NoDefaultPortForwarding = true
	cfg.ListenPort = 0
	cfg.Seed = false
	cfg.NoUpload = true

	cl, err := torrent.NewClient(cfg)
	if err != nil {
		t.Fatalf("torrent.NewClient failed: %v", err)
	}
	t.Cleanup(func() {
		cl.Close()
	})
	return cl
}

func openTestSQLiteDB(t *testing.T, dsn string) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		t.Fatalf("sql.Open failed: %v", err)
	}
	t.Cleanup(func() {
		_ = db.Close()
	})
	return db
}

func newTestEngine(t *testing.T, db *sql.DB, withClient bool) *Engine {
	t.Helper()

	baseDir := t.TempDir()
	cacheDir := filepath.Join(baseDir, "cache")
	exportDir := filepath.Join(baseDir, "export")
	if err := os.MkdirAll(cacheDir, 0o755); err != nil {
		t.Fatalf("mkdir cacheDir: %v", err)
	}
	if err := os.MkdirAll(exportDir, 0o755); err != nil {
		t.Fatalf("mkdir exportDir: %v", err)
	}

	pooled, err := newPooledFileStorage(cacheDir)
	if err != nil {
		t.Fatalf("newPooledFileStorage: %v", err)
	}
	t.Cleanup(func() {
		_ = pooled.Close()
	})

	var cl *torrent.Client
	if withClient {
		cl = newOfflineClient(t, pooled)
	}

	return &Engine{
		client:          cl,
		storage:         pooled,
		torrents:        make(map[string]*ManagedTorrent),
		pendingTorrents: make(map[string]*torrent.Torrent),
		cacheDir:        cacheDir,
		exportDir:       exportDir,
		db:              db,
		downloadLimiter: rate.NewLimiter(rate.Inf, defaultUnlimitedBurst),
		uploadLimiter:   rate.NewLimiter(rate.Inf, defaultUnlimitedBurst),
		exportingFiles:  make(map[string]bool),
		dhtNodesMu:      &sync.Mutex{},
		dhtNodes:        make(map[string]struct{}),
	}
}

func TestSelectionMatcher_PathsAndMultiDiscCovers(t *testing.T) {
	t.Run("downloadAll matches all files and only cover image extensions", func(t *testing.T) {
		m := newSelectionMatcher(true, nil)
		if !m.matchesFile("any/track.flac") || !m.matchesFile("any/notes.txt") {
			t.Fatal("downloadAll should match all files")
		}
		if !m.matchesCover("any/cover.WEBP") {
			t.Fatal("downloadAll should match cover images case-insensitively")
		}
		if m.matchesCover("any/track.flac") || m.matchesCover("any/booklet.pdf") {
			t.Fatal("matchesCover should reject non-image files even in downloadAll mode")
		}
	})

	t.Run("case-insensitive and slash-normalized matching", func(t *testing.T) {
		m := newSelectionMatcher(false, []string{
			`Artist\Album/01 - Intro.flac`,
			"Artist/Album/02 - Main.MP3",
		})

		cases := []struct {
			path      string
			wantFile  bool
			wantCover bool
			wantAny   bool
		}{
			{"Artist/Album/01 - Intro.flac", true, false, true},
			{`artist\album\01 - intro.FLAC`, true, false, true},
			{`Artist\Album\02 - Main.mp3`, true, false, true},
			{"Artist/Album/03 - Unselected.flac", false, false, false},
			{"Artist/Album/cover.jpg", false, true, true},
			{`artist\album\FRONT.PNG`, false, true, true},
			{"Artist/Album/back.jpeg", false, true, true},
			{"Artist/Album/art.webp", false, true, true},
			{"Artist/Album/booklet.pdf", false, false, false},
			{"Artist/cover.jpg", false, false, false}, // not CD/Disc dir, so parent is not auto-included
		}

		for _, tc := range cases {
			if got := m.matchesFile(tc.path); got != tc.wantFile {
				t.Errorf("matchesFile(%q) = %v, want %v", tc.path, got, tc.wantFile)
			}
			if got := m.matchesCover(tc.path); got != tc.wantCover {
				t.Errorf("matchesCover(%q) = %v, want %v", tc.path, got, tc.wantCover)
			}
			if got := m.matchesAny(tc.path); got != tc.wantAny {
				t.Errorf("matchesAny(%q) = %v, want %v", tc.path, got, tc.wantAny)
			}
		}
	})

	t.Run("multi-disc CD and Disc folders match same-folder and parent-folder covers", func(t *testing.T) {
		m := newSelectionMatcher(false, []string{
			"BoxSet/CD1/01.flac",
			"BoxSet2/Disc 1/01.mp3",
			"CD1/root_track.flac",
		})

		shouldMatchCover := []string{
			"BoxSet/CD1/folder.jpg",
			"BoxSet/cover.png",
			"boxset/Cover.WEBP",
			`BoxSet2\Disc 1\front.jpeg`,
			"BoxSet2/album.jpg",
			"CD1/disc1.jpg",
		}
		for _, p := range shouldMatchCover {
			if !m.matchesCover(p) || !m.matchesAny(p) {
				t.Errorf("expected cover %q to match multi-disc selection", p)
			}
		}

		shouldNotMatch := []string{
			"BoxSet/CD2/cover.jpg",
			"BoxSet2/Disc 2/cover.png",
			"cover.jpg", // root "." should not be added as parent for top-level CD1
			"Other/cover.jpg",
		}
		for _, p := range shouldNotMatch {
			if m.matchesCover(p) || m.matchesAny(p) {
				t.Errorf("expected %q NOT to match multi-disc selection", p)
			}
		}
	})
}

func TestApplySelection_OfflineTorrentPriorities(t *testing.T) {
	storeDir := t.TempDir()
	pooled, err := newPooledFileStorage(storeDir)
	if err != nil {
		t.Fatalf("newPooledFileStorage: %v", err)
	}
	defer pooled.Close()

	cl := newOfflineClient(t, pooled)

	// 600-byte files with 1024-byte pieces ensure CD1/01.flac (0..600) and CD1/02.flac (600..1200)
	// share boundary piece 0, exercising applySelection's two-pass priority protection.
	specs := []testFileSpec{
		{relParts: []string{"CD1", "01.flac"}, data: bytes.Repeat([]byte("A"), 600)},
		{relParts: []string{"CD1", "02.flac"}, data: bytes.Repeat([]byte("B"), 600)},
		{relParts: []string{"CD1", "cover.jpg"}, data: bytes.Repeat([]byte("C"), 300)},
		{relParts: []string{"folder.png"}, data: bytes.Repeat([]byte("D"), 300)},
		{relParts: []string{"CD2", "01.flac"}, data: bytes.Repeat([]byte("E"), 600)},
		{relParts: []string{"CD2", "cover.jpg"}, data: bytes.Repeat([]byte("F"), 300)},
		{relParts: []string{"notes.txt"}, data: bytes.Repeat([]byte("G"), 200)},
	}
	mi := buildTestMetaInfo(t, "BoxRelease", 1024, specs)
	tr, err := cl.AddTorrent(mi)
	if err != nil {
		t.Fatalf("AddTorrent: %v", err)
	}
	<-tr.GotInfo()

	// Select only CD1/01.flac using mixed case and backslashes.
	applySelection(tr, false, []string{`boxrelease\cd1\01.FLAC`})

	wantSelected := map[string]bool{
		"BoxRelease/CD1/01.flac":   true,
		"BoxRelease/CD1/cover.jpg": true,
		"BoxRelease/folder.png":    true,
	}

	var firstTrack *torrent.File
	for _, f := range tr.Files() {
		if f.Path() == "BoxRelease/CD1/01.flac" {
			firstTrack = f
		}
		wantPrio := torrent.PiecePriorityNone
		if wantSelected[f.Path()] {
			wantPrio = torrent.PiecePriorityNormal
		}
		if got := f.Priority(); got != wantPrio {
			t.Errorf("file %q priority = %v, want %v", f.Path(), got, wantPrio)
		}
	}

	if firstTrack == nil {
		t.Fatal("first track not found")
	}
	// Piece 0 is shared by BoxRelease/CD1/01.flac (selected) and BoxRelease/CD1/02.flac (unselected).
	// Wait briefly for anacrolix/torrent's initial completion check/hasher on piece 0 to settle.
	var st torrent.PieceState
	deadline := time.Now().Add(2 * time.Second)
	for {
		st = tr.Piece(firstTrack.BeginPieceIndex()).State()
		if !st.Checking {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for piece %d initial check to finish: %+v", firstTrack.BeginPieceIndex(), st)
		}
		time.Sleep(5 * time.Millisecond)
	}
	if st.Priority != torrent.PiecePriorityNormal {
		t.Errorf("shared boundary piece %d state = %+v, want Priority=PiecePriorityNormal", firstTrack.BeginPieceIndex(), st)
	}

	// Verify downloadAll = true enables every file.
	applySelection(tr, true, nil)
	for _, f := range tr.Files() {
		if got := f.Priority(); got != torrent.PiecePriorityNormal {
			t.Errorf("downloadAll: file %q priority = %v, want PiecePriorityNormal", f.Path(), got)
		}
	}
}

func TestPooledFileStorage_ConcurrentReadWrite(t *testing.T) {
	baseDir := t.TempDir()
	s, err := newPooledFileStorage(baseDir)
	if err != nil {
		t.Fatalf("newPooledFileStorage: %v", err)
	}
	defer s.Close()

	const pieceLen = 1024
	specs := []testFileSpec{
		{relParts: []string{"sub1", "file1.bin"}, data: bytes.Repeat([]byte{0x11}, 1500)},
		{relParts: []string{"sub1", "file2.bin"}, data: bytes.Repeat([]byte{0x22}, 1500)},
		{relParts: []string{"sub2", "file3.bin"}, data: bytes.Repeat([]byte{0x33}, 1096)},
	}
	mi := buildTestMetaInfo(t, "ConcurrentAlbum", pieceLen, specs)
	info, err := mi.UnmarshalInfo()
	if err != nil {
		t.Fatalf("UnmarshalInfo: %v", err)
	}

	ti, err := s.OpenTorrent(&info, mi.HashInfoBytes())
	if err != nil {
		t.Fatalf("OpenTorrent: %v", err)
	}
	defer ti.Close()

	numPieces := info.NumPieces()
	expectedPieces := make([][]byte, numPieces)
	for i := 0; i < numPieces; i++ {
		p := info.Piece(i)
		buf := make([]byte, p.Length())
		for j := range buf {
			buf[j] = byte((i*31 + j) & 0xff)
		}
		expectedPieces[i] = buf
	}

	var wg sync.WaitGroup
	errCh := make(chan error, numPieces*2)

	for i := 0; i < numPieces; i++ {
		idx := i
		wg.Add(1)
		go func() {
			defer wg.Done()
			p := info.Piece(idx)
			pieceImpl := ti.Piece(p)
			payload := expectedPieces[idx]

			// Write in two halves concurrently/sequentially across boundary offsets.
			mid := len(payload) / 2
			if n, wErr := pieceImpl.WriteAt(payload[:mid], 0); wErr != nil || n != mid {
				errCh <- fmt.Errorf("piece %d WriteAt first half: n=%d err=%v", idx, n, wErr)
				return
			}
			if n, wErr := pieceImpl.WriteAt(payload[mid:], int64(mid)); wErr != nil || n != len(payload)-mid {
				errCh <- fmt.Errorf("piece %d WriteAt second half: n=%d err=%v", idx, n, wErr)
				return
			}

			got := make([]byte, len(payload))
			if n, rErr := pieceImpl.ReadAt(got, 0); rErr != nil || n != len(payload) {
				errCh <- fmt.Errorf("piece %d ReadAt: n=%d err=%v", idx, n, rErr)
				return
			}
			if !bytes.Equal(got, payload) {
				errCh <- fmt.Errorf("piece %d data mismatch", idx)
			}
		}()
	}

	wg.Wait()
	close(errCh)
	for e := range errCh {
		t.Error(e)
	}

	if err := ti.Flush(); err != nil {
		t.Fatalf("Flush failed: %v", err)
	}
}

func TestPooledFileStorage_PieceCompletionVerification(t *testing.T) {
	baseDir := t.TempDir()
	s, err := newPooledFileStorage(baseDir)
	if err != nil {
		t.Fatalf("newPooledFileStorage: %v", err)
	}
	defer s.Close()

	payload := bytes.Repeat([]byte("X"), 512)
	mi := buildTestMetaInfo(t, "VerifyRelease", 512, []testFileSpec{
		{relParts: []string{"track.flac"}, data: payload},
	})
	info, err := mi.UnmarshalInfo()
	if err != nil {
		t.Fatalf("UnmarshalInfo: %v", err)
	}
	ti, err := s.OpenTorrent(&info, mi.HashInfoBytes())
	if err != nil {
		t.Fatalf("OpenTorrent: %v", err)
	}
	defer ti.Close()

	piece := ti.Piece(info.Piece(0))
	if _, err := piece.WriteAt(payload, 0); err != nil {
		t.Fatalf("WriteAt: %v", err)
	}
	if err := piece.MarkComplete(); err != nil {
		t.Fatalf("MarkComplete: %v", err)
	}
	if comp := piece.Completion(); !comp.Ok || !comp.Complete {
		t.Fatalf("expected Complete=true, Ok=true, got %+v", comp)
	}

	diskPath := filepath.Join(baseDir, "VerifyRelease", "track.flac")
	s.ReleaseFile(diskPath)

	// Shrink underlying file below piece extent.
	if err := os.Truncate(diskPath, 100); err != nil {
		t.Fatalf("Truncate: %v", err)
	}
	if comp := piece.Completion(); comp.Complete {
		t.Fatalf("expected Complete=false after file shrink, got %+v", comp)
	}
	// Verify persistence of invalidated state in BoltDB.
	if rawComp, err := s.completion.Get(metainfo.PieceKey{InfoHash: mi.HashInfoBytes(), Index: 0}); err != nil || rawComp.Complete {
		t.Fatalf("expected persisted completion=false after shrink, got %+v err=%v", rawComp, err)
	}

	// Restore full file, mark complete again, then delete file.
	if _, err := piece.WriteAt(payload, 0); err != nil {
		t.Fatalf("WriteAt restore: %v", err)
	}
	if err := piece.MarkComplete(); err != nil {
		t.Fatalf("MarkComplete restore: %v", err)
	}
	if comp := piece.Completion(); !comp.Complete {
		t.Fatalf("expected Complete=true after restore, got %+v", comp)
	}

	s.ReleaseFile(diskPath)
	if err := os.Remove(diskPath); err != nil {
		t.Fatalf("os.Remove: %v", err)
	}
	if comp := piece.Completion(); comp.Complete {
		t.Fatalf("expected Complete=false after file deletion, got %+v", comp)
	}
}

func TestPooledFileStorage_LRUEviction(t *testing.T) {
	baseDir := t.TempDir()
	s, err := newPooledFileStorage(baseDir)
	if err != nil {
		t.Fatalf("newPooledFileStorage: %v", err)
	}
	defer s.Close()

	s.maxOpen = 3

	files := make([]string, 6)
	for i := range files {
		files[i] = filepath.Clean(filepath.Join(baseDir, fmt.Sprintf("f%d.bin", i)))
		h, err := s.acquire(files[i], true)
		if err != nil {
			t.Fatalf("acquire(%s): %v", files[i], err)
		}
		if _, err := h.file.WriteAt([]byte("data"), 0); err != nil {
			s.release(h)
			t.Fatalf("WriteAt(%s): %v", files[i], err)
		}
		s.release(h)

		s.mu.Lock()
		openCount := len(s.openMap)
		lruCount := s.lru.Len()
		s.mu.Unlock()
		if openCount > 3 || lruCount > 3 {
			t.Fatalf("pool exceeded maxOpen=3: openMap=%d lru=%d", openCount, lruCount)
		}
	}

	// Currently openMap holds f3, f4, f5 (LRU -> MRU: f3, f4, f5).
	// Touch f3 so it becomes MRU and f4 becomes the LRU victim.
	h3, err := s.acquire(files[3], false)
	if err != nil {
		t.Fatalf("re-acquire f3: %v", err)
	}
	s.release(h3)

	// Open a new file (f0): f4 should be evicted while f3, f5, f0 remain cached.
	h0, err := s.acquire(files[0], false)
	if err != nil {
		t.Fatalf("acquire f0: %v", err)
	}
	s.release(h0)

	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.openMap) != 3 {
		t.Fatalf("expected 3 handles in openMap, got %d", len(s.openMap))
	}
	if _, hasF4 := s.openMap[files[4]]; hasF4 {
		t.Errorf("expected LRU handle f4 to be evicted")
	}
	for _, idx := range []int{3, 5, 0} {
		if _, ok := s.openMap[files[idx]]; !ok {
			t.Errorf("expected handle f%d to remain in openMap", idx)
		}
	}
}

func TestPooledFileStorage_ReleaseFileAndPrefix(t *testing.T) {
	baseDir := t.TempDir()
	s, err := newPooledFileStorage(baseDir)
	if err != nil {
		t.Fatalf("newPooledFileStorage: %v", err)
	}
	defer s.Close()

	dirA := filepath.Join(baseDir, "AlbumA")
	dirB := filepath.Join(baseDir, "AlbumB")
	fileA1 := filepath.Clean(filepath.Join(dirA, "CD1", "01.flac"))
	fileA2 := filepath.Clean(filepath.Join(dirA, "CD1", "02.flac"))
	fileB1 := filepath.Clean(filepath.Join(dirB, "01.flac"))

	for _, p := range []string{fileA1, fileA2, fileB1} {
		h, err := s.acquire(p, true)
		if err != nil {
			t.Fatalf("acquire(%s): %v", p, err)
		}
		_, _ = h.file.WriteAt([]byte("audio"), 0)
		s.release(h)
	}

	// Release single file and verify immediate os.Remove succeeds (critical on Windows).
	s.ReleaseFile(fileA1)
	if err := os.Remove(fileA1); err != nil {
		t.Fatalf("os.Remove after ReleaseFile failed: %v", err)
	}

	s.mu.Lock()
	_, a1Open := s.openMap[fileA1]
	_, a2Open := s.openMap[fileA2]
	_, b1Open := s.openMap[fileB1]
	s.mu.Unlock()
	if a1Open || !a2Open || !b1Open {
		t.Fatalf("unexpected openMap state after ReleaseFile: a1=%v a2=%v b1=%v", a1Open, a2Open, b1Open)
	}

	// Release prefix dirA while holding fileA2 briefly in-use to test drain wait.
	hA2, err := s.acquire(fileA2, false)
	if err != nil {
		t.Fatalf("acquire fileA2: %v", err)
	}
	releasedDone := make(chan struct{})
	go func() {
		s.ReleasePrefix(dirA)
		close(releasedDone)
	}()

	// Give ReleasePrefix a moment to mark hA2 closing, then release handle.
	time.Sleep(25 * time.Millisecond)
	s.release(hA2)
	<-releasedDone

	if err := os.RemoveAll(dirA); err != nil {
		t.Fatalf("os.RemoveAll(dirA) after ReleasePrefix failed: %v", err)
	}

	s.mu.Lock()
	_, a2StillOpen := s.openMap[fileA2]
	_, b1StillOpen := s.openMap[fileB1]
	s.mu.Unlock()
	if a2StillOpen {
		t.Fatal("expected fileA2 to be removed from openMap")
	}
	if !b1StillOpen {
		t.Fatal("expected unrelated dirB handle to stay in openMap")
	}
}

func TestStore_LegacyMigrationAndHasColumn(t *testing.T) {
	db := openTestSQLiteDB(t, ":memory:")

	legacySchema := `
	CREATE TABLE managed_torrents (
		info_hash TEXT PRIMARY KEY,
		name TEXT NOT NULL,
		magnet_uri TEXT NOT NULL DEFAULT '',
		selected_paths TEXT NOT NULL DEFAULT '[]',
		state TEXT NOT NULL DEFAULT 'downloading',
		created_at DATETIME DEFAULT CURRENT_TIMESTAMP
	);`
	if _, err := db.Exec(legacySchema); err != nil {
		t.Fatalf("create legacy table: %v", err)
	}

	seedRows := []struct {
		hash, name, magnet, sel, state string
	}{
		{"h_dl_empty", "DL Empty", "magnet:?xt=urn:btih:1111", "[]", "downloading"},
		{"h_seed_blank", "Seed Blank", "magnet:?xt=urn:btih:2222", "", "seeding"},
		{"h_paused_empty", "Paused Empty", "magnet:?xt=urn:btih:3333", "[]", "paused"},
		{"h_dl_sel", "DL Selected", "magnet:?xt=urn:btih:4444", `["01.flac"]`, "downloading"},
		{"h_queued", "Queued Row", "magnet:?xt=urn:btih:5555", "[]", "queued"},
	}
	for _, r := range seedRows {
		if _, err := db.Exec(
			`INSERT INTO managed_torrents (info_hash, name, magnet_uri, selected_paths, state) VALUES (?, ?, ?, ?, ?)`,
			r.hash, r.name, r.magnet, r.sel, r.state,
		); err != nil {
			t.Fatalf("insert legacy row %s: %v", r.hash, err)
		}
	}

	e := &Engine{db: db}
	if e.hasColumn("managed_torrents", "download_all") {
		t.Fatal("expected download_all column to be absent before migration")
	}

	e.initDB()

	if !e.hasColumn("managed_torrents", "download_all") {
		t.Fatal("expected download_all column to exist after initDB")
	}
	if !e.hasColumn("managed_torrents", "DOWNLOAD_ALL") {
		t.Fatal("expected hasColumn to be case-insensitive")
	}
	if e.hasColumn("managed_torrents", "does_not_exist") {
		t.Fatal("expected hasColumn to return false for missing column")
	}

	// Verify exact SQL column values created by the migration UPDATE.
	wantCol := map[string]int{
		"h_dl_empty":     1,
		"h_seed_blank":   1,
		"h_paused_empty": 0,
		"h_dl_sel":       0,
	}
	for hash, want := range wantCol {
		var got int
		if err := db.QueryRow(`SELECT download_all FROM managed_torrents WHERE info_hash = ?`, hash).Scan(&got); err != nil {
			t.Fatalf("query download_all for %s: %v", hash, err)
		}
		if got != want {
			t.Errorf("SQL download_all for %s = %d, want %d", hash, got, want)
		}
	}

	var queuedCount int
	if err := db.QueryRow(`SELECT COUNT(*) FROM managed_torrents WHERE info_hash = 'h_queued'`).Scan(&queuedCount); err != nil {
		t.Fatalf("query queuedCount: %v", err)
	}
	if queuedCount != 0 {
		t.Fatalf("expected queued rows to be deleted on initDB, got count=%d", queuedCount)
	}

	loaded := e.loadStoredTorrents()
	if len(loaded) != 4 {
		t.Fatalf("loadStoredTorrents len = %d, want 4", len(loaded))
	}
	byHash := make(map[string]storedTorrent, len(loaded))
	for _, st := range loaded {
		byHash[st.infoHash] = st
	}
	if !byHash["h_dl_empty"].downloadAll || !byHash["h_seed_blank"].downloadAll {
		t.Errorf("expected downloading/seeding empty rows to load with downloadAll=true")
	}
	if byHash["h_paused_empty"].downloadAll || byHash["h_dl_sel"].downloadAll {
		t.Errorf("expected paused or selective rows to load with downloadAll=false")
	}
}

func TestStore_SaveAndLoadStatesAndTimestamps(t *testing.T) {
	db := openTestSQLiteDB(t, ":memory:")
	e := &Engine{db: db}
	e.initDB()

	tsSeed := time.Date(2025, 11, 20, 14, 30, 45, 0, time.UTC)
	tsPause := time.Date(2025, 11, 21, 9, 15, 10, 0, time.UTC)
	tsDl := time.Date(2025, 11, 22, 18, 5, 0, 0, time.UTC)

	e.saveTorrent("hash_seed", "Seed Album", "magnet:?xt=urn:btih:aaaa", nil, true, StateSeeding, tsSeed)
	e.saveTorrent("hash_pause", "Paused Album", "magnet:?xt=urn:btih:bbbb", []string{"CD1/01.flac"}, false, StatePaused, tsPause)
	e.saveTorrent("hash_dl", "DL Album", "magnet:?xt=urn:btih:cccc", []string{"02.mp3", "03.mp3"}, false, StateDownloading, tsDl)

	// Upsert with empty name/magnet should preserve existing name/magnet while updating state/flag/timestamp.
	tsPauseUpdated := tsPause.Add(2 * time.Hour)
	e.saveTorrent("hash_pause", "", "", []string{"CD1/01.flac", "CD1/02.flac"}, false, StatePaused, tsPauseUpdated)

	loaded := e.loadStoredTorrents()
	if len(loaded) != 3 {
		t.Fatalf("loaded len = %d, want 3", len(loaded))
	}
	// Ordered by created_at DESC: hash_dl (Nov 22), hash_pause (Nov 21), hash_seed (Nov 20).
	if loaded[0].infoHash != "hash_dl" || loaded[1].infoHash != "hash_pause" || loaded[2].infoHash != "hash_seed" {
		t.Fatalf("unexpected sort order: %+v", loaded)
	}

	byHash := make(map[string]storedTorrent, 3)
	for _, st := range loaded {
		byHash[st.infoHash] = st
	}

	sSeed := byHash["hash_seed"]
	if sSeed.state != StateSeeding || !sSeed.downloadAll || !sSeed.addedAt.Equal(tsSeed) {
		t.Errorf("seeding mismatch: %+v", sSeed)
	}

	sPause := byHash["hash_pause"]
	if sPause.state != StatePaused || sPause.downloadAll || sPause.name != "Paused Album" || sPause.magnetURI != "magnet:?xt=urn:btih:bbbb" || !sPause.addedAt.Equal(tsPauseUpdated) || len(sPause.selected) != 2 {
		t.Errorf("paused mismatch: %+v", sPause)
	}

	sDl := byHash["hash_dl"]
	if sDl.state != StateDownloading || sDl.downloadAll || !sDl.addedAt.Equal(tsDl) || len(sDl.selected) != 2 {
		t.Errorf("downloading mismatch: %+v", sDl)
	}
}

func TestExportFile_HardlinkAndSurvivesSourceDelete(t *testing.T) {
	e := newTestEngine(t, nil, false)

	src := filepath.Join(e.cacheDir, "Artist", "01.flac")
	dst := filepath.Join(e.exportDir, "Artist", "01.flac")
	content := []byte("lossless-flac-payload-bytes")

	// Write through pooledFileStorage so an OS handle stays cached before exportFile runs.
	h, err := e.storage.acquire(src, true)
	if err != nil {
		t.Fatalf("acquire src: %v", err)
	}
	if _, err := h.file.Write(content); err != nil {
		e.storage.release(h)
		t.Fatalf("write src: %v", err)
	}
	e.storage.release(h)

	if err := e.exportFile(src, dst); err != nil {
		t.Fatalf("exportFile: %v", err)
	}

	srcFi, err := os.Stat(src)
	if err != nil {
		t.Fatalf("stat src: %v", err)
	}
	dstFi, err := os.Stat(dst)
	if err != nil {
		t.Fatalf("stat dst: %v", err)
	}
	if !os.SameFile(srcFi, dstFi) {
		t.Errorf("expected zero-copy hardlink (os.SameFile=true) on same filesystem")
	}

	got, err := os.ReadFile(dst)
	if err != nil {
		t.Fatalf("ReadFile dst: %v", err)
	}
	if !bytes.Equal(got, content) {
		t.Fatalf("exported content mismatch: got %q, want %q", got, content)
	}

	// Deleting src in cacheDir must succeed immediately and leave dst intact.
	if err := os.Remove(src); err != nil {
		t.Fatalf("os.Remove(src) failed: %v", err)
	}
	gotAfterDelete, err := os.ReadFile(dst)
	if err != nil {
		t.Fatalf("ReadFile(dst) after deleting src failed: %v", err)
	}
	if !bytes.Equal(gotAfterDelete, content) {
		t.Fatalf("dst content changed after deleting src")
	}
}

func TestCopyFileAtomic(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "src.bin")
	dst := filepath.Join(dir, "nested", "out", "dst.bin")

	firstData := []byte("old-stale-content")
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		t.Fatalf("mkdir dst: %v", err)
	}
	if err := os.WriteFile(dst, firstData, 0o644); err != nil {
		t.Fatalf("write initial dst: %v", err)
	}

	newData := bytes.Repeat([]byte("atomic-copy-"), 128)
	if err := os.WriteFile(src, newData, 0o644); err != nil {
		t.Fatalf("write src: %v", err)
	}

	if err := copyFileAtomic(src, dst); err != nil {
		t.Fatalf("copyFileAtomic: %v", err)
	}

	got, err := os.ReadFile(dst)
	if err != nil {
		t.Fatalf("ReadFile(dst): %v", err)
	}
	if !bytes.Equal(got, newData) {
		t.Fatalf("copied data mismatch")
	}

	entries, err := os.ReadDir(filepath.Dir(dst))
	if err != nil {
		t.Fatalf("ReadDir: %v", err)
	}
	for _, ent := range entries {
		if strings.Contains(ent.Name(), ".tmp-") {
			t.Errorf("unexpected leftover temp file %q", ent.Name())
		}
	}
}

func TestSpeedLimits_SetGetAndPersistence(t *testing.T) {
	db := openTestSQLiteDB(t, ":memory:")
	e := newTestEngine(t, db, false)
	e.initDB()

	dl, ul := e.GetSpeedLimits()
	if dl != 0 || ul != 0 {
		t.Fatalf("initial limits = (%d, %d), want (0, 0)", dl, ul)
	}

	e.SetDownloadLimit(500)
	e.SetUploadLimit(128)
	dl, ul = e.GetSpeedLimits()
	if dl != 500 || ul != 128 {
		t.Fatalf("GetSpeedLimits = (%d, %d), want (500, 128)", dl, ul)
	}
	if e.downloadLimiter.Limit() != rate.Limit(500*1024) {
		t.Errorf("downloadLimiter.Limit() = %v, want %v", e.downloadLimiter.Limit(), rate.Limit(500*1024))
	}
	if e.uploadLimiter.Limit() != rate.Limit(128*1024) {
		t.Errorf("uploadLimiter.Limit() = %v, want %v", e.uploadLimiter.Limit(), rate.Limit(128*1024))
	}

	// Verify DB persistence via restoreSpeedLimits on a second engine instance.
	e2 := newTestEngine(t, db, false)
	e2.restoreSpeedLimits()
	dl2, ul2 := e2.GetSpeedLimits()
	if dl2 != 500 || ul2 != 128 {
		t.Fatalf("restored limits = (%d, %d), want (500, 128)", dl2, ul2)
	}

	// Negative limits clamp to 0 (unlimited).
	e.SetDownloadLimit(-25)
	e.SetUploadLimit(-1)
	dl, ul = e.GetSpeedLimits()
	if dl != 0 || ul != 0 {
		t.Fatalf("clamped limits = (%d, %d), want (0, 0)", dl, ul)
	}
	if e.downloadLimiter.Limit() != rate.Inf || e.uploadLimiter.Limit() != rate.Inf {
		t.Errorf("expected rate.Inf when limit is 0")
	}
}

func TestCacheManagement_EnforceAndClear(t *testing.T) {
	db := openTestSQLiteDB(t, ":memory:")
	e := newTestEngine(t, db, true)
	e.initDB()

	addOfflineTorrent := func(name string, state TorrentState, size int) (string, string) {
		mi := buildTestMetaInfo(t, name, 4096, []testFileSpec{
			{relParts: []string{"track.flac"}, data: bytes.Repeat([]byte{0x5a}, size)},
		})
		tr, err := e.client.AddTorrent(mi)
		if err != nil {
			t.Fatalf("AddTorrent(%s): %v", name, err)
		}
		<-tr.GotInfo()

		hash := tr.InfoHash().HexString()
		e.mu.Lock()
		e.torrents[hash] = &ManagedTorrent{
			T:        tr,
			InfoHash: hash,
			Name:     name,
			State:    state,
		}
		e.mu.Unlock()

		relPath := filepath.Join(name, "track.flac")
		absPath := filepath.Join(e.cacheDir, relPath)
		if err := os.MkdirAll(filepath.Dir(absPath), 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", absPath, err)
		}
		if err := os.WriteFile(absPath, bytes.Repeat([]byte{0x5a}, size), 0o644); err != nil {
			t.Fatalf("write %s: %v", absPath, err)
		}
		metaPath := filepath.Join(e.cacheDir, hash+".torrent")
		if err := os.WriteFile(metaPath, []byte("metainfo-stub"), 0o644); err != nil {
			t.Fatalf("write meta %s: %v", metaPath, err)
		}
		return hash, absPath
	}

	const fileSize = 600 * 1024 // 600 KB each -> total > 1 MB
	dlHash, dlFile := addOfflineTorrent("DLAlbum", StateDownloading, fileSize)
	seedHash, seedFile := addOfflineTorrent("SeedAlbum", StateSeeding, fileSize)
	pausedHash, pausedFile := addOfflineTorrent("PausedAlbum", StatePaused, fileSize)

	orphanFile := filepath.Join(e.cacheDir, "orphan", "old.flac")
	if err := os.MkdirAll(filepath.Dir(orphanFile), 0o755); err != nil {
		t.Fatalf("mkdir orphan: %v", err)
	}
	if err := os.WriteFile(orphanFile, bytes.Repeat([]byte{0x1f}, fileSize), 0o644); err != nil {
		t.Fatalf("write orphan: %v", err)
	}

	// Make orphan oldest, paused second-oldest, so EnforceCacheLimit(1 MB) evicts them first.
	now := time.Now()
	_ = os.Chtimes(orphanFile, now.Add(-4*time.Hour), now.Add(-4*time.Hour))
	_ = os.Chtimes(pausedFile, now.Add(-3*time.Hour), now.Add(-3*time.Hour))
	_ = os.Chtimes(filepath.Join(e.cacheDir, pausedHash+".torrent"), now.Add(-2*time.Hour), now.Add(-2*time.Hour))

	dhtNodesPath := filepath.Join(e.cacheDir, "dht-nodes.json")
	if err := os.WriteFile(dhtNodesPath, []byte("[]"), 0o644); err != nil {
		t.Fatalf("write dht-nodes.json: %v", err)
	}

	// Unrelated file in exportDir must never be touched by cache pruning or ClearCache.
	exportKeep := filepath.Join(e.exportDir, "KeepMe", "01.flac")
	if err := os.MkdirAll(filepath.Dir(exportKeep), 0o755); err != nil {
		t.Fatalf("mkdir exportKeep: %v", err)
	}
	if err := os.WriteFile(exportKeep, []byte("exported-music"), 0o644); err != nil {
		t.Fatalf("write exportKeep: %v", err)
	}

	statsBefore := e.GetCacheStats()
	if statsBefore.LimitMB != 0 || statsBefore.SizeBytes < int64(4*fileSize) {
		t.Fatalf("unexpected initial CacheStats: %+v", statsBefore)
	}

	// SetCacheLimitMB(1) triggers EnforceCacheLimit: 1.2 MB of protected DL + Seed remains,
	// while orphan and paused files (~1.2 MB) are evicted.
	if err := e.SetCacheLimitMB(1); err != nil {
		t.Fatalf("SetCacheLimitMB: %v", err)
	}
	statsAfterEnforce := e.GetCacheStats()
	if statsAfterEnforce.LimitMB != 1 {
		t.Fatalf("LimitMB = %d, want 1", statsAfterEnforce.LimitMB)
	}
	if _, err := os.Stat(orphanFile); !os.IsNotExist(err) {
		t.Errorf("expected orphanFile to be evicted by EnforceCacheLimit")
	}
	if _, err := os.Stat(pausedFile); !os.IsNotExist(err) {
		t.Errorf("expected pausedFile to be evicted by EnforceCacheLimit")
	}
	if _, err := os.Stat(dlFile); err != nil {
		t.Errorf("expected downloading file to be protected by EnforceCacheLimit: %v", err)
	}
	if _, err := os.Stat(seedFile); err != nil {
		t.Errorf("expected seeding file to be protected by EnforceCacheLimit: %v", err)
	}
	if _, err := os.Stat(filepath.Join(e.cacheDir, dlHash+".torrent")); err != nil {
		t.Errorf("expected downloading .torrent to be protected: %v", err)
	}
	if _, err := os.Stat(filepath.Join(e.cacheDir, seedHash+".torrent")); err != nil {
		t.Errorf("expected seeding .torrent to be protected: %v", err)
	}
	if _, err := os.Stat(dhtNodesPath); err != nil {
		t.Errorf("expected dht-nodes.json to be protected: %v", err)
	}

	// ClearCache("") removes non-downloading files (including StateSeeding), keeps StateDownloading and exportDir.
	freed, err := e.ClearCache("")
	if err != nil {
		t.Fatalf("ClearCache: %v", err)
	}
	if freed < int64(fileSize) {
		t.Errorf("expected ClearCache to free at least seeding file (%d bytes), freed=%d", fileSize, freed)
	}
	if _, err := os.Stat(seedFile); !os.IsNotExist(err) {
		t.Errorf("expected seeding file to be removed by ClearCache")
	}
	if _, err := os.Stat(filepath.Join(e.cacheDir, seedHash+".torrent")); !os.IsNotExist(err) {
		t.Errorf("expected seeding .torrent to be removed by ClearCache")
	}
	if _, err := os.Stat(dlFile); err != nil {
		t.Errorf("expected downloading file to remain after ClearCache: %v", err)
	}
	if _, err := os.Stat(dhtNodesPath); err != nil {
		t.Errorf("expected dht-nodes.json to remain after ClearCache: %v", err)
	}
	if _, err := os.Stat(exportKeep); err != nil {
		t.Errorf("expected exportDir file to remain untouched after ClearCache: %v", err)
	}
}

func TestSetExportDir(t *testing.T) {
	base := t.TempDir()
	initialExport := filepath.Join(base, "music-1")
	e := &Engine{
		cacheDir:  filepath.Join(base, "cache"),
		exportDir: initialExport,
	}

	if got := e.GetDownloadDir(); got != initialExport {
		t.Fatalf("expected initial GetDownloadDir=%q, got %q", initialExport, got)
	}
	if err := e.SetExportDir("   "); err == nil {
		t.Fatalf("expected error for empty export directory")
	}

	nextExport := filepath.Join(base, "music-2", "nested")
	if err := e.SetExportDir(nextExport); err != nil {
		t.Fatalf("SetExportDir: %v", err)
	}
	if got := e.GetDownloadDir(); got != filepath.Clean(nextExport) {
		t.Fatalf("expected updated GetDownloadDir=%q, got %q", filepath.Clean(nextExport), got)
	}
	if fi, err := os.Stat(nextExport); err != nil || !fi.IsDir() {
		t.Fatalf("expected SetExportDir to create directory %q: %v", nextExport, err)
	}

	// Verify GetFileDiskPath resolves against the updated exportDir.
	trackRel := filepath.Join("Artist", "01.flac")
	trackAbs := filepath.Join(nextExport, trackRel)
	if err := os.MkdirAll(filepath.Dir(trackAbs), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(trackAbs, []byte("audio"), 0o644); err != nil {
		t.Fatalf("write exported track: %v", err)
	}
	if got := e.GetFileDiskPath("hash", trackRel); got != trackAbs {
		t.Errorf("expected GetFileDiskPath=%q, got %q", trackAbs, got)
	}
}
