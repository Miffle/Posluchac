package torrent

import (
	"container/list"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/anacrolix/torrent/common"
	"github.com/anacrolix/torrent/metainfo"
	"github.com/anacrolix/torrent/segments"
	"github.com/anacrolix/torrent/storage"
)

const defaultHandlePoolSize = 64

type pooledHandle struct {
	path     string
	file     *os.File
	writable bool
	inUse    int
	closing  bool
	elem     *list.Element
	closedCh chan struct{}
}

// pooledFileStorage implements storage.ClientImplCloser using a bounded LRU pool
// of open *os.File handles so chunk I/O avoids per-chunk open/close syscalls on Windows,
// while allowing explicit handle release before file deletion or hardlinking.
type pooledFileStorage struct {
	baseDir    string
	completion storage.PieceCompletion
	maxOpen    int

	mu      sync.Mutex
	openMap map[string]*pooledHandle
	lru     *list.List // front = most recently used
}

func newPooledFileStorage(baseDir string) (*pooledFileStorage, error) {
	pc, err := storage.NewDefaultPieceCompletionForDir(baseDir)
	if err != nil {
		return nil, fmt.Errorf("init piece completion: %w", err)
	}
	return &pooledFileStorage{
		baseDir:    baseDir,
		completion: pc,
		maxOpen:    defaultHandlePoolSize,
		openMap:    make(map[string]*pooledHandle, defaultHandlePoolSize),
		lru:        list.New(),
	}, nil
}

func (s *pooledFileStorage) OpenTorrent(info *metainfo.Info, infoHash metainfo.Hash) (storage.TorrentImpl, error) {
	upverted := info.UpvertedFiles()
	files := make([]storageFile, 0, len(upverted))
	var infoParts []string
	if info.BestName() != metainfo.NoName {
		infoParts = append(infoParts, info.BestName())
	}

	for i, fi := range upverted {
		relParts := append(append([]string(nil), infoParts...), fi.BestPath()...)
		joined := filepath.Join(relParts...)
		fullPath := filepath.Join(s.baseDir, joined)
		if !isSubFilepath(s.baseDir, fullPath) {
			return storage.TorrentImpl{}, fmt.Errorf("file %d: path %q escapes base %q", i, fullPath, s.baseDir)
		}
		f := storageFile{
			path:   filepath.Clean(fullPath),
			length: fi.Length,
		}
		if f.length == 0 {
			if err := storage.CreateNativeZeroLengthFile(f.path); err != nil {
				return storage.TorrentImpl{}, fmt.Errorf("create zero-length file: %w", err)
			}
		}
		files = append(files, f)
	}

	t := &pooledTorrentStorage{
		store:          s,
		files:          files,
		segmentLocater: segments.NewIndexFromSegments(common.TorrentOffsetFileSegments(info)),
		infoHash:       infoHash,
	}
	return storage.TorrentImpl{
		Piece: t.Piece,
		Close: t.Close,
		Flush: t.Flush,
	}, nil
}

func (s *pooledFileStorage) Close() error {
	s.releaseAll()
	if s.completion != nil {
		return s.completion.Close()
	}
	return nil
}

// acquire returns an open handle for path, incrementing its inUse refcount.
// Callers must always pair a non-nil handle with release().
func (s *pooledFileStorage) acquire(path string, writable bool) (*pooledHandle, error) {
	cleanPath := filepath.Clean(path)

	for {
		s.mu.Lock()
		h, ok := s.openMap[cleanPath]
		if ok {
			if h.closing {
				ch := h.closedCh
				s.mu.Unlock()
				<-ch
				continue
			}
			if writable && !h.writable {
				// Upgrade read-only handle to read-write cleanly.
				if h.inUse > 0 {
					h.closing = true
					ch := h.closedCh
					delete(s.openMap, cleanPath)
					if h.elem != nil {
						s.lru.Remove(h.elem)
						h.elem = nil
					}
					s.mu.Unlock()
					<-ch
					continue
				}
				_ = h.file.Close()
				delete(s.openMap, cleanPath)
				if h.elem != nil {
					s.lru.Remove(h.elem)
					h.elem = nil
				}
			} else {
				h.inUse++
				if h.elem != nil {
					s.lru.MoveToFront(h.elem)
				}
				s.mu.Unlock()
				return h, nil
			}
		}

		// Evict least-recently-used idle handles if pool is at capacity.
		s.evictLocked()
		s.mu.Unlock()

		var f *os.File
		var err error
		if writable {
			_ = os.MkdirAll(filepath.Dir(cleanPath), 0o755)
			f, err = os.OpenFile(cleanPath, os.O_RDWR|os.O_CREATE, 0o666)
		} else {
			f, err = os.Open(cleanPath)
		}
		if err != nil {
			return nil, err
		}

		s.mu.Lock()
		// Another goroutine may have raced us while we opened the file.
		if existing, raced := s.openMap[cleanPath]; raced {
			_ = f.Close()
			if existing.closing || (writable && !existing.writable) {
				s.mu.Unlock()
				continue
			}
			existing.inUse++
			if existing.elem != nil {
				s.lru.MoveToFront(existing.elem)
			}
			s.mu.Unlock()
			return existing, nil
		}

		nh := &pooledHandle{
			path:     cleanPath,
			file:     f,
			writable: writable,
			inUse:    1,
			closedCh: make(chan struct{}),
		}
		nh.elem = s.lru.PushFront(nh)
		s.openMap[cleanPath] = nh
		s.evictLocked()
		s.mu.Unlock()
		return nh, nil
	}
}

