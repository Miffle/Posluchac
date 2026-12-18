package torrent

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/anacrolix/torrent"
	"github.com/anacrolix/torrent/metainfo"
	"github.com/user/torrent-player/internal/logger"
)

// resolveTorrentByHashLocked looks up a torrent in managed torrents first, then pending torrents.
// Caller must hold e.mu (read or write lock). Returns (t, isManaged).
func (e *Engine) resolveTorrentByHashLocked(infoHash string) (*torrent.Torrent, bool) {
	candidates := [3]string{infoHash, strings.ToLower(infoHash), strings.ToUpper(infoHash)}
	for _, h := range candidates {
		if mt, ok := e.torrents[h]; ok && mt != nil && mt.T != nil {
			return mt.T, true
		}
	}
	for _, h := range candidates {
		if pt, ok := e.pendingTorrents[h]; ok && pt != nil {
			return pt, false
		}
	}
	return nil, false
}

// matchTorrentFile finds a file inside t by normalized relative path first, then by filename.
func matchTorrentFile(t *torrent.Torrent, fileName string) *torrent.File {
	if t == nil || t.Info() == nil {
		return nil
	}
	normTarget := normalizeRelPath(fileName)
	baseTarget := filepath.Base(normTarget)
	files := t.Files()

	for _, f := range files {
		fNorm := normalizeRelPath(f.Path())
		if f.Path() == fileName || fNorm == normTarget {
			return f
		}
	}
	for _, f := range files {
		if strings.EqualFold(normalizeRelPath(f.Path()), normTarget) {
			return f
		}
	}
	for _, f := range files {
		fNorm := normalizeRelPath(f.Path())
		fBase := filepath.Base(fNorm)
		if fBase == baseTarget || filepath.Base(f.Path()) == fileName || strings.EqualFold(fBase, baseTarget) {
			return f
		}
	}
	return nil
}

// AddMagnetPending adds a torrent for inspection/metadata resolution ONLY.
// If the torrent is already managed or pending with metadata, it returns its file list immediately.
func (e *Engine) AddMagnetPending(magnetURI string) (string, []FileInfo, error) {
	spec, err := torrent.TorrentSpecFromMagnetUri(magnetURI)
	if err != nil {
		return "", nil, fmt.Errorf("add magnet: %w", err)
	}

	infoHash := spec.InfoHash.HexString()

	e.mu.RLock()
	existingT, _ := e.resolveTorrentByHashLocked(infoHash)
	e.mu.RUnlock()
	if existingT != nil && existingT.Info() != nil {
		return infoHash, e.buildFileList(existingT, infoHash, false), nil
	}

	metaPath := filepath.Join(e.cacheDir, infoHash+".torrent")
	var t *torrent.Torrent
	if _, statErr := os.Stat(metaPath); statErr == nil {
		t, _ = e.client.AddTorrentFromFile(metaPath)
	}

	if t == nil {
		spec.DisallowDataDownload = true
		spec.DisallowDataUpload = true
		injectPublicTrackers(spec)

		var addErr error
		t, _, addErr = e.client.AddTorrentSpec(spec)
		if addErr != nil {
			return "", nil, fmt.Errorf("add magnet: %w", addErr)
		}
	}

	t.AddTrackers(defaultPublicTrackers)
	t.DisallowDataDownload()
	t.DisallowDataUpload()

	select {
	case <-t.GotInfo():
	case <-time.After(35 * time.Second):
		st := t.Stats()
		logger.Warn("torrent", "AddMagnetPending metadata timeout for %s (peers total=%d active=%d halfOpen=%d)",
			infoHash, st.TotalPeers, st.ActivePeers, st.HalfOpenPeers)
		if existingT == nil {
			t.Drop()
		}
		return "", nil, fmt.Errorf("таймаут получения списка файлов (нет активных пиров для передачи метаданных)")
	}

	if info := t.Info(); info != nil {
		logger.Debug("torrent", "AddMagnetPending got info: %s (%q) files=%d pieces=%d pieceLen=%d",
			t.InfoHash().HexString(), t.Name(), len(t.Files()), t.NumPieces(), info.PieceLength)
	}

	e.saveTorrentMetainfo(t)

	t.CancelPieces(0, t.NumPieces())
	for _, f := range t.Files() {
		f.SetPriority(torrent.PiecePriorityNone)
	}
	t.AllowDataDownload()
	if !e.noUpload {
		t.AllowDataUpload()
	}
	t.SetMaxEstablishedConns(pendingConnLimit)

	infoHash = t.InfoHash().HexString()

	e.mu.Lock()
	if _, managed := e.torrents[infoHash]; !managed {
		e.pendingTorrents[infoHash] = t
	}
	e.mu.Unlock()

	return infoHash, e.buildFileList(t, infoHash, false), nil
}

