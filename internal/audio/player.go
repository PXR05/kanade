package audio

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"kanade/internal/metadata"

	"github.com/gopxl/beep/v2"
	"github.com/gopxl/beep/v2/effects"
)

const (
	outputSampleRate = beep.SampleRate(44100)
	dbPerOctave      = 6.020599913279624
)

type preloadedTrack struct {
	path        string
	streamer    beep.StreamSeekCloser
	format      beep.Format
	info        AudioInfo
	totalLength time.Duration
}

var (
	speakerInitOnce sync.Once
	speakerInitErr  error
)

func initSpeaker() error {
	speakerInitOnce.Do(func() {
		bufSize := outputSampleRate.N(time.Second / 10)
		if err := outputInit(outputSampleRate, bufSize); err != nil {
			speakerInitErr = fmt.Errorf("failed to initialize audio output: %w", err)
		}
	})
	return speakerInitErr
}

type AudioInfo struct {
	Codec         string
	SampleRate    int
	BitDepth      int
	Channels      int
	Bitrate       int
	FileSize      int64
	Backend       string
	BitPerfect    bool
	OutputRate    int
	OutputDepth   int
	OutputBackend string
}

type Player struct {
	mu            sync.RWMutex
	streamer      *trackedStreamer
	ctrl          *beep.Ctrl
	volume        *effects.Volume
	meter         *levelMeter
	format        beep.Format
	speakerReady  bool
	isPlaying     atomic.Bool
	currentFile   string
	info          AudioInfo
	totalLength   time.Duration
	volumeLevel   float64
	preMuteVolume float64
	replayGainDB  float64
	muted         bool
	bitPerfect    bool
	audioDevice   string
	bp            *bitPerfectSession
	preloaded     *preloadedTrack
	preloadMu     sync.Mutex
	closed        atomic.Bool
	playbackDone  chan struct{}
	playbackErr   chan error
	generation    atomic.Uint64
}

func (p *Player) SetBitPerfect(enabled bool) {
	p.mu.Lock()
	p.bitPerfect = enabled
	p.mu.Unlock()
	if enabled {
		p.ClearPreload()
	}
}

func (p *Player) SetReplayGainDB(db float64) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.replayGainDB = db
	if p.volume != nil {
		outputLock()
		p.applyVolumeLocked()
		outputUnlock()
	}
}

func (p *Player) ReplayGainDB() float64 {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.replayGainDB
}

func (p *Player) ClearPreload() {
	p.mu.Lock()
	pre := p.preloaded
	p.preloaded = nil
	p.mu.Unlock()
	if pre != nil && pre.streamer != nil {
		_ = pre.streamer.Close()
	}
}

func (p *Player) PreloadedFile() string {
	p.mu.RLock()
	defer p.mu.RUnlock()
	if p.preloaded == nil {
		return ""
	}
	return p.preloaded.path
}

func prepareStreamer(filePath string) (*preloadedTrack, error) {
	streamer, format, info, err := decodeAudio(filePath)
	if err != nil {
		return nil, err
	}
	var finalStreamer beep.StreamSeekCloser = streamer
	finalFormat := format
	if format.SampleRate != outputSampleRate {
		origLen := streamer.Len()
		targetLen := 0
		if origLen > 0 {
			targetLen = outputSampleRate.N(format.SampleRate.D(origLen))
		}
		finalFormat.SampleRate = outputSampleRate
		finalStreamer = &resampledSeekCloser{
			Streamer:       beep.Resample(3, format.SampleRate, outputSampleRate, streamer),
			original:       streamer,
			length:         targetLen,
			originalFormat: format,
			targetFormat:   finalFormat,
			quality:        3,
		}
	}
	var totalLength time.Duration
	if totalSamples := finalStreamer.Len(); totalSamples > 0 {
		totalLength = finalFormat.SampleRate.D(totalSamples)
	}
	return &preloadedTrack{
		path:        filePath,
		streamer:    finalStreamer,
		format:      finalFormat,
		info:        info,
		totalLength: totalLength,
	}, nil
}

