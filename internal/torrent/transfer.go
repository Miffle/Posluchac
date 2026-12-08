package torrent

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/anacrolix/torrent"
	"github.com/user/torrent-player/internal/logger"
)

const (
	downloadConnLimit = 120
	seedingConnIdle   = 32
	seedingConnBusy   = 8
	pendingConnLimit  = 60
)

// applySelection enforces piece priorities for mt using a two-pass strategy:
// Pass 1 disables all files; Pass 2 enables matched tracks and accompanying covers.
// Two passes prevent an unselected file sharing a boundary piece from overriding a selected file.
func applySelection(t *torrent.Torrent, downloadAll bool, selectedPaths []string) {
	if t == nil || t.Info() == nil {
		return
	}
	matcher := newSelectionMatcher(downloadAll, selectedPaths)
	files := t.Files()

	for _, f := range files {
		f.SetPriority(torrent.PiecePriorityNone)
	}
	for _, f := range files {
		if matcher.matchesAny(f.Path()) {
			f.SetPriority(torrent.PiecePriorityNormal)
			t.DownloadPieces(f.BeginPieceIndex(), f.EndPieceIndex())
			f.Download()
		}
	}
}

// rebalanceConnectionBudgets dynamically caps seeding torrents when active downloads
// or preview streams need half-open dial slots and NAT table headroom.
func (e *Engine) rebalanceConnectionBudgets() {
	e.mu.RLock()
	hasDownloading := false
	for _, mt := range e.torrents {
		if mt.State == StateDownloading {
			hasDownloading = true
			break
		}
	}
	torrentsSnapshot := make([]*ManagedTorrent, 0, len(e.torrents))
	for _, mt := range e.torrents {
		torrentsSnapshot = append(torrentsSnapshot, mt)
	}
	e.mu.RUnlock()

	seedCap := seedingConnIdle
	if hasDownloading {
		seedCap = seedingConnBusy
	}
	if e.noUpload {
		seedCap = 0
	}

	for _, mt := range torrentsSnapshot {
		if mt.T == nil {
			continue
		}
		switch mt.State {
		case StatePaused:
			mt.T.SetMaxEstablishedConns(0)
		case StateSeeding:
			mt.T.SetMaxEstablishedConns(seedCap)
		case StateDownloading:
			mt.T.SetMaxEstablishedConns(downloadConnLimit)
		}
	}
}

func (e *Engine) restoreTorrents() {
	list := e.loadStoredTorrents()
	for _, item := range list {
		if item.magnetURI == "" || item.state == StateQueued {
			continue
		}

		metaPath := filepath.Join(e.cacheDir, item.infoHash+".torrent")
		var t *torrent.Torrent
		if _, err := os.Stat(metaPath); err == nil {
			t, _ = e.client.AddTorrentFromFile(metaPath)
		}
		if t == nil {
			if spec, specErr := torrent.TorrentSpecFromMagnetUri(item.magnetURI); specErr == nil {
				injectPublicTrackers(spec)
				t, _, _ = e.client.AddTorrentSpec(spec)
			}
			if t == nil {
				var addErr error
				t, addErr = e.client.AddMagnet(item.magnetURI)
				if addErr != nil {
					continue
				}
			}
		}
		t.AddTrackers(defaultPublicTrackers)

		infoHash := t.InfoHash().HexString()
		state := item.state
		if state == "" {
			state = StateDownloading
		}

		mt := &ManagedTorrent{
			T:             t,
			InfoHash:      infoHash,
			Name:          item.name,
			MagnetURI:     item.magnetURI,
			State:         state,
			SelectedPaths: item.selected,
			DownloadAll:   item.downloadAll,
			AddedAt:       item.addedAt,
		}

		e.mu.Lock()
		e.torrents[infoHash] = mt
		e.mu.Unlock()

		go e.initRestoredTorrent(mt)
	}
	e.rebalanceConnectionBudgets()
}