// AddTorrentFilePending adds a .torrent file for inspection/metadata resolution ONLY.
func (e *Engine) AddTorrentFilePending(filePath string) (string, []FileInfo, error) {
	mi, err := metainfo.LoadFromFile(filePath)
	if err != nil {
		return "", nil, fmt.Errorf("load torrent file: %w", err)
	}

	infoHash := mi.HashInfoBytes().HexString()

	e.mu.RLock()
	existingT, _ := e.resolveTorrentByHashLocked(infoHash)
	e.mu.RUnlock()
	if existingT != nil && existingT.Info() != nil {
		return infoHash, e.buildFileList(existingT, infoHash, false), nil
	}

	spec := torrent.TorrentSpecFromMetaInfo(mi)
	spec.DisallowDataDownload = true
	spec.DisallowDataUpload = true
	injectPublicTrackers(spec)

	t, _, err := e.client.AddTorrentSpec(spec)
	if err != nil {
		return "", nil, fmt.Errorf("add torrent spec: %w", err)
	}

	t.AddTrackers(defaultPublicTrackers)
	t.DisallowDataDownload()
	t.DisallowDataUpload()

	select {
	case <-t.GotInfo():
	case <-time.After(15 * time.Second):
		logger.Warn("torrent", "AddTorrentFilePending GotInfo timeout for %s", infoHash)
		if existingT == nil {
			t.Drop()
		}
		return "", nil, fmt.Errorf("таймаут чтения .torrent")
	}
	if info := t.Info(); info != nil {
		logger.Debug("torrent", "AddTorrentFilePending got info: %s (%q) files=%d pieces=%d pieceLen=%d",
			t.InfoHash().HexString(), t.Name(), len(t.Files()), t.NumPieces(), info.PieceLength)
	}

	e.saveTorrentMetainfo(t)

	t.CancelPieces(0, t.NumPieces())
	for _, f := range t.Files() {
		f.SetPriority(torrent.PiecePriorityNone)
	}
	t.AllowDataDownload()
	if !e.noUpload {
		t.AllowDataUpload()
	}
	t.SetMaxEstablishedConns(pendingConnLimit)

	infoHash = t.InfoHash().HexString()

	e.mu.Lock()
	if _, managed := e.torrents[infoHash]; !managed {
		e.pendingTorrents[infoHash] = t
	}
	e.mu.Unlock()

	return infoHash, e.buildFileList(t, infoHash, false), nil
}

// CancelPendingTorrent drops a pending preview torrent without saving or downloading it.
func (e *Engine) CancelPendingTorrent(infoHash string) {
	e.mu.Lock()
	defer e.mu.Unlock()

	for _, key := range []string{infoHash, strings.ToLower(infoHash), strings.ToUpper(infoHash)} {
		if t, ok := e.pendingTorrents[key]; ok {
			delete(e.pendingTorrents, key)
			if _, isManaged := e.torrents[key]; !isManaged && t != nil {
				t.Drop()
			}
			return
		}
	}
}

