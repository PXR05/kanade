package audio

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strconv"
	"sync"
	"sync/atomic"
	"time"
)

type pcmSpec struct {
	FFmpegFormat   string
	FFmpegCodec    string
	PWFormat       string
	ALSAFormat     string
	BytesPerSample int
	Bits           int
	ValidBits      int
}

func selectPCMSpec(bitDepth int) pcmSpec {
	switch {
	case bitDepth > 0 && bitDepth <= 16:
		return pcmSpec{
			FFmpegFormat:   "s16le",
			FFmpegCodec:    "pcm_s16le",
			PWFormat:       "s16",
			ALSAFormat:     "S16_LE",
			BytesPerSample: 2,
			Bits:           16,
			ValidBits:      16,
		}
	case bitDepth > 16 && bitDepth <= 24:
		return pcmSpec{
			FFmpegFormat:   "s24le",
			FFmpegCodec:    "pcm_s24le",
			PWFormat:       "s24",
			ALSAFormat:     "S24_3LE",
			BytesPerSample: 3,
			Bits:           24,
			ValidBits:      24,
		}
	default:

		return pcmSpec{
			FFmpegFormat:   "s32le",
			FFmpegCodec:    "pcm_s32le",
			PWFormat:       "s32",
			ALSAFormat:     "S32_LE",
			BytesPerSample: 4,
			Bits:           32,
			ValidBits:      32,
		}
	}
}

type bitPerfectSink struct {
	Kind   string
	Device string
	Label  string
}

type bitPerfectOutput interface {
	Spec() pcmSpec
	Write(pcm []byte) error
	Drain() error
	Close() error
}

func resolveBitPerfectSink(device string) (bitPerfectSink, bool) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		return bitPerfectSink{}, false
	}
	return resolvePlatformBitPerfectSink(device)
}

func ListOutputDevices() []string {
	return listPlatformOutputDevices()
}

type bitPerfectSession struct {
	filePath    string
	sampleRate  int
	channels    int
	spec        pcmSpec
	sink        bitPerfectSink
	totalLength time.Duration
	onEnd       func()
	onError     func(error)

	mu            sync.Mutex
	playing       bool
	closed        bool
	baseOffset    time.Duration
	framesWritten atomic.Int64
	runID         uint64
	cancel        context.CancelFunc
	ffCmd         *exec.Cmd
	output        bitPerfectOutput
	doneCh        chan struct{}
}

func newBitPerfectSession(filePath string, sampleRate, channels int, spec pcmSpec, sink bitPerfectSink, totalLength time.Duration, onEnd func(), onError func(error)) *bitPerfectSession {
	if sampleRate <= 0 {
		sampleRate = 44100
	}
	if channels <= 0 {
		channels = 2
	}
	return &bitPerfectSession{
		filePath:    filePath,
		sampleRate:  sampleRate,
		channels:    channels,
		spec:        spec,
		sink:        sink,
		totalLength: totalLength,
		onEnd:       onEnd,
		onError:     onError,
	}
}

func (s *bitPerfectSession) Play() error {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return errors.New("player is closed")
	}
	if s.playing {
		s.mu.Unlock()
		return nil
	}
	offset := s.baseOffset
	if s.totalLength > 0 && offset >= s.totalLength {
		offset = 0
		s.baseOffset = 0
	}
	doneCh := s.detachPipelineLocked()
	s.mu.Unlock()

	if doneCh != nil {
		<-doneCh
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return errors.New("player is closed")
	}
	if err := s.startPipelineLocked(offset); err != nil {
		s.playing = false
		return err
	}
	s.playing = true
	return nil
}

func (s *bitPerfectSession) Pause() error {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return errors.New("player is closed")
	}
	if !s.playing {
		s.mu.Unlock()
		return nil
	}
	s.baseOffset = s.positionLocked()
	s.framesWritten.Store(0)
	s.playing = false
	doneCh := s.detachPipelineLocked()
	s.mu.Unlock()

	if doneCh != nil {
		<-doneCh
	}
	return nil
}

func (s *bitPerfectSession) Stop() error {
	s.mu.Lock()
	s.playing = false
	s.baseOffset = 0
	s.framesWritten.Store(0)
	doneCh := s.detachPipelineLocked()
	s.mu.Unlock()

	if doneCh != nil {
		<-doneCh
	}
	return nil
}

func (s *bitPerfectSession) Seek(position time.Duration) error {
	if position < 0 {
		position = 0
	}
	if s.totalLength > 0 && position > s.totalLength {
		position = s.totalLength
	}

	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return errors.New("player is closed")
	}
	wasPlaying := s.playing
	s.baseOffset = position
	s.framesWritten.Store(0)
	doneCh := s.detachPipelineLocked()
	s.mu.Unlock()

	if doneCh != nil {
		<-doneCh
	}
	if !wasPlaying {
		return nil
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed || !s.playing {
		return nil
	}
	if err := s.startPipelineLocked(s.baseOffset); err != nil {
		s.playing = false
		return err
	}
	return nil
}