func (e *Engine) initRestoredTorrent(mt *ManagedTorrent) {
	t := mt.T
	select {
	case <-t.GotInfo():
	case <-time.After(90 * time.Second):
		return
	}

	e.saveTorrentMetainfo(t)

	e.mu.Lock()
	if mt.Name == "" || mt.Name == mt.InfoHash {
		mt.Name = t.Name()
		e.saveTorrent(mt.InfoHash, mt.Name, mt.MagnetURI, mt.SelectedPaths, mt.DownloadAll, mt.State, mt.AddedAt)
	}
	savedState := mt.State
	downloadAll := mt.DownloadAll
	selectedPaths := append([]string(nil), mt.SelectedPaths...)
	e.mu.Unlock()

	if savedState == StatePaused {
		t.CancelPieces(0, t.NumPieces())
		t.DisallowDataDownload()
		t.DisallowDataUpload()
		t.SetMaxEstablishedConns(0)
		return
	}

	if e.syncExportToCache(t) {
		t.VerifyData()
	}

	if savedState == StateSeeding {
		// Preserve seeding state: keep pieces completed, don't reset AddedAt or re-trigger download loops.
		t.AllowDataUpload()
		if e.noUpload {
			t.DisallowDataUpload()
		}
		e.rebalanceConnectionBudgets()
		return
	}

	t.AllowDataDownload()
	if !e.noUpload {
		t.AllowDataUpload()
	}
	applySelection(t, downloadAll, selectedPaths)
	e.rebalanceConnectionBudgets()
}

// DownloadSelectedFiles starts or updates selective or full download for an existing
// or pending torrent. Passing an empty selectedPaths promotes the torrent to DownloadAll.
func (e *Engine) DownloadSelectedFiles(infoHash string, selectedPaths []string) error {
	e.mu.Lock()
	mt, ok := e.torrents[infoHash]
	if !ok {
		t, pendingOk := e.pendingTorrents[infoHash]
		if !pendingOk {
			e.mu.Unlock()
			return fmt.Errorf("torrent %s not found", infoHash)
		}
		delete(e.pendingTorrents, infoHash)

		ih := t.InfoHash()
		magnet := ""
		if t.Info() != nil {
			magnet = t.Metainfo().Magnet(&ih, t.Info()).String()
		}
		mt = &ManagedTorrent{
			T:             t,
			InfoHash:      infoHash,
			Name:          t.Name(),
			MagnetURI:     magnet,
			State:         StateDownloading,
			SelectedPaths: append([]string(nil), selectedPaths...),
			DownloadAll:   len(selectedPaths) == 0,
			AddedAt:       time.Now(),
		}
		e.torrents[infoHash] = mt
	} else {
		if len(selectedPaths) == 0 {
			mt.SelectedPaths = nil
			mt.DownloadAll = true
		} else if !mt.DownloadAll {
			existingSet := make(map[string]bool, len(mt.SelectedPaths)*2)
			for _, p := range mt.SelectedPaths {
				existingSet[p] = true
				existingSet[normalizeRelPath(p)] = true
			}
			for _, p := range selectedPaths {
				if !existingSet[p] && !existingSet[normalizeRelPath(p)] {
					mt.SelectedPaths = append(mt.SelectedPaths, p)
				}
			}
		}
		mt.AddedAt = time.Now()
		mt.State = StateDownloading
	}
	mt.zeroPeerSince = time.Time{}
	t := mt.T
	downloadAll := mt.DownloadAll
	selCopy := append([]string(nil), mt.SelectedPaths...)
	name := mt.Name
	magnetURI := mt.MagnetURI
	addedAt := mt.AddedAt
	e.mu.Unlock()

	t.AllowDataDownload()
	if !e.noUpload {
		t.AllowDataUpload()
	}
	t.AddTrackers(defaultPublicTrackers)

	if e.syncExportToCache(t) {
		t.VerifyData()
	}

	applySelection(t, downloadAll, selCopy)
	e.rebalanceConnectionBudgets()

	e.saveTorrent(infoHash, name, magnetURI, selCopy, downloadAll, StateDownloading, addedAt)
	logger.Info("torrent", "DownloadSelectedFiles: %s (%q) selected=%d downloadAll=%v dlLimit=%dKB/s",
		infoHash, name, len(selCopy), downloadAll, e.downloadLimitKBps)
	return nil
}

