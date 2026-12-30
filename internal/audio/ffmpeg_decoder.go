package audio

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gopxl/beep/v2"
)

const ffmpegSampleRate = beep.SampleRate(44100)

var (
	ffmpegOnce sync.Once
	ffmpegBin  string
)

func FFmpegPath() string {
	ffmpegOnce.Do(func() {
		if p, err := exec.LookPath("ffmpeg"); err == nil {
			ffmpegBin = p
		}
	})
	return ffmpegBin
}

func HasFFmpeg() bool {
	return FFmpegPath() != ""
}

type ffmpegStream struct {
	mu       sync.Mutex
	filePath string
	rate     beep.SampleRate
	length   int
	pos      int
	cmd      *exec.Cmd
	stdout   io.ReadCloser
	reader   *bufio.Reader
	stderr   bytes.Buffer
	buf      []byte
	closed   bool
	err      error
}

func openFFmpegStream(filePath string, duration time.Duration) (beep.StreamSeekCloser, beep.Format, error) {
	if !HasFFmpeg() {
		return nil, beep.Format{}, errors.New("ffmpeg not found in PATH (required for this audio format)")
	}
	format := beep.Format{
		SampleRate:  ffmpegSampleRate,
		NumChannels: 2,
		Precision:   2,
	}
	totalSamples := 0
	if duration > 0 {
		totalSamples = ffmpegSampleRate.N(duration)
	}
	s := &ffmpegStream{
		filePath: filePath,
		rate:     ffmpegSampleRate,
		length:   totalSamples,
	}
	if err := s.startAt(0); err != nil {
		return nil, beep.Format{}, err
	}
	return s, format, nil
}

func (s *ffmpegStream) startAt(samplePos int) error {
	s.stopProcess()
	if samplePos < 0 {
		samplePos = 0
	}
	sec := float64(samplePos) / float64(s.rate)
	args := []string{"-v", "error"}
	if sec > 0 {
		args = append(args, "-ss", strconv.FormatFloat(sec, 'f', 3, 64))
	}
	args = append(args,
		"-i", s.filePath,
		"-vn",
		"-f", "s16le",
		"-acodec", "pcm_s16le",
		"-ac", "2",
		"-ar", strconv.Itoa(int(s.rate)),
		"pipe:1",
	)
	cmd := exec.Command(FFmpegPath(), args...)
	s.stderr.Reset()
	cmd.Stderr = &s.stderr
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return fmt.Errorf("ffmpeg pipe: %w", err)
	}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("ffmpeg start: %w", err)
	}
	s.cmd = cmd
	s.stdout = stdout
	s.reader = bufio.NewReaderSize(stdout, 64*1024)
	s.pos = samplePos
	s.err = nil

	if _, err := s.reader.Peek(4); err != nil {
		s.stopProcess()
		msg := strings.TrimSpace(s.stderr.String())
		if msg != "" {
			return fmt.Errorf("ffmpeg decode failed: %s", msg)
		}
		return fmt.Errorf("ffmpeg produced no audio: %w", err)
	}
	return nil
}

func (s *ffmpegStream) stopProcess() {
	if s.stdout != nil {
		_ = s.stdout.Close()
		s.stdout = nil
	}
	if s.cmd != nil {
		if s.cmd.Process != nil {
			_ = s.cmd.Process.Kill()
		}
		_ = s.cmd.Wait()
		s.cmd = nil
	}
	s.reader = nil
}

func (s *ffmpegStream) Stream(samples [][2]float64) (int, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.closed || s.reader == nil {
		return 0, false
	}

	needed := len(samples) * 4
	if cap(s.buf) < needed {
		s.buf = make([]byte, needed)
	}
	buf := s.buf[:needed]

	nBytes, err := io.ReadFull(s.reader, buf)
	frames := nBytes / 4
	for i := range frames {
		off := i * 4
		left := int16(binary.LittleEndian.Uint16(buf[off : off+2]))
		right := int16(binary.LittleEndian.Uint16(buf[off+2 : off+4]))
		samples[i][0] = float64(left) / 32768.0
		samples[i][1] = float64(right) / 32768.0
	}
	s.pos += frames
	if s.pos > s.length {
		s.length = s.pos
	}

	if err != nil {
		if err != io.EOF && err != io.ErrUnexpectedEOF {
			s.err = err
		}
		if frames > 0 {
			return frames, true
		}
		return 0, false
	}
	return frames, true
}

func (s *ffmpegStream) Err() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.err
}

func (s *ffmpegStream) Len() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.length
}

func (s *ffmpegStream) Position() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.pos
}

func (s *ffmpegStream) Seek(p int) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return errors.New("stream closed")
	}
	if p < 0 {
		p = 0
	}
	if s.length > 0 && p > s.length {
		p = s.length
	}
	return s.startAt(p)
}

func (s *ffmpegStream) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return nil
	}
	s.closed = true
	s.stopProcess()
	return nil
}
