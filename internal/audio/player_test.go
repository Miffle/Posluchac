package audio

import (
	"io"
	"math"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gopxl/beep"
	"github.com/gopxl/beep/effects"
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

type dummyStreamSeekCloser struct{}

func (dummyStreamSeekCloser) Stream(samples [][2]float64) (int, bool) { return len(samples), true }
func (dummyStreamSeekCloser) Err() error                              { return nil }
func (dummyStreamSeekCloser) Len() int                                { return 44100 }
func (dummyStreamSeekCloser) Position() int                           { return 0 }
func (dummyStreamSeekCloser) Seek(p int) error                        { return nil }
func (dummyStreamSeekCloser) Close() error                            { return nil }

func newTestPlayingPlayer(volume float64) *Player {
	ctrl := &beep.Ctrl{Streamer: dummyStreamSeekCloser{}, Paused: false}
	p := &Player{
		state:    StatePlaying,
		streamer: dummyStreamSeekCloser{},
		ctrl:     ctrl,
		volume:   volume,
	}
	p.vol = &effects.Volume{
		Streamer: ctrl,
		Base:     2,
		Volume:   p.dbVolume(),
		Silent:   volume <= 0.001,
	}
	return p
}

func TestPauseResumeFadePreservesVolumeAndSilent(t *testing.T) {
	p := newTestPlayingPlayer(0.8)
	wantDB := p.dbVolume()

	// Pause: should fade out, set ctrl.Paused = true, and restore volume/silent.
	start := time.Now()
	p.Pause()
	elapsed := time.Since(start)

	if elapsed < fadeDuration/2 {
		t.Fatalf("expected pause fade to take ~%v, got %v", fadeDuration, elapsed)
	}
	if p.state != StatePaused || !p.ctrl.Paused {
		t.Fatalf("expected paused state and ctrl.Paused=true, got state=%q ctrl.Paused=%v", p.state, p.ctrl.Paused)
	}
	if math.Abs(p.vol.Volume-wantDB) > 1e-9 || p.vol.Silent {
		t.Fatalf("expected Volume=%v Silent=false after pause, got Volume=%v Silent=%v", wantDB, p.vol.Volume, p.vol.Silent)
	}

	// Resume: should unpause, fade in, and finish at target volume/silent.
	start = time.Now()
	p.Pause()
	elapsed = time.Since(start)

	if elapsed < fadeDuration/2 {
		t.Fatalf("expected resume fade to take ~%v, got %v", fadeDuration, elapsed)
	}
	if p.state != StatePlaying || p.ctrl.Paused {
		t.Fatalf("expected playing state and ctrl.Paused=false, got state=%q ctrl.Paused=%v", p.state, p.ctrl.Paused)
	}
	if math.Abs(p.vol.Volume-wantDB) > 1e-9 || p.vol.Silent {
		t.Fatalf("expected Volume=%v Silent=false after resume, got Volume=%v Silent=%v", wantDB, p.vol.Volume, p.vol.Silent)
	}
}

func TestPauseResumeWhenSilentIsImmediate(t *testing.T) {
	p := newTestPlayingPlayer(0.0)

	p.Pause()
	if p.state != StatePaused || !p.ctrl.Paused || !p.vol.Silent {
		t.Fatalf("expected silent paused state, got state=%q ctrl.Paused=%v Silent=%v", p.state, p.ctrl.Paused, p.vol.Silent)
	}

	p.Pause()
	if p.state != StatePlaying || p.ctrl.Paused || !p.vol.Silent {
		t.Fatalf("expected silent playing state, got state=%q ctrl.Paused=%v Silent=%v", p.state, p.ctrl.Paused, p.vol.Silent)
	}
}

func TestPauseDoesNotHoldMutexDuringFadeAndRespondsToStop(t *testing.T) {
	p := newTestPlayingPlayer(0.75)

	pauseDone := make(chan struct{})
	go func() {
		p.Pause()
		close(pauseDone)
	}()

	time.Sleep(5 * time.Millisecond)

	// Must not block waiting for the entire fade ramp.
	stopDone := make(chan struct{})
	go func() {
		p.Stop()
		close(stopDone)
	}()

	select {
	case <-stopDone:
	case <-time.After(1 * time.Second):
		t.Fatal("Stop blocked while Pause was fading")
	}

	select {
	case <-pauseDone:
	case <-time.After(1 * time.Second):
		t.Fatal("Pause did not exit after Stop")
	}

	st := p.Status()
	if st.State != StateStopped {
		t.Fatalf("expected StateStopped after concurrent Stop, got %q", st.State)
	}
}

func TestSetVolumeDuringPauseFadeCompletesPause(t *testing.T) {
	p := newTestPlayingPlayer(0.8)
	ctrl := p.ctrl
	vol := p.vol

	pauseDone := make(chan struct{})
	go func() {
		p.Pause()
		close(pauseDone)
	}()

	time.Sleep(5 * time.Millisecond)
	p.SetVolume(0.5)

	select {
	case <-pauseDone:
	case <-time.After(1 * time.Second):
		t.Fatal("Pause did not exit after SetVolume")
	}

	if p.state != StatePaused || !ctrl.Paused {
		t.Fatalf("expected paused state and ctrl.Paused=true after SetVolume during fade-out, got state=%q ctrl.Paused=%v", p.state, ctrl.Paused)
	}
	wantDB := volumeToDB(0.5)
	if math.Abs(vol.Volume-wantDB) > 1e-9 || vol.Silent {
		t.Fatalf("expected Volume=%v Silent=false after SetVolume(0.5), got Volume=%v Silent=%v", wantDB, vol.Volume, vol.Silent)
	}
}