// AddMagnet adds a magnet link directly and downloads all files.
func (e *Engine) AddMagnet(magnetURI string) (string, error) {
	spec, err := torrent.TorrentSpecFromMagnetUri(magnetURI)
	if err != nil {
		return "", fmt.Errorf("add magnet: %w", err)
	}
	injectPublicTrackers(spec)
	infoHash := spec.InfoHash.HexString()

	e.mu.Lock()
	if mt, ok := e.torrents[infoHash]; ok {
		mt.DownloadAll = true
		mt.SelectedPaths = nil
		mt.State = StateDownloading
		t := mt.T
		e.mu.Unlock()

		t.AllowDataDownload()
		if !e.noUpload {
			t.AllowDataUpload()
		}
		t.DownloadAll()
		e.rebalanceConnectionBudgets()
		e.updateTorrentSelection(infoHash, nil, true)
		e.updateTorrentState(infoHash, StateDownloading)
		return infoHash, nil
	}
	e.mu.Unlock()

	metaPath := filepath.Join(e.cacheDir, infoHash+".torrent")
	var t *torrent.Torrent
	if _, statErr := os.Stat(metaPath); statErr == nil {
		t, _ = e.client.AddTorrentFromFile(metaPath)
	}
	if t == nil {
		var addErr error
		t, _, addErr = e.client.AddTorrentSpec(spec)
		if addErr != nil {
			return "", fmt.Errorf("add magnet: %w", addErr)
		}
	}
	t.AddTrackers(defaultPublicTrackers)
	t.AllowDataDownload()
	if !e.noUpload {
		t.AllowDataUpload()
	}

	name := spec.DisplayName
	if name == "" {
		name = infoHash
	}
	addedAt := time.Now()
	mt := &ManagedTorrent{
		T:           t,
		InfoHash:    infoHash,
		Name:        name,
		MagnetURI:   magnetURI,
		State:       StateDownloading,
		DownloadAll: true,
		AddedAt:     addedAt,
	}

	e.mu.Lock()
	e.torrents[infoHash] = mt
	e.mu.Unlock()

	e.rebalanceConnectionBudgets()
	e.saveTorrent(infoHash, name, magnetURI, nil, true, StateDownloading, addedAt)

	go func() {
		select {
		case <-t.GotInfo():
		case <-time.After(120 * time.Second):
			return
		}
		e.saveTorrentMetainfo(t)
		e.mu.Lock()
		if mt.Name == "" || mt.Name == mt.InfoHash {
			mt.Name = t.Name()
			e.saveTorrent(mt.InfoHash, mt.Name, mt.MagnetURI, mt.SelectedPaths, mt.DownloadAll, mt.State, mt.AddedAt)
		}
		e.mu.Unlock()
		if e.syncExportToCache(t) {
			t.VerifyData()
		}
		t.DownloadAll()
	}()

	return infoHash, nil
}

// AddTorrentFile adds a .torrent file directly and downloads all files.
func (e *Engine) AddTorrentFile(filePath string) (string, error) {
	t, err := e.client.AddTorrentFromFile(filePath)
	if err != nil {
		return "", fmt.Errorf("add torrent file: %w", err)
	}
	t.AddTrackers(defaultPublicTrackers)
	t.AllowDataDownload()
	if !e.noUpload {
		t.AllowDataUpload()
	}

	<-t.GotInfo()
	infoHash := t.InfoHash().HexString()
	ih := t.InfoHash()
	magnet := ""
	if t.Info() != nil {
		magnet = t.Metainfo().Magnet(&ih, t.Info()).String()
	}
	addedAt := time.Now()

	e.mu.Lock()
	e.torrents[infoHash] = &ManagedTorrent{
		T:           t,
		InfoHash:    infoHash,
		Name:        t.Name(),
		MagnetURI:   magnet,
		State:       StateDownloading,
		DownloadAll: true,
		AddedAt:     addedAt,
	}
	e.mu.Unlock()

	e.saveTorrentMetainfo(t)
	e.saveTorrent(infoHash, t.Name(), magnet, nil, true, StateDownloading, addedAt)
	if e.syncExportToCache(t) {
		t.VerifyData()
	}
	t.DownloadAll()
	e.rebalanceConnectionBudgets()
	return infoHash, nil
}