func (p *Player) Preload(filePath string) error {
	if filePath == "" || p.closed.Load() || p.BitPerfect() {
		return nil
	}
	p.preloadMu.Lock()
	defer p.preloadMu.Unlock()

	p.mu.RLock()
	already := (p.preloaded != nil && p.preloaded.path == filePath) || p.currentFile == filePath
	closed := p.closed.Load() || p.bitPerfect
	p.mu.RUnlock()
	if already || closed {
		return nil
	}

	pre, err := prepareStreamer(filePath)
	if err != nil {
		return err
	}

	p.mu.Lock()
	if p.closed.Load() || p.bitPerfect || p.currentFile == filePath {
		p.mu.Unlock()
		_ = pre.streamer.Close()
		return nil
	}
	old := p.preloaded
	p.preloaded = pre
	p.mu.Unlock()
	if old != nil && old.streamer != nil {
		_ = old.streamer.Close()
	}
	return nil
}

func (p *Player) BitPerfect() bool {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.bitPerfect
}

func (p *Player) SetAudioDevice(device string) {
	p.mu.Lock()
	p.audioDevice = strings.TrimSpace(device)
	p.mu.Unlock()
}

func (p *Player) AudioDevice() string {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.audioDevice
}

func NewPlayer(initialVolume float64) *Player {
	if initialVolume < 0 {
		initialVolume = 0
	}
	if initialVolume > 1 {
		initialVolume = 1
	}
	return &Player{
		volumeLevel:   initialVolume,
		preMuteVolume: max(initialVolume, 0.5),
		playbackDone:  make(chan struct{}, 1),
		playbackErr:   make(chan error, 1),
	}
}

func (p *Player) Load(filePath string) error {
	if p.closed.Load() {
		return errors.New("player is closed")
	}
	if _, err := os.Stat(filePath); err != nil {
		return fmt.Errorf("file not accessible: %w", err)
	}

	wantBP := p.BitPerfect()
	dev := p.AudioDevice()

	if wantBP {
		if sink, ok := resolveBitPerfectSink(dev); ok {
			return p.loadBitPerfect(filePath, sink)
		}
	}

	var pre *preloadedTrack
	if !wantBP {
		p.mu.Lock()
		if p.preloaded != nil && p.preloaded.path == filePath {
			pre = p.preloaded
			p.preloaded = nil
		}
		p.mu.Unlock()
	}

	if pre == nil {
		var err error
		pre, err = prepareStreamer(filePath)
		if err != nil {
			return err
		}
	}

	p.mu.Lock()
	if p.closed.Load() {
		p.mu.Unlock()
		_ = pre.streamer.Close()
		return errors.New("player is closed")
	}

	oldBP := p.bp
	p.bp = nil
	oldPre := p.preloaded
	p.preloaded = nil
	p.mu.Unlock()

	if oldBP != nil {
		_ = oldBP.Close()
	}
	if oldPre != nil && oldPre.streamer != nil {
		_ = oldPre.streamer.Close()
	}

	p.mu.Lock()
	defer p.mu.Unlock()

	if p.closed.Load() {
		_ = pre.streamer.Close()
		return errors.New("player is closed")
	}

	if !p.speakerReady {
		if err := initSpeaker(); err != nil {
			_ = pre.streamer.Close()
			return err
		}
		p.speakerReady = true
	}

	p.generation.Add(1)
	outputClear()
	if p.streamer != nil {
		_ = p.streamer.Close()
		p.streamer = nil
	}
	p.drainDone()

	finalStreamer := pre.streamer
	finalFormat := pre.format
	info := pre.info

	info.OutputRate = int(finalFormat.SampleRate)
	info.OutputDepth = 16
	if wantBP {
		info.BitPerfect = true
		info.OutputBackend = "direct"
	} else {
		info.BitPerfect = false
		info.OutputBackend = "standard"
	}

	tracked := &trackedStreamer{inner: finalStreamer}
	p.streamer = tracked
	p.format = finalFormat
	p.currentFile = filePath
	p.info = info
	p.totalLength = pre.totalLength
	p.isPlaying.Store(false)

	p.ctrl = &beep.Ctrl{Streamer: tracked, Paused: true}
	if wantBP {

		p.volume = nil
		p.meter = &levelMeter{streamer: p.ctrl}
	} else {
		p.volume = &effects.Volume{Streamer: p.ctrl, Base: 2}
		p.applyVolumeLocked()
		p.meter = &levelMeter{streamer: p.volume}
	}

	gen := p.generation.Load()
	seq := beep.Seq(p.meter, beep.Callback(func() {
		if p.generation.Load() != gen {
			return
		}

		p.isPlaying.Store(false)
		select {
		case p.playbackDone <- struct{}{}:
		default:
		}
	}))
	outputPlay(seq)

	return nil
}

