// Package audio provides audio playback using gopxl/beep.
// It supports streaming from an io.ReadSeekCloser (i.e., directly from a
// torrent file reader) without requiring the full file to be downloaded.
package audio

import (
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/gopxl/beep"
	"github.com/gopxl/beep/effects"
	"github.com/gopxl/beep/mp3"
	"github.com/gopxl/beep/speaker"
	"github.com/gopxl/beep/vorbis"
	"github.com/gopxl/beep/wav"
	"github.com/user/torrent-player/internal/logger"
)

const (
	sampleRate   = beep.SampleRate(44100)
	bufferSize   = 512
	seekStepSec  = 10 // seconds to skip forward/backward
	fadeDuration = 35 * time.Millisecond
	fadeSteps    = 14
)

// PlayerState represents the current state of the audio player.
type PlayerState string

const (
	StatePlaying PlayerState = "playing"
	StatePaused  PlayerState = "paused"
	StateStopped PlayerState = "stopped"
)

// TrackInfo describes the currently playing track.
type TrackInfo struct {
	InfoHash  string `json:"infoHash"`
	FilePath  string `json:"filePath"`
	FileName  string `json:"fileName"`
	Title     string `json:"title,omitempty"`
	Artist    string `json:"artist,omitempty"`
	Album     string `json:"album,omitempty"`
	CoverPath string `json:"coverPath,omitempty"`
}

// Status is a snapshot of the player's current state (for the UI).
type Status struct {
	State       PlayerState `json:"state"`
	Track       *TrackInfo  `json:"track,omitempty"`
	PositionSec float64     `json:"positionSec"`
	DurationSec float64     `json:"durationSec"`
	Volume      float64     `json:"volume"` // 0.0 – 1.0
	Loading     bool        `json:"loading,omitempty"`
}

// Player manages audio playback.
type Player struct {
	mu              sync.Mutex
	state           PlayerState
	ctrl            *beep.Ctrl
	vol             *effects.Volume
	streamer        beep.StreamSeekCloser
	format          beep.Format
	track           *TrackInfo
	volume          float64 // 0.0 – 1.0, mapped to beep volume
	onTrackEnded    func()
	loadGen         uint64
	fadeGen         uint64
	loading         bool
	loadingInfoHash string
	loadingReader   io.ReadSeekCloser
}

// NewPlayer initialises the speaker and returns a Player.
func NewPlayer() (*Player, error) {
	if err := speaker.Init(sampleRate, sampleRate.N(time.Second/10)); err != nil {
		return nil, fmt.Errorf("init speaker: %w", err)
	}
	return &Player{
		state:  StateStopped,
		volume: 0.8,
	}, nil
}

// SetOnTrackEnded sets a callback invoked when a track finishes playback.
func (p *Player) SetOnTrackEnded(cb func()) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.onTrackEnded = cb
}

func (p *Player) playStreamerLocked(paused bool) {
	var resampled beep.Streamer = p.streamer
	if p.format.SampleRate != sampleRate {
		resampled = beep.Resample(4, p.format.SampleRate, sampleRate, p.streamer)
	}

	p.ctrl = &beep.Ctrl{Streamer: resampled, Paused: paused}
	p.vol = &effects.Volume{
		Streamer: p.ctrl,
		Base:     2,
		Volume:   p.dbVolume(),
		Silent:   p.volume <= 0.001,
	}

	speaker.Clear()
	speaker.Play(beep.Seq(p.vol, beep.Callback(func() {
		p.mu.Lock()
		p.state = StateStopped
		cb := p.onTrackEnded
		p.mu.Unlock()
		if cb != nil {
			go cb()
		}
	})))
}

// Play opens an audio stream from r and starts playback.
// ext must be the file extension (e.g. ".mp3", ".flac").
func (p *Player) Play(r io.ReadSeekCloser, ext string, track TrackInfo) error {
	return p.loadTrack(r, ext, track, false, 0)
}

// LoadPaused opens an audio stream from r, seeks to positionSec, and leaves playback paused.
func (p *Player) LoadPaused(r io.ReadSeekCloser, ext string, track TrackInfo, positionSec float64) error {
	return p.loadTrack(r, ext, track, true, positionSec)
}

// IsLoading reports whether the player is currently buffering/decoding a stream for infoHash.
func (p *Player) IsLoading(infoHash string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.loadingInfoHash != "" && strings.EqualFold(p.loadingInfoHash, infoHash)
}