// OpenFileReader returns an io.ReadSeekCloser for low-latency audio streaming.
// It prioritizes initial header pieces and the final piece, and supports both
// active managed torrents and pending preview torrents.
func (e *Engine) OpenFileReader(infoHash, fileName string) (io.ReadSeekCloser, error) {
	e.mu.RLock()
	t, isManaged := e.resolveTorrentByHashLocked(infoHash)
	e.mu.RUnlock()

	if t == nil {
		return nil, fmt.Errorf("torrent %s not found", infoHash)
	}

	t.AllowDataDownload()
	if !e.noUpload {
		t.AllowDataUpload()
	}
	t.AddTrackers(defaultPublicTrackers)

	targetFile := matchTorrentFile(t, fileName)
	if targetFile == nil {
		return nil, fmt.Errorf("file %q not found in torrent %s", fileName, infoHash)
	}

	if !isManaged {
		t.SetMaxEstablishedConns(downloadConnLimit)
		for _, f := range t.Files() {
			if f != targetFile && f.BytesCompleted() < f.Length() {
				f.SetPriority(torrent.PiecePriorityNone)
			}
		}
	}

	targetFile.SetPriority(torrent.PiecePriorityHigh)
	t.DownloadPieces(targetFile.BeginPieceIndex(), targetFile.EndPieceIndex())
	targetFile.Download()

	begin := targetFile.BeginPieceIndex()
	end := targetFile.EndPieceIndex()

	for i := begin; i < end && i < begin+4; i++ {
		t.Piece(i).SetPriority(torrent.PiecePriorityNow)
	}
	if end > begin {
		t.Piece(end - 1).SetPriority(torrent.PiecePriorityNow)
	}

	readahead := int64(8 * 1024 * 1024)
	if fLen := targetFile.Length(); fLen > 0 && fLen < readahead {
		readahead = fLen
	}
	r := targetFile.NewReader()
	r.SetResponsive()
	r.SetReadahead(readahead)
	logger.Debug("torrent", "OpenFileReader: hash=%s file=%q size=%d pieces=[%d..%d) readahead=%d managed=%v",
		infoHash, targetFile.Path(), targetFile.Length(), begin, end, readahead, isManaged)
	return r, nil
}

// prebufferBytes is the approximate prefix size prioritized for upcoming tracks.
const prebufferBytes = int64(1024 * 1024) // 1 MiB

// PrebufferFile prioritizes the first ~1 MiB of an upcoming track's pieces in a
// non-blocking way without starving the currently playing track or spawning goroutines.
func (e *Engine) PrebufferFile(infoHash, filePath string) {
	if e == nil || infoHash == "" || filePath == "" {
		return
	}

	e.mu.RLock()
	t, isManaged := e.resolveTorrentByHashLocked(infoHash)
	e.mu.RUnlock()

	if t == nil {
		return
	}
	info := t.Info()
	if info == nil || info.PieceLength <= 0 {
		return
	}

	targetFile := matchTorrentFile(t, filePath)
	if targetFile == nil || targetFile.Length() <= 0 || targetFile.BytesCompleted() >= targetFile.Length() {
		return
	}

	begin := targetFile.BeginPieceIndex()
	end := targetFile.EndPieceIndex()
	if end <= begin {
		return
	}

	t.AllowDataDownload()
	if !e.noUpload {
		t.AllowDataUpload()
	}

	pieceLen := info.PieceLength
	firstPieceAvail := pieceLen - (targetFile.Offset() % pieceLen)
	if firstPieceAvail <= 0 {
		firstPieceAvail = pieceLen
	}

	var covered int64
	prioritized := 0
	for i := begin; i < end && covered < prebufferBytes; i++ {
		p := t.Piece(i)
		if !p.State().Complete {
			p.SetPriority(torrent.PiecePriorityReadahead)
			prioritized++
		}
		if i == begin {
			covered += firstPieceAvail
		} else {
			covered += pieceLen
		}
	}

	if prioritized > 0 {
		logger.Debug("torrent", "PrebufferFile: hash=%s file=%q prioritized=%d covered=%d managed=%v",
			infoHash, targetFile.Path(), prioritized, covered, isManaged)
	}
}