func (p *Player) loadBitPerfect(filePath string, sink bitPerfectSink) error {
	var fileSize int64
	if fi, err := os.Stat(filePath); err == nil {
		fileSize = fi.Size()
	}

	ext := strings.ToLower(filepath.Ext(filePath))
	codec := strings.TrimPrefix(strings.ToUpper(ext), ".")
	info := AudioInfo{
		Codec:      codec,
		SampleRate: 44100,
		Channels:   2,
		FileSize:   fileSize,
		Backend:    "ffmpeg",
		BitPerfect: true,
	}

	var totalLength time.Duration
	if probed, ok := metadata.ProbeAudio(filePath); ok {
		if probed.Format != "" {
			info.Codec = probed.Format
		}
		if probed.SampleRate > 0 {
			info.SampleRate = probed.SampleRate
		}
		if probed.BitDepth > 0 {
			info.BitDepth = probed.BitDepth
		}
		if probed.Channels > 0 {
			info.Channels = probed.Channels
		}
		if probed.Bitrate > 0 {
			info.Bitrate = probed.Bitrate
		}
		totalLength = probed.Duration
	}
	if info.Bitrate == 0 && fileSize > 0 && totalLength > 0 {
		info.Bitrate = int(float64(fileSize*8)/totalLength.Seconds()/1000.0 + 0.5)
	}

	spec := selectPCMSpec(info.BitDepth)
	info.OutputRate = info.SampleRate
	info.OutputDepth = spec.Bits
	info.OutputBackend = sink.Label

	p.mu.Lock()
	if p.closed.Load() {
		p.mu.Unlock()
		return errors.New("player is closed")
	}
	oldBP := p.bp
	p.bp = nil
	p.mu.Unlock()

	if oldBP != nil {
		_ = oldBP.Close()
	}

	p.mu.Lock()
	defer p.mu.Unlock()

	if p.closed.Load() {
		return errors.New("player is closed")
	}

	gen := p.generation.Add(1)
	if p.speakerReady {
		outputClear()
	}
	if p.streamer != nil {
		_ = p.streamer.Close()
		p.streamer = nil
	}
	p.ctrl = nil
	p.volume = nil
	p.meter = nil
	p.drainDone()

	p.bp = newBitPerfectSession(filePath, info.SampleRate, info.Channels, spec, sink, totalLength, func() {
		if p.generation.Load() != gen {
			return
		}
		p.isPlaying.Store(false)
		select {
		case p.playbackDone <- struct{}{}:
		default:
		}
	}, func(err error) {
		if p.generation.Load() != gen {
			return
		}
		p.isPlaying.Store(false)
		select {
		case p.playbackErr <- err:
		default:
		}
	})
	p.format = beep.Format{
		SampleRate:  beep.SampleRate(info.SampleRate),
		NumChannels: info.Channels,
		Precision:   spec.BytesPerSample,
	}
	p.currentFile = filePath
	p.info = info
	p.totalLength = totalLength
	p.isPlaying.Store(false)
	return nil
}