func (p *Player) loadTrack(r io.ReadSeekCloser, ext string, track TrackInfo, startPaused bool, positionSec float64) error {
	p.mu.Lock()
	// Stop any existing playback and bump generation before blocking on stream decode
	prevLoader := p.loadingReader
	p.loadingReader = r
	p.stopLocked()
	p.loadGen++
	gen := p.loadGen
	p.loading = true
	p.loadingInfoHash = track.InfoHash
	p.track = &track
	p.mu.Unlock()

	if prevLoader != nil {
		_ = prevLoader.Close()
	}

	logger.Debug("audio", "loadTrack start: hash=%s file=%q ext=%s paused=%v", track.InfoHash, track.FileName, ext, startPaused)
	streamer, format, err := decode(r, ext)

	p.mu.Lock()
	defer p.mu.Unlock()

	if gen != p.loadGen {
		logger.Debug("audio", "loadTrack superseded while buffering: %q", track.FileName)
		// Another track or Stop() superseded this load while buffering
		if streamer != nil {
			_ = streamer.Close()
		} else {
			_ = r.Close()
		}
		return nil
	}
	p.loading = false
	p.loadingInfoHash = ""
	if p.loadingReader == r {
		p.loadingReader = nil
	}

	if err != nil {
		_ = r.Close()
		logger.Error("audio", "decode audio failed (%q, ext=%s): %v", track.FileName, ext, err)
		return fmt.Errorf("decode audio: %w", err)
	}
	logger.Debug("audio", "loadTrack ready: %q sampleRate=%d len=%d", track.FileName, format.SampleRate, streamer.Len())

	p.streamer = streamer
	p.format = format
	p.track = &track

	if positionSec > 0 && format.SampleRate > 0 {
		samplePos := format.SampleRate.N(time.Duration(positionSec * float64(time.Second)))
		if maxLen := streamer.Len(); maxLen > 0 && samplePos > maxLen {
			samplePos = maxLen
		}
		if samplePos > 0 {
			_ = streamer.Seek(samplePos)
		}
	}

	if startPaused {
		p.state = StatePaused
	} else {
		p.state = StatePlaying
	}
	p.playStreamerLocked(startPaused)

	return nil
}

// Pause toggles pause/resume with a short fade-out/fade-in to avoid clicks.
func (p *Player) Pause() {
	p.mu.Lock()

	if p.streamer == nil {
		p.mu.Unlock()
		return
	}

	if p.state == StateStopped {
		if p.streamer.Len() > 0 && p.streamer.Position() >= p.streamer.Len() {
			_ = p.streamer.Seek(0)
		}
		p.playStreamerLocked(false)
		p.state = StatePlaying
		p.mu.Unlock()
		return
	}

	if p.ctrl == nil {
		p.mu.Unlock()
		return
	}

	ctrl := p.ctrl
	vol := p.vol
	targetVol := p.volume
	targetDB := p.dbVolume()
	targetSilent := targetVol <= 0.001
	p.fadeGen++
	gen := p.fadeGen

	if p.state == StatePaused {
		p.state = StatePlaying
		if vol == nil || targetSilent {
			speaker.Lock()
			ctrl.Paused = false
			speaker.Unlock()
			p.mu.Unlock()
			return
		}
		speaker.Lock()
		vol.Volume = -20
		vol.Silent = true
		ctrl.Paused = false
		speaker.Unlock()
		p.mu.Unlock()

		p.rampVolume(gen, ctrl, vol, targetVol, targetDB, targetSilent, true)
		return
	}

	p.state = StatePaused
	if vol == nil || targetSilent {
		speaker.Lock()
		ctrl.Paused = true
		speaker.Unlock()
		p.mu.Unlock()
		return
	}
	p.mu.Unlock()

	p.rampVolume(gen, ctrl, vol, targetVol, targetDB, targetSilent, false)
}

func (p *Player) rampVolume(gen uint64, ctrl *beep.Ctrl, vol *effects.Volume, targetVol, targetDB float64, targetSilent bool, fadeIn bool) {
	stepDur := fadeDuration / fadeSteps
	for i := 1; i <= fadeSteps; i++ {
		time.Sleep(stepDur)
		var frac float64
		if fadeIn {
			frac = float64(i) / float64(fadeSteps)
		} else {
			frac = float64(fadeSteps-i) / float64(fadeSteps)
		}

		p.mu.Lock()
		if p.fadeGen != gen || p.ctrl != ctrl || p.vol != vol {
			p.mu.Unlock()
			return
		}
		isFinal := i == fadeSteps
		speaker.Lock()
		if isFinal {
			if !fadeIn {
				ctrl.Paused = true
			}
			vol.Volume = targetDB
			vol.Silent = targetSilent
		} else {
			v := targetVol * frac
			vol.Volume = volumeToDB(v)
			vol.Silent = v <= 0.001
		}
		speaker.Unlock()
		p.mu.Unlock()
	}
}

// SeekTo seeks to position seconds from the start.
func (p *Player) SeekTo(seconds float64) error {
	p.mu.Lock()
	defer p.mu.Unlock()

	if p.streamer == nil || p.format.SampleRate == 0 {
		return nil
	}

	samplePos := p.format.SampleRate.N(time.Duration(seconds * float64(time.Second)))
	if samplePos < 0 {
		samplePos = 0
	}
	if maxLen := p.streamer.Len(); maxLen > 0 && samplePos > maxLen {
		samplePos = maxLen
	}

	if p.state == StateStopped {
		err := p.streamer.Seek(samplePos)
		if err != nil {
			return err
		}
		p.playStreamerLocked(false)
		p.state = StatePlaying
		return nil
	}

	wasPaused := p.state == StatePaused
	if !wasPaused && p.ctrl != nil {
		speaker.Lock()
		p.ctrl.Paused = true
		speaker.Unlock()
	}

	err := p.streamer.Seek(samplePos)

	if !wasPaused && p.ctrl != nil {
		speaker.Lock()
		p.ctrl.Paused = false
		speaker.Unlock()
	}

	return err
}