// buildFileList collects files from a torrent into a FileInfo slice.
func (e *Engine) buildFileList(t *torrent.Torrent, infoHash string, audioOnly bool) []FileInfo {
	e.mu.RLock()
	mt := e.torrents[infoHash]
	exportDir := e.exportDir
	var matcher selectionMatcher
	isSelective := false
	if mt != nil && !mt.DownloadAll && len(mt.SelectedPaths) > 0 {
		isSelective = true
		matcher = newSelectionMatcher(false, mt.SelectedPaths)
	}
	e.mu.RUnlock()

	var files []FileInfo
	for _, f := range t.Files() {
		if audioOnly && !isAudioFile(f.Path()) {
			continue
		}
		size := f.Length()
		completed := f.BytesCompleted()

		exportedPath := filepath.Join(exportDir, f.Path())
		isExported := false
		if fi, err := os.Stat(exportedPath); err == nil && fi.Size() > 0 {
			isExported = true
		}

		isSelected := true
		if isSelective {
			isSelected = matcher.matchesFile(f.Path())
		}

		var pct float64
		if isExported {
			pct = 100.0
		} else if size > 0 {
			pct = float64(completed) / float64(size) * 100.0
			if pct > 100 {
				pct = 100
			}
		}

		files = append(files, FileInfo{
			Path:           f.Path(),
			Name:           filepath.Base(f.Path()),
			Size:           size,
			InfoHash:       infoHash,
			BytesCompleted: completed,
			PercentDone:    pct,
			IsSelected:     isSelected,
			IsComplete:     isExported,
		})
	}
	return files
}

