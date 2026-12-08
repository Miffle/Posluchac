package audio

import (
	"io"
	"sync/atomic"
	"testing"
	"time"
)

type blockingReadSeekCloser struct {
	started chan struct{}
	closed  chan struct{}
	once    atomic.Bool
}

func newBlockingReadSeekCloser() *blockingReadSeekCloser {
	return &blockingReadSeekCloser{
		started: make(chan struct{}),
		closed:  make(chan struct{}),
	}
}

func (b *blockingReadSeekCloser) Read(_ []byte) (int, error) {
	if b.once.CompareAndSwap(false, true) {
		close(b.started)
	}
	<-b.closed
	return 0, io.EOF
}

func (b *blockingReadSeekCloser) Seek(offset int64, whence int) (int64, error) {
	return 0, nil
}

func (b *blockingReadSeekCloser) Close() error {
	select {
	case <-b.closed:
	default:
		close(b.closed)
	}
	return nil
}

func TestPlayerStatusReportsLoadingWithoutTriggeringTrackEnded(t *testing.T) {
	p := &Player{
		state:  StatePlaying,
		volume: 0.8,
	}

	var endedCalls atomic.Int32
	p.SetOnTrackEnded(func() {
		endedCalls.Add(1)
	})

	reader := newBlockingReadSeekCloser()
	done := make(chan error, 1)
	go func() {
		done <- p.Play(reader, ".flac", TrackInfo{
			InfoHash: "abc123",
			FilePath: "album/01.flac",
			FileName: "01.flac",
			Title:    "Track 1",
		})
	}()

	select {
	case <-reader.started:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for decode to start reading")
	}

	st := p.Status()
	if !st.Loading {
		t.Fatalf("expected Status().Loading to be true while buffering")
	}
	if st.State != StateStopped {
		t.Fatalf("expected Status().State to be %q while buffering, got %q", StateStopped, st.State)
	}
	if st.Track == nil || st.Track.InfoHash != "abc123" || st.Track.FilePath != "album/01.flac" {
		t.Fatalf("expected Status().Track to reflect incoming track, got %+v", st.Track)
	}
	if !p.IsLoading("ABC123") {
		t.Fatalf("expected IsLoading to match case-insensitively")
	}
	if endedCalls.Load() != 0 {
		t.Fatalf("expected onTrackEnded not to fire during track switch, got %d", endedCalls.Load())
	}

	p.Stop()

	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("expected nil error when load is superseded by Stop, got %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for cancelled loadTrack to return")
	}

	st = p.Status()
	if st.Loading {
		t.Fatalf("expected Status().Loading to be false after Stop")
	}
	if endedCalls.Load() != 0 {
		t.Fatalf("expected onTrackEnded not to fire after Stop, got %d", endedCalls.Load())
	}
}