// SeekForward seeks forward by seekStepSec seconds.
func (p *Player) SeekForward() error {
	return p.SeekTo(p.PositionSec() + seekStepSec)
}

// SeekBackward seeks backward by seekStepSec seconds.
func (p *Player) SeekBackward() error {
	pos := p.PositionSec() - seekStepSec
	if pos < 0 {
		pos = 0
	}
	return p.SeekTo(pos)
}

// SetVolume sets volume in range [0.0, 1.0].
func (p *Player) SetVolume(v float64) {
	p.mu.Lock()
	defer p.mu.Unlock()

	if v < 0 {
		v = 0
	}
	if v > 1 {
		v = 1
	}
	p.volume = v
	p.fadeGen++

	if p.vol != nil {
		speaker.Lock()
		if p.state == StatePaused && p.ctrl != nil {
			p.ctrl.Paused = true
		}
		p.vol.Volume = p.dbVolume()
		p.vol.Silent = v <= 0.001
		speaker.Unlock()
	}
}

// Stop stops playback and releases resources.
func (p *Player) Stop() {
	p.mu.Lock()
	p.loadGen++
	p.loading = false
	p.loadingInfoHash = ""
	prevLoader := p.loadingReader
	p.loadingReader = nil
	p.stopLocked()
	p.mu.Unlock()

	if prevLoader != nil {
		_ = prevLoader.Close()
	}
}

// Status returns the current playback status.
func (p *Player) Status() Status {
	p.mu.Lock()
	defer p.mu.Unlock()

	s := Status{
		State:   p.state,
		Track:   p.track,
		Volume:  p.volume,
		Loading: p.loading,
	}

	if p.streamer != nil && p.format.SampleRate > 0 {
		speaker.Lock()
		pos := p.streamer.Position()
		length := p.streamer.Len()
		speaker.Unlock()

		s.PositionSec = p.format.SampleRate.D(pos).Seconds()
		s.DurationSec = p.format.SampleRate.D(length).Seconds()

		// If position reached or passed the end while state was playing, mark stopped
		if p.state == StatePlaying && length > 0 && pos >= length {
			p.state = StateStopped
			s.State = StateStopped
			cb := p.onTrackEnded
			if cb != nil {
				go cb()
			}
		}
	}

	return s
}

// PositionSec returns the current playback position in seconds (thread-safe).
func (p *Player) PositionSec() float64 {
	if p.streamer == nil || p.format.SampleRate == 0 {
		return 0
	}
	speaker.Lock()
	pos := p.streamer.Position()
	speaker.Unlock()
	return p.format.SampleRate.D(pos).Seconds()
}

// stopLocked stops playback. Must be called with p.mu held.
func (p *Player) stopLocked() {
	p.fadeGen++
	speaker.Clear()
	if p.streamer != nil {
		_ = p.streamer.Close()
		p.streamer = nil
	}
	p.ctrl = nil
	p.vol = nil
	// Retain p.track so metadata and cover art remain visible while stopped
	p.state = StateStopped
}

func volumeToDB(v float64) float64 {
	if v <= 0.001 {
		return -20 // effectively silent
	}
	// gain = volume^3 => log2(gain) = 3 * log2(volume)
	return 3.0 * math.Log2(v)
}

// dbVolume converts a linear [0,1] volume to a beep Volume value (Base=2).
// Perceptual audio scaling uses cubic curve (gain = volume^3) so volume behaves naturally.
func (p *Player) dbVolume() float64 {
	return volumeToDB(p.volume)
}

// decode returns a StreamSeekCloser for the given reader and file extension.
func decode(r io.ReadSeekCloser, ext string) (beep.StreamSeekCloser, beep.Format, error) {
	switch strings.ToLower(filepath.Ext(ext)) {
	case ".mp3":
		return mp3.Decode(r)
	case ".flac":
		return DecodeFlac(r)
	case ".ogg":
		return vorbis.Decode(r)
	case ".wav":
		return wav.Decode(r)
	default:
		return nil, beep.Format{}, fmt.Errorf("unsupported audio format: %s", ext)
	}
}

// GetFileDuration returns the duration of an audio file in seconds, or 0 if unable to decode.
func GetFileDuration(filePath string) float64 {
	f, err := os.Open(filePath)
	if err != nil {
		return 0
	}
	defer f.Close()

	ext := filepath.Ext(filePath)
	streamer, format, err := decode(f, ext)
	if err != nil {
		return 0
	}
	defer streamer.Close()

	if format.SampleRate > 0 && streamer.Len() > 0 {
		return format.SampleRate.D(streamer.Len()).Seconds()
	}
	return 0
}