// GetProgress returns progress for all managed torrents, triggers hardlink/copy export
// for completed selected files, and recovers peer-starved active downloads.
func (e *Engine) GetProgress() []DownloadProgress {
	var emitFullDiag bool
	defer func() {
		if emitFullDiag {
			logger.Debug("torrent-peers", "\n%s", e.DiagnosticStatus())
		}
	}()

	now := time.Now()
	needRebalance := false

	e.mu.Lock()
	exportDir := e.exportDir
	result := make([]DownloadProgress, 0, len(e.torrents))

	for _, mt := range e.torrents {
		if mt.State == StateQueued {
			continue
		}

		name := mt.Name
		if mt.T != nil && mt.T.Info() != nil && mt.T.Name() != "" {
			name = mt.T.Name()
		}
		if name == "" {
			name = mt.InfoHash
		}
		if mt.AddedAt.IsZero() {
			mt.AddedAt = now
		}
		addedAt := mt.AddedAt.UnixMilli()

		selectedCount := len(mt.SelectedPaths)
		selectedTrack := ""
		if selectedCount == 1 {
			selectedTrack = filepath.Base(mt.SelectedPaths[0])
		}

		if mt.T == nil || mt.T.Info() == nil {
			result = append(result, DownloadProgress{
				InfoHash:          mt.InfoHash,
				Name:              name,
				State:             "metadata",
				AddedAt:           addedAt,
				SelectedCount:     selectedCount,
				SelectedTrack:     selectedTrack,
				DownloadLimitKBps: e.downloadLimitKBps,
				UploadLimitKBps:   e.uploadLimitKBps,
			})
			continue
		}

		e.saveTorrentMetainfo(mt.T)

		stats := mt.T.Stats()
		files := mt.T.Files()

		// Update speed estimates from cumulative byte counters.
		if !mt.lastSpeedSample.IsZero() {
			dt := now.Sub(mt.lastSpeedSample).Seconds()
			if dt >= 0.5 {
				readBytes := stats.BytesReadData.Int64()
				writeBytes := stats.BytesWrittenData.Int64()

				deltaRead := readBytes - mt.lastReadBytes
				deltaWrite := writeBytes - mt.lastWriteBytes
				if deltaRead < 0 {
					deltaRead = 0
				}
				if deltaWrite < 0 {
					deltaWrite = 0
				}

				instantDl := float64(deltaRead) / dt
				instantUl := float64(deltaWrite) / dt
				if mt.downloadSpeed == 0 || instantDl == 0 {
					mt.downloadSpeed = instantDl
				} else {
					mt.downloadSpeed = 0.6*instantDl + 0.4*mt.downloadSpeed
				}
				if mt.uploadSpeed == 0 || instantUl == 0 {
					mt.uploadSpeed = instantUl
				} else {
					mt.uploadSpeed = 0.6*instantUl + 0.4*mt.uploadSpeed
				}

				mt.lastReadBytes = readBytes
				mt.lastWriteBytes = writeBytes
				mt.lastSpeedSample = now
			}
		} else {
			mt.lastReadBytes = stats.BytesReadData.Int64()
			mt.lastWriteBytes = stats.BytesWrittenData.Int64()
			mt.lastSpeedSample = now
			mt.downloadSpeed = 0
			mt.uploadSpeed = 0
		}

		if mt.State == StatePaused {
			mt.downloadSpeed = 0
			mt.uploadSpeed = 0
		}

		matcher := newSelectionMatcher(mt.DownloadAll || len(mt.SelectedPaths) == 0, mt.SelectedPaths)
		var total, downloaded int64

		for _, f := range files {
			if !matcher.matchesAny(f.Path()) {
				continue
			}
			fLen := f.Length()
			total += fLen
			fComp := f.BytesCompleted()

			dst := filepath.Join(exportDir, f.Path())
			if fi, statErr := os.Stat(dst); statErr == nil && fi.Size() >= fLen && fLen > 0 {
				fComp = fLen
			} else if f.BytesCompleted() == fLen && fLen > 0 {
				src := filepath.Join(e.cacheDir, f.Path())
				if srcFi, srcErr := os.Stat(src); srcErr == nil && srcFi.Size() >= fLen {
					e.exportAsync(src, dst)
				}
			}
			downloaded += fComp
		}

		if total == 0 {
			if info := mt.T.Info(); info != nil {
				total = info.TotalLength()
			}
			downloaded = mt.T.BytesCompleted()
		}

		var pct float64
		if total > 0 {
			pct = float64(downloaded) / float64(total) * 100
			if pct > 100 {
				pct = 100
			}
		}

		prevState := mt.State
		state := string(mt.State)
		if mt.State == StatePaused {
			state = string(StatePaused)
		} else if downloaded >= total && total > 0 {
			state = string(StateSeeding)
			mt.State = StateSeeding
			pct = 100.0
			if !e.noUpload {
				mt.T.AllowDataUpload()
			}
			mt.zeroPeerSince = time.Time{}
		} else {
			state = string(StateDownloading)
			mt.State = StateDownloading
			if stats.TotalPeers == 0 && stats.ActivePeers == 0 {
				if mt.zeroPeerSince.IsZero() {
					mt.zeroPeerSince = now
				} else if now.Sub(mt.zeroPeerSince) >= 25*time.Second &&
					(mt.lastRecoveryAt.IsZero() || now.Sub(mt.lastRecoveryAt) >= 60*time.Second) {
					mt.lastRecoveryAt = now
					go e.recoverPeers(mt.T, mt.InfoHash)
				}
			} else {
				mt.zeroPeerSince = time.Time{}
			}
		}

		if prevState != mt.State {
			needRebalance = true
			e.updateTorrentState(mt.InfoHash, mt.State)
		}

		connectedSeeders := stats.ConnectedSeeders
		activePeers := stats.ActivePeers
		leechers := activePeers - connectedSeeders
		if leechers < 0 {
			leechers = 0
		}

		result = append(result, DownloadProgress{
			InfoHash:          mt.InfoHash,
			Name:              name,
			Downloaded:        downloaded,
			Total:             total,
			PercentDone:       pct,
			DownloadSpeed:     mt.downloadSpeed,
			UploadSpeed:       mt.uploadSpeed,
			Seeders:           connectedSeeders,
			Peers:             activePeers,
			Leechers:          leechers,
			State:             state,
			AddedAt:           addedAt,
			SelectedCount:     selectedCount,
			SelectedTrack:     selectedTrack,
			DownloadLimitKBps: e.downloadLimitKBps,
			UploadLimitKBps:   e.uploadLimitKBps,
		})
	}

	if logger.IsDevMode() && len(result) > 0 && now.Sub(e.lastDiagLogAt) >= 5*time.Second {
		e.lastDiagLogAt = now
		hasDownloading := false
		for _, mt := range e.torrents {
			if mt.T == nil || mt.State == StatePaused {
				continue
			}
			st := mt.T.Stats()
			if mt.State == StateDownloading || mt.downloadSpeed > 0 {
				hasDownloading = true
				logger.Debug("torrent-stat", "%s (%q) state=%s dl=%.1fKB/s ul=%.1fKB/s seeds=%d active=%d halfOpen=%d pending=%d total=%d chunks=%d/%d/%d bytesRead=%d",
					mt.InfoHash[:8], mt.Name, mt.State, mt.downloadSpeed/1024, mt.uploadSpeed/1024,
					st.ConnectedSeeders, st.ActivePeers, st.HalfOpenPeers, st.PendingPeers, st.TotalPeers,
					st.ChunksReadUseful.Int64(), st.ChunksRead.Int64(), st.ChunksWritten.Int64(), st.BytesReadData.Int64())
			}
		}
		if hasDownloading && now.Sub(e.lastFullDiagLogAt) >= 15*time.Second {
			e.lastFullDiagLogAt = now
			emitFullDiag = true
		}
	}
	e.mu.Unlock()

	if needRebalance {
		e.rebalanceConnectionBudgets()
	}

	sort.Slice(result, func(i, j int) bool {
		if result[i].AddedAt != result[j].AddedAt {
			return result[i].AddedAt > result[j].AddedAt
		}
		return result[i].InfoHash < result[j].InfoHash
	})

	return result
}