func (s *bitPerfectSession) IsPlaying() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.playing
}

func (s *bitPerfectSession) Position() time.Duration {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.positionLocked()
}

func (s *bitPerfectSession) positionLocked() time.Duration {
	frames := s.framesWritten.Load()
	elapsed := time.Duration(float64(frames) / float64(s.sampleRate) * float64(time.Second))
	pos := s.baseOffset + elapsed
	if s.totalLength > 0 && pos > s.totalLength {
		return s.totalLength
	}
	if pos < 0 {
		return 0
	}
	return pos
}

func (s *bitPerfectSession) Close() error {
	s.mu.Lock()
	s.closed = true
	s.playing = false
	doneCh := s.detachPipelineLocked()
	s.mu.Unlock()

	if doneCh != nil {
		<-doneCh
	}
	return nil
}

func (s *bitPerfectSession) detachPipelineLocked() chan struct{} {
	s.runID++
	if s.cancel != nil {
		s.cancel()
		s.cancel = nil
	}
	if s.ffCmd != nil && s.ffCmd.Process != nil {
		_ = s.ffCmd.Process.Kill()
	}
	if s.output != nil {
		_ = s.output.Close()
		s.output = nil
	}
	s.ffCmd = nil
	doneCh := s.doneCh
	s.doneCh = nil
	return doneCh
}

func (s *bitPerfectSession) startPipelineLocked(offset time.Duration) error {
	s.runID++
	myID := s.runID
	s.baseOffset = offset
	s.framesWritten.Store(0)

	ctx, cancel := context.WithCancel(context.Background())

	out, err := openBitPerfectOutput(ctx, s.sink, s.sampleRate, s.channels, s.spec)
	if err != nil {
		cancel()
		return err
	}
	activeSpec := out.Spec()

	ffArgs := []string{"-hide_banner", "-loglevel", "error", "-nostdin"}
	if offset > 0 {
		ffArgs = append(ffArgs, "-ss", fmt.Sprintf("%.3f", offset.Seconds()))
	}
	ffArgs = append(ffArgs,
		"-i", s.filePath,
		"-vn", "-sn", "-dn",
		"-f", activeSpec.FFmpegFormat,
		"-acodec", activeSpec.FFmpegCodec,
		"-ar", strconv.Itoa(s.sampleRate),
		"-ac", strconv.Itoa(s.channels),
		"-",
	)
	ffCmd := exec.CommandContext(ctx, "ffmpeg", ffArgs...)

	ffOut, err := ffCmd.StdoutPipe()
	if err != nil {
		cancel()
		_ = out.Close()
		return fmt.Errorf("ffmpeg pipe: %w", err)
	}
	if err := ffCmd.Start(); err != nil {
		cancel()
		_ = out.Close()
		return fmt.Errorf("failed to start ffmpeg: %w", err)
	}

	doneCh := make(chan struct{})
	s.cancel = cancel
	s.ffCmd = ffCmd
	s.output = out
	s.doneCh = doneCh

	frameBytes := s.channels * activeSpec.BytesPerSample
	if frameBytes <= 0 {
		frameBytes = 4
	}

	chunkSize := (16384 / frameBytes) * frameBytes
	if chunkSize < frameBytes {
		chunkSize = frameBytes
	}

	go func() {
		defer close(doneCh)
		buf := make([]byte, chunkSize)
		var rem int
		var copyErr error

		for {
			n, rerr := ffOut.Read(buf)
			if n > 0 {
				if werr := out.Write(buf[:n]); werr != nil {
					copyErr = werr
					break
				}
				total := rem + n
				s.framesWritten.Add(int64(total / frameBytes))
				rem = total % frameBytes
			}
			if rerr != nil {
				if rerr != io.EOF {
					copyErr = rerr
				}
				break
			}
		}

		if ctx.Err() == nil && copyErr == nil {
			_ = out.Drain()
		}
		_ = out.Close()
		_ = ffCmd.Wait()

		if ctx.Err() != nil {
			return
		}
		if copyErr != nil {
			var notifyErr func(error)
			s.mu.Lock()
			if s.runID == myID && !s.closed && s.playing {
				s.baseOffset = s.positionLocked()
				s.framesWritten.Store(0)
				s.playing = false
				notifyErr = s.onError
			}
			s.mu.Unlock()
			if notifyErr != nil {
				notifyErr(copyErr)
			}
			return
		}

		var notify func()
		s.mu.Lock()
		if s.runID == myID && !s.closed && s.playing {
			s.playing = false
			if s.totalLength > 0 {
				s.baseOffset = s.totalLength
				s.framesWritten.Store(0)
			}
			notify = s.onEnd
		}
		s.mu.Unlock()

		if notify != nil {
			notify()
		}
	}()

	return nil
}