func (s *pooledFileStorage) release(h *pooledHandle) {
	if h == nil {
		return
	}
	s.mu.Lock()
	h.inUse--
	var closeNow *os.File
	if h.closing && h.inUse == 0 {
		closeNow = h.file
		close(h.closedCh)
	}
	s.mu.Unlock()
	if closeNow != nil {
		_ = closeNow.Close()
	}
}

func (s *pooledFileStorage) evictLocked() {
	for len(s.openMap) > s.maxOpen {
		evicted := false
		for elem := s.lru.Back(); elem != nil; elem = elem.Prev() {
			h := elem.Value.(*pooledHandle)
			if h.inUse == 0 {
				s.lru.Remove(elem)
				h.elem = nil
				delete(s.openMap, h.path)
				h.closing = true
				close(h.closedCh)
				_ = h.file.Close()
				evicted = true
				break
			}
		}
		if !evicted {
			break
		}
	}
}

// ReleaseFile closes any cached OS handle for the given absolute path and waits for active I/O to drain.
func (s *pooledFileStorage) ReleaseFile(absPath string) {
	if s == nil || absPath == "" {
		return
	}
	clean := filepath.Clean(absPath)
	s.releaseMatching(func(p string) bool {
		return strings.EqualFold(p, clean)
	})
}

// ReleasePrefix closes all cached OS handles residing inside dirPath.
func (s *pooledFileStorage) ReleasePrefix(dirPath string) {
	if s == nil || dirPath == "" {
		return
	}
	cleanDir := filepath.Clean(dirPath)
	sep := string(filepath.Separator)
	s.releaseMatching(func(p string) bool {
		return strings.EqualFold(p, cleanDir) ||
			strings.HasPrefix(strings.ToLower(p), strings.ToLower(cleanDir+sep))
	})
}

func (s *pooledFileStorage) releaseAll() {
	s.releaseMatching(func(string) bool { return true })
}

func (s *pooledFileStorage) releaseMatching(match func(string) bool) {
	var waitChs []chan struct{}
	var closeFiles []*os.File

	s.mu.Lock()
	for p, h := range s.openMap {
		if !match(p) {
			continue
		}
		delete(s.openMap, p)
		if h.elem != nil {
			s.lru.Remove(h.elem)
			h.elem = nil
		}
		h.closing = true
		if h.inUse == 0 {
			close(h.closedCh)
			closeFiles = append(closeFiles, h.file)
		} else {
			waitChs = append(waitChs, h.closedCh)
		}
	}
	s.mu.Unlock()

	for _, f := range closeFiles {
		_ = f.Close()
	}
	for _, ch := range waitChs {
		<-ch
	}
}

type storageFile struct {
	path   string
	length int64
}

type pooledTorrentStorage struct {
	store          *pooledFileStorage
	files          []storageFile
	segmentLocater segments.Index
	infoHash       metainfo.Hash
}

func (ts *pooledTorrentStorage) Piece(p metainfo.Piece) storage.PieceImpl {
	return &pooledPiece{
		ts: ts,
		p:  p,
	}
}

func (ts *pooledTorrentStorage) Close() error {
	for _, f := range ts.files {
		ts.store.ReleaseFile(f.path)
	}
	return nil
}