func (e *Engine) exportAsync(src, dst string) {
	e.exportingMu.Lock()
	if e.exportingFiles[dst] {
		e.exportingMu.Unlock()
		return
	}
	e.exportingFiles[dst] = true
	e.exportingMu.Unlock()

	go func() {
		defer func() {
			e.exportingMu.Lock()
			delete(e.exportingFiles, dst)
			e.exportingMu.Unlock()
		}()
		if e.exportFile(src, dst) == nil {
			e.notifyFileExported(dst)
		}
	}()
}

func (e *Engine) recoverPeers(t *torrent.Torrent, infoHash string) {
	if t == nil || t.Info() == nil {
		return
	}
	logger.Debug("torrent", "recoverPeers: re-announcing trackers & DHT for %s", infoHash[:8])
	t.AddTrackers(defaultPublicTrackers)
	if e.client != nil {
		ih := t.InfoHash()
		port := e.client.LocalPort()
		for _, srv := range e.client.DhtServers() {
			_, _ = srv.Announce(ih, port, true)
		}
	}
}

// GetFileDiskPath returns the path on disk for a file, checking exportDir first, then cacheDir.
func (e *Engine) GetFileDiskPath(infoHash, relPath string) string {
	exportDir := e.GetDownloadDir()
	exported := filepath.Join(exportDir, relPath)
	if fi, err := os.Stat(exported); err == nil && fi.Size() > 0 {
		return exported
	}
	cached := filepath.Join(e.cacheDir, relPath)
	if fi, err := os.Stat(cached); err == nil && fi.Size() > 0 {
		return cached
	}
	return exported
}

// GetTorrentDiskPath returns an existing exported file path (preferred for Explorer /select)
// or the release directory path inside exportDir for the given torrent.
func (e *Engine) GetTorrentDiskPath(infoHash string) (filePath, dirPath string) {
	exportDir := e.GetDownloadDir()
	e.mu.RLock()
	mt := e.torrents[infoHash]
	var files []*torrent.File
	name := ""
	if mt != nil && mt.T != nil {
		name = mt.T.Name()
		if mt.T.Info() != nil {
			files = mt.T.Files()
		}
	}
	e.mu.RUnlock()

	for _, f := range files {
		if !isAudioFile(f.Path()) {
			continue
		}
		candidate := filepath.Join(exportDir, f.Path())
		if fi, err := os.Stat(candidate); err == nil && !fi.IsDir() && fi.Size() > 0 {
			return candidate, filepath.Dir(candidate)
		}
	}
	if name != "" {
		relDir := filepath.Join(exportDir, name)
		if fi, err := os.Stat(relDir); err == nil && fi.IsDir() {
			return "", relDir
		}
	}
	return "", ""
}

// ListFiles returns all audio files within a managed torrent.
func (e *Engine) ListFiles(infoHash string) ([]FileInfo, error) {
	e.mu.RLock()
	mt, ok := e.torrents[infoHash]
	e.mu.RUnlock()
	if !ok {
		return nil, fmt.Errorf("torrent %s not found", infoHash)
	}
	if mt.T == nil || mt.T.Info() == nil {
		return []FileInfo{}, nil
	}
	return e.buildFileList(mt.T, infoHash, true), nil
}