// ExportStreamedFile ensures a specific file from a torrent is completely downloaded
// and exported (via hard link or atomic copy) to destDir.
func (e *Engine) ExportStreamedFile(infoHash, fileName, destDir string, timeout time.Duration) (string, error) {
	if destDir == "" {
		destDir = e.GetDownloadDir()
	}
	if timeout <= 0 {
		timeout = 60 * time.Second
	}

	e.mu.RLock()
	t, _ := e.resolveTorrentByHashLocked(infoHash)
	e.mu.RUnlock()

	if t == nil {
		return "", fmt.Errorf("torrent %s not found", infoHash)
	}

	t.AllowDataDownload()
	if !e.noUpload {
		t.AllowDataUpload()
	}
	t.AddTrackers(defaultPublicTrackers)

	targetFile := matchTorrentFile(t, fileName)
	if targetFile == nil {
		return "", fmt.Errorf("file %q not found in torrent %s", fileName, infoHash)
	}

	dst := filepath.Join(destDir, targetFile.Path())
	if fi, err := os.Stat(dst); err == nil && fi.Size() >= targetFile.Length() && targetFile.Length() > 0 {
		return dst, nil
	}

	targetFile.SetPriority(torrent.PiecePriorityNow)
	targetFile.Download()

	begin := targetFile.BeginPieceIndex()
	end := targetFile.EndPieceIndex()
	for i := begin; i < end; i++ {
		t.Piece(i).SetPriority(torrent.PiecePriorityNow)
	}

	deadline := time.Now().Add(timeout)
	for targetFile.BytesCompleted() < targetFile.Length() && targetFile.Length() > 0 {
		if time.Now().After(deadline) {
			return "", fmt.Errorf("timeout waiting for file download to complete (%d/%d bytes)",
				targetFile.BytesCompleted(), targetFile.Length())
		}
		time.Sleep(150 * time.Millisecond)
	}

	src := filepath.Join(e.cacheDir, targetFile.Path())
	if fi, err := os.Stat(src); err != nil || (targetFile.Length() > 0 && fi.Size() < targetFile.Length()) {
		return "", fmt.Errorf("cached file not ready on disk: %w", err)
	}

	if err := e.exportFile(src, dst); err != nil {
		return "", fmt.Errorf("failed to export file to destination: %w", err)
	}
	e.notifyFileExported(dst)

	// Also export any completed album art residing in the same folder.
	targetDir := filepath.Dir(targetFile.Path())
	for _, f := range t.Files() {
		if f.Length() > 0 && f.BytesCompleted() == f.Length() && isCoverImageFile(f.Path()) {
			if filepath.Dir(f.Path()) == targetDir || targetDir == "." {
				imgSrc := filepath.Join(e.cacheDir, f.Path())
				imgDst := filepath.Join(destDir, f.Path())
				_ = e.exportFile(imgSrc, imgDst)
			}
		}
	}

	return dst, nil
}

// FindTorrentForLocalFile tries to match a local audio file on disk against loaded or pending torrents.
// Returns (infoHash, relativeTorrentFilePath, true) on match.
func (e *Engine) FindTorrentForLocalFile(localPath, exportDir string) (string, string, bool) {
	if localPath == "" {
		return "", "", false
	}
	var fileSize int64
	if fi, err := os.Stat(localPath); err == nil && !fi.IsDir() {
		fileSize = fi.Size()
	}

	relNorm := ""
	if exportDir != "" {
		if rel, err := filepath.Rel(exportDir, localPath); err == nil && !strings.HasPrefix(rel, "..") {
			relNorm = strings.ToLower(normalizeRelPath(rel))
		}
	}
	baseLower := strings.ToLower(filepath.Base(localPath))

	matchFiles := func(hash string, t *torrent.Torrent) (string, string, bool) {
		if t == nil || t.Info() == nil {
			return "", "", false
		}
		var baseMatchPath string
		for _, f := range t.Files() {
			fpNorm := strings.ToLower(normalizeRelPath(f.Path()))
			if relNorm != "" && fpNorm == relNorm {
				return hash, f.Path(), true
			}
			if strings.ToLower(filepath.Base(f.Path())) == baseLower {
				if fileSize > 0 && f.Length() == fileSize {
					return hash, f.Path(), true
				}
				if baseMatchPath == "" {
					baseMatchPath = f.Path()
				}
			}
		}
		if baseMatchPath != "" {
			return hash, baseMatchPath, true
		}
		return "", "", false
	}

	e.mu.RLock()
	defer e.mu.RUnlock()

	for hash, mt := range e.torrents {
		if h, p, ok := matchFiles(hash, mt.T); ok {
			return h, p, true
		}
	}
	for hash, pt := range e.pendingTorrents {
		if h, p, ok := matchFiles(hash, pt); ok {
			return h, p, true
		}
	}
	return "", "", false
}