func (p *Player) Play() error {
	if p.closed.Load() {
		return errors.New("player is closed")
	}

	p.mu.RLock()
	bp := p.bp
	p.mu.RUnlock()
	if bp != nil {
		if err := bp.Play(); err != nil {
			return err
		}
		p.isPlaying.Store(true)
		return nil
	}

	p.mu.Lock()
	defer p.mu.Unlock()

	if p.closed.Load() {
		return errors.New("player is closed")
	}
	if p.ctrl == nil {
		return errors.New("no track loaded")
	}
	outputLock()
	p.ctrl.Paused = false
	outputUnlock()
	p.isPlaying.Store(true)
	return nil
}

func (p *Player) Pause() error {
	if p.closed.Load() {
		return errors.New("player is closed")
	}

	p.mu.RLock()
	bp := p.bp
	p.mu.RUnlock()
	if bp != nil {
		if err := bp.Pause(); err != nil {
			return err
		}
		p.isPlaying.Store(false)
		return nil
	}

	p.mu.Lock()
	defer p.mu.Unlock()

	if p.closed.Load() {
		return errors.New("player is closed")
	}
	if p.ctrl == nil {
		return errors.New("no track loaded")
	}
	outputLock()
	p.ctrl.Paused = true
	outputUnlock()
	p.isPlaying.Store(false)
	return nil
}

func (p *Player) TogglePlayPause() (bool, error) {
	if p.closed.Load() {
		return false, errors.New("player is closed")
	}

	p.mu.RLock()
	bp := p.bp
	p.mu.RUnlock()
	if bp != nil {
		if bp.IsPlaying() {
			if err := bp.Pause(); err != nil {
				return false, err
			}
			p.isPlaying.Store(false)
			return false, nil
		}
		if err := bp.Play(); err != nil {
			return false, err
		}
		p.isPlaying.Store(true)
		return true, nil
	}

	p.mu.Lock()
	defer p.mu.Unlock()

	if p.closed.Load() {
		return false, errors.New("player is closed")
	}
	if p.ctrl == nil {
		return false, errors.New("no track loaded")
	}
	outputLock()
	p.ctrl.Paused = !p.ctrl.Paused
	playing := !p.ctrl.Paused
	outputUnlock()
	p.isPlaying.Store(playing)
	return playing, nil
}

func (p *Player) Stop() error {
	if p.closed.Load() {
		return nil
	}

	p.mu.RLock()
	bp := p.bp
	p.mu.RUnlock()
	if bp != nil {
		_ = bp.Stop()
		p.isPlaying.Store(false)
		p.drainDone()
		return nil
	}

	p.mu.Lock()
	defer p.mu.Unlock()

	if p.closed.Load() || p.streamer == nil {
		return nil
	}
	outputLock()
	if p.ctrl != nil {
		p.ctrl.Paused = true
	}
	_ = p.streamer.Seek(0)
	outputUnlock()
	p.isPlaying.Store(false)
	p.drainDone()
	return nil
}

func (p *Player) Seek(position time.Duration) error {
	if p.closed.Load() {
		return errors.New("player is closed")
	}

	p.mu.RLock()
	bp := p.bp
	p.mu.RUnlock()
	if bp != nil {
		return bp.Seek(position)
	}

	p.mu.Lock()
	defer p.mu.Unlock()

	if p.closed.Load() {
		return errors.New("player is closed")
	}
	if p.streamer == nil {
		return errors.New("no track loaded")
	}
	if position < 0 {
		position = 0
	}
	if p.totalLength > 0 && position > p.totalLength {
		position = p.totalLength
	}

	samplePos := p.format.SampleRate.N(position)
	maxSamples := p.streamer.Len()
	if maxSamples > 0 && samplePos >= maxSamples {
		samplePos = max(0, maxSamples-1)
	}

	outputLock()
	err := p.streamer.Seek(samplePos)
	outputUnlock()
	return err
}