// PauseTorrent pauses downloading and seeding and drops active peer connections.
func (e *Engine) PauseTorrent(infoHash string) error {
	e.mu.Lock()
	mt, ok := e.torrents[infoHash]
	if !ok {
		e.mu.Unlock()
		return fmt.Errorf("torrent %s not found", infoHash)
	}
	mt.T.CancelPieces(0, mt.T.NumPieces())
	mt.T.DisallowDataDownload()
	mt.T.DisallowDataUpload()
	mt.T.SetMaxEstablishedConns(0)
	mt.downloadSpeed = 0
	mt.uploadSpeed = 0
	mt.State = StatePaused
	e.mu.Unlock()

	e.updateTorrentState(infoHash, StatePaused)
	e.rebalanceConnectionBudgets()
	return nil
}

// ResumeTorrent resumes downloading/seeding for a paused torrent.
func (e *Engine) ResumeTorrent(infoHash string) error {
	e.mu.Lock()
	mt, ok := e.torrents[infoHash]
	if !ok {
		e.mu.Unlock()
		return fmt.Errorf("torrent %s not found", infoHash)
	}
	t := mt.T
	downloadAll := mt.DownloadAll || len(mt.SelectedPaths) == 0
	selectedPaths := append([]string(nil), mt.SelectedPaths...)
	mt.DownloadAll = downloadAll
	mt.State = StateDownloading
	mt.zeroPeerSince = time.Time{}
	e.mu.Unlock()

	t.AllowDataDownload()
	if !e.noUpload {
		t.AllowDataUpload()
	}
	t.AddTrackers(defaultPublicTrackers)
	if e.syncExportToCache(t) {
		t.VerifyData()
	}
	applySelection(t, downloadAll, selectedPaths)
	e.updateTorrentSelection(infoHash, selectedPaths, downloadAll)
	e.updateTorrentState(infoHash, StateDownloading)
	e.rebalanceConnectionBudgets()
	return nil
}

// RemoveTorrent drops a torrent and removes its cached files (and exported files if deleteFiles is true).
func (e *Engine) RemoveTorrent(infoHash string, deleteFiles bool) error {
	e.mu.Lock()
	mt, ok := e.torrents[infoHash]
	if !ok {
		e.mu.Unlock()
		return fmt.Errorf("torrent %s not found", infoHash)
	}
	name := ""
	if mt.T != nil {
		name = mt.T.Name()
		mt.T.Drop()
	}
	delete(e.torrents, infoHash)
	e.mu.Unlock()

	e.deleteTorrent(infoHash)

	if name != "" {
		cacheSub := filepath.Join(e.cacheDir, name)
		if e.storage != nil {
			e.storage.ReleasePrefix(cacheSub)
		}
		_ = os.RemoveAll(cacheSub)
		if deleteFiles {
			_ = os.RemoveAll(filepath.Join(e.GetDownloadDir(), name))
		}
	}
	e.rebalanceConnectionBudgets()
	return nil
}

// AddFileToTorrent starts downloading an individual file within a managed torrent.
func (e *Engine) AddFileToTorrent(infoHash, filePath string) error {
	e.mu.Lock()
	mt, ok := e.torrents[infoHash]
	if !ok {
		e.mu.Unlock()
		return fmt.Errorf("torrent %s not found", infoHash)
	}

	normPath := normalizeRelPath(filePath)
	normLower := strings.ToLower(normPath)
	found := false
	for _, p := range mt.SelectedPaths {
		if p == filePath || normalizeRelPath(p) == normPath || strings.ToLower(normalizeRelPath(p)) == normLower {
			found = true
			break
		}
	}
	if !found {
		mt.SelectedPaths = append(mt.SelectedPaths, filePath)
	}
	mt.DownloadAll = false
	mt.State = StateDownloading
	t := mt.T
	selCopy := append([]string(nil), mt.SelectedPaths...)
	e.mu.Unlock()

	t.AllowDataDownload()
	if !e.noUpload {
		t.AllowDataUpload()
	}
	applySelection(t, false, selCopy)
	e.updateTorrentSelection(infoHash, selCopy, false)
	e.updateTorrentState(infoHash, StateDownloading)
	e.rebalanceConnectionBudgets()
	return nil
}