func (ts *pooledTorrentStorage) Flush() error {
	for _, f := range ts.files {
		ts.store.mu.Lock()
		h, ok := ts.store.openMap[f.path]
		if ok && !h.closing && h.writable {
			h.inUse++
			ts.store.mu.Unlock()
			err := h.file.Sync()
			ts.store.release(h)
			if err != nil {
				return err
			}
			continue
		}
		ts.store.mu.Unlock()
	}
	return nil
}

type pooledPiece struct {
	ts *pooledTorrentStorage
	p  metainfo.Piece
}

var _ storage.PieceImpl = (*pooledPiece)(nil)

func (pp *pooledPiece) pieceKey() metainfo.PieceKey {
	return metainfo.PieceKey{InfoHash: pp.ts.infoHash, Index: pp.p.Index()}
}

func (pp *pooledPiece) ReadAt(b []byte, off int64) (int, error) {
	if off < 0 {
		return 0, fmt.Errorf("negative offset %d", off)
	}
	if len(b) == 0 {
		return 0, nil
	}
	var totalRead int
	var readErr error
	pp.ts.segmentLocater.Locate(segments.Extent{
		Start:  pp.p.Offset() + off,
		Length: int64(len(b)),
	}, func(i int, e segments.Extent) bool {
		sf := pp.ts.files[i]
		n1, err1 := pp.readFileSegment(sf, b[:e.Length], e.Start)
		totalRead += n1
		b = b[n1:]
		readErr = err1
		return err1 == nil
	})
	if len(b) != 0 && readErr == nil {
		readErr = io.EOF
	}
	return totalRead, readErr
}

func (pp *pooledPiece) readFileSegment(sf storageFile, dst []byte, off int64) (int, error) {
	h, err := pp.ts.store.acquire(sf.path, false)
	if err != nil {
		if os.IsNotExist(err) {
			return 0, io.EOF
		}
		return 0, err
	}
	defer pp.ts.store.release(h)

	if int64(len(dst)) > sf.length-off {
		dst = dst[:sf.length-off]
	}
	var n int
	for off < sf.length && len(dst) > 0 {
		n1, err1 := h.file.ReadAt(dst, off)
		dst = dst[n1:]
		n += n1
		off += int64(n1)
		if n1 == 0 {
			err = err1
			break
		}
	}
	return n, err
}

func (pp *pooledPiece) WriteAt(src []byte, off int64) (int, error) {
	if off < 0 {
		return 0, fmt.Errorf("negative offset %d", off)
	}
	if len(src) == 0 {
		return 0, nil
	}
	var totalWritten int
	var writeErr error
	pp.ts.segmentLocater.Locate(segments.Extent{
		Start:  pp.p.Offset() + off,
		Length: int64(len(src)),
	}, func(i int, e segments.Extent) bool {
		sf := pp.ts.files[i]
		h, err := pp.ts.store.acquire(sf.path, true)
		if err != nil {
			writeErr = err
			return false
		}
		n1, err := h.file.WriteAt(src[:e.Length], e.Start)
		pp.ts.store.release(h)
		totalWritten += n1
		src = src[n1:]
		writeErr = err
		if writeErr == nil && int64(n1) != e.Length {
			writeErr = io.ErrShortWrite
		}
		return writeErr == nil
	})
	return totalWritten, writeErr
}

func (pp *pooledPiece) Completion() storage.Completion {
	c, err := pp.ts.store.completion.Get(pp.pieceKey())
	if err != nil {
		c.Ok = false
		return c
	}
	if c.Complete {
		verified := true
		if !pp.ts.segmentLocater.Locate(segments.Extent{
			Start:  pp.p.Offset(),
			Length: pp.p.Length(),
		}, func(i int, extent segments.Extent) bool {
			sf := pp.ts.files[i]
			fi, statErr := os.Stat(sf.path)
			if statErr != nil || fi.Size() < extent.Start+extent.Length {
				verified = false
				return false
			}
			return true
		}) {
			verified = false
		}
		if !verified {
			c.Complete = false
			_ = pp.ts.store.completion.Set(pp.pieceKey(), false)
		}
	}
	return c
}

func (pp *pooledPiece) MarkComplete() error {
	return pp.ts.store.completion.Set(pp.pieceKey(), true)
}

func (pp *pooledPiece) MarkNotComplete() error {
	return pp.ts.store.completion.Set(pp.pieceKey(), false)
}

func isSubFilepath(base, sub string) bool {
	rel, err := filepath.Rel(base, sub)
	if err != nil {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}