func (p *Player) SeekRelative(delta time.Duration) error {
	cur := p.Position()
	return p.Seek(cur + delta)
}

func (p *Player) SetVolume(v float64) {
	if v < 0 {
		v = 0
	}
	if v > 1 {
		v = 1
	}
	p.mu.Lock()
	defer p.mu.Unlock()

	p.volumeLevel = v
	if v > 0 {
		p.preMuteVolume = v
		p.muted = false
	} else {
		p.muted = true
	}
	if p.volume != nil {
		outputLock()
		p.applyVolumeLocked()
		outputUnlock()
	}
}

func (p *Player) ToggleMute() bool {
	p.mu.Lock()
	defer p.mu.Unlock()

	if p.muted || p.volumeLevel == 0 {
		p.muted = false
		if p.volumeLevel == 0 {
			p.volumeLevel = max(p.preMuteVolume, 0.5)
		}
	} else {
		p.preMuteVolume = p.volumeLevel
		p.muted = true
	}
	if p.volume != nil {
		outputLock()
		p.applyVolumeLocked()
		outputUnlock()
	}
	return p.muted
}

func (p *Player) applyVolumeLocked() {
	if p.volume == nil {
		return
	}
	if p.muted || p.volumeLevel <= 0.001 {
		p.volume.Silent = true
		return
	}
	p.volume.Silent = false
	p.volume.Volume = (p.volumeLevel-1.0)*5.0 + p.replayGainDB/dbPerOctave
}

func (p *Player) Volume() float64 {
	p.mu.RLock()
	defer p.mu.RUnlock()
	if p.muted {
		return 0
	}
	return p.volumeLevel
}

func (p *Player) IsMuted() bool {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.muted || p.volumeLevel == 0
}

func (p *Player) IsPlaying() bool {
	return p.isPlaying.Load()
}

func (p *Player) Position() time.Duration {
	p.mu.RLock()
	bp := p.bp
	streamer := p.streamer
	sr := p.format.SampleRate
	total := p.totalLength
	p.mu.RUnlock()
	if bp != nil {
		return bp.Position()
	}
	if streamer == nil || sr == 0 {
		return 0
	}
	d := sr.D(streamer.Position())
	if total > 0 && d > total {
		return total
	}
	return max(0, d)
}

func (p *Player) Duration() time.Duration {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.totalLength
}

func (p *Player) Info() AudioInfo {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.info
}

func (p *Player) CurrentFile() string {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.currentFile
}

func (p *Player) PeakLevels() (float64, float64) {
	p.mu.RLock()
	meter := p.meter
	p.mu.RUnlock()
	if meter == nil || !p.isPlaying.Load() {
		return 0, 0
	}
	return meter.Levels()
}

func (p *Player) DoneChan() <-chan struct{} {
	return p.playbackDone
}

func (p *Player) ErrChan() <-chan error {
	return p.playbackErr
}

func (p *Player) drainDone() {
	for {
		select {
		case <-p.playbackDone:
		case <-p.playbackErr:
		default:
			return
		}
	}
}

func (p *Player) Close() error {
	if !p.closed.CompareAndSwap(false, true) {
		return nil
	}
	p.mu.Lock()
	p.generation.Add(1)
	bp := p.bp
	p.bp = nil
	pre := p.preloaded
	p.preloaded = nil
	if p.speakerReady {
		outputClear()
	}
	p.isPlaying.Store(false)
	var err error
	if p.streamer != nil {
		err = p.streamer.Close()
		p.streamer = nil
	}
	p.ctrl = nil
	p.volume = nil
	p.meter = nil
	p.mu.Unlock()

	if pre != nil && pre.streamer != nil {
		_ = pre.streamer.Close()
	}
	if bp != nil {
		_ = bp.Close()
	}
	return err
}