// RemoveFileFromTorrent cancels downloading a file and deletes its exported and cached copies.
func (e *Engine) RemoveFileFromTorrent(infoHash, filePath string) error {
	e.mu.Lock()
	mt, ok := e.torrents[infoHash]
	if !ok {
		e.mu.Unlock()
		return fmt.Errorf("torrent %s not found", infoHash)
	}

	normPath := normalizeRelPath(filePath)
	normLower := strings.ToLower(normPath)

	var updated []string
	if mt.DownloadAll || len(mt.SelectedPaths) == 0 {
		for _, f := range mt.T.Files() {
			fNorm := normalizeRelPath(f.Path())
			if f.Path() != filePath && fNorm != normPath && strings.ToLower(fNorm) != normLower {
				updated = append(updated, f.Path())
			}
		}
	} else {
		for _, p := range mt.SelectedPaths {
			pNorm := normalizeRelPath(p)
			if p != filePath && pNorm != normPath && strings.ToLower(pNorm) != normLower {
				updated = append(updated, p)
			}
		}
	}
	mt.SelectedPaths = updated
	mt.DownloadAll = false
	t := mt.T
	e.mu.Unlock()

	var removeRel string
	for _, f := range t.Files() {
		fNorm := normalizeRelPath(f.Path())
		if f.Path() == filePath || fNorm == normPath || strings.ToLower(fNorm) == normLower {
			f.Cancel()
			removeRel = f.Path()
			break
		}
	}
	applySelection(t, false, updated)

	if removeRel != "" {
		cached := filepath.Join(e.cacheDir, removeRel)
		if e.storage != nil {
			e.storage.ReleaseFile(cached)
		}
		_ = os.Remove(cached)
		_ = os.Remove(filepath.Join(e.GetDownloadDir(), removeRel))
	}

	e.updateTorrentSelection(infoHash, updated, false)
	return nil
}

// RemoveFileFromAllTorrents unselects, cancels, and removes a deleted track across all managed torrents.
func (e *Engine) RemoveFileFromAllTorrents(filePath, fileName string) {
	base := filepath.Base(filePath)
	if base == "." || base == "/" || base == "\\" {
		base = fileName
	}

	e.mu.Lock()
	type removalWork struct {
		infoHash  string
		t         *torrent.Torrent
		updated   []string
		removeRel string
	}
	var works []removalWork

	for infoHash, mt := range e.torrents {
		if mt.T == nil {
			continue
		}
		var removeRel string
		for _, f := range mt.T.Files() {
			fBase := filepath.Base(f.Path())
			if f.Path() == filePath || fBase == base || (fileName != "" && fBase == fileName) {
				f.Cancel()
				removeRel = f.Path()
				break
			}
		}
		if removeRel == "" {
			continue
		}

		var remaining []string
		if mt.DownloadAll || len(mt.SelectedPaths) == 0 {
			for _, f := range mt.T.Files() {
				fBase := filepath.Base(f.Path())
				if f.Path() != filePath && fBase != base && (fileName == "" || fBase != fileName) {
					remaining = append(remaining, f.Path())
				}
			}
		} else {
			for _, p := range mt.SelectedPaths {
				pBase := filepath.Base(p)
				if p != filePath && pBase != base && (fileName == "" || pBase != fileName) {
					remaining = append(remaining, p)
				}
			}
		}
		mt.SelectedPaths = remaining
		mt.DownloadAll = false

		works = append(works, removalWork{
			infoHash:  infoHash,
			t:         mt.T,
			updated:   append([]string(nil), remaining...),
			removeRel: removeRel,
		})
	}
	e.mu.Unlock()

	exportDir := e.GetDownloadDir()
	for _, w := range works {
		applySelection(w.t, false, w.updated)
		cached := filepath.Join(e.cacheDir, w.removeRel)
		if e.storage != nil {
			e.storage.ReleaseFile(cached)
		}
		_ = os.Remove(cached)
		_ = os.Remove(filepath.Join(exportDir, w.removeRel))
		e.updateTorrentSelection(w.infoHash, w.updated, false)
	}
}
