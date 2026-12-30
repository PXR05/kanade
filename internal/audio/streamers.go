package audio

import (
	"fmt"
	"math"
	"sync"
	"sync/atomic"

	"github.com/gopxl/beep/v2"
)

type trackedStreamer struct {
	inner   beep.StreamSeekCloser
	pos     atomic.Int64
	errMu   sync.Mutex
	failErr error
}

func (t *trackedStreamer) Stream(samples [][2]float64) (n int, ok bool) {
	defer func() {
		if r := recover(); r != nil {
			t.errMu.Lock()
			t.failErr = fmt.Errorf("audio decoder panic: %v", r)
			t.errMu.Unlock()
			n = 0
			ok = false
		}
	}()
	n, ok = t.inner.Stream(samples)
	if n > 0 {
		t.pos.Add(int64(n))
	}
	return n, ok
}

func (t *trackedStreamer) Err() error {
	t.errMu.Lock()
	err := t.failErr
	t.errMu.Unlock()
	if err != nil {
		return err
	}
	return t.inner.Err()
}

func (t *trackedStreamer) Len() int {
	return t.inner.Len()
}

func (t *trackedStreamer) Position() int {
	return int(t.pos.Load())
}

func (t *trackedStreamer) Seek(p int) error {
	if err := t.inner.Seek(p); err != nil {
		return err
	}
	t.pos.Store(int64(p))
	return nil
}

func (t *trackedStreamer) Close() error {
	return t.inner.Close()
}

type levelMeter struct {
	streamer beep.Streamer
	left     atomic.Uint64
	right    atomic.Uint64
}

func (m *levelMeter) Stream(samples [][2]float64) (int, bool) {
	n, ok := m.streamer.Stream(samples)
	if n == 0 {
		m.left.Store(0)
		m.right.Store(0)
		return n, ok
	}
	var sumL, sumR float64
	for i := range n {
		l := samples[i][0]
		r := samples[i][1]
		sumL += l * l
		sumR += r * r
	}
	rmsL := math.Min(1.0, math.Sqrt(sumL/float64(n))*1.8)
	rmsR := math.Min(1.0, math.Sqrt(sumR/float64(n))*1.8)
	m.left.Store(math.Float64bits(rmsL))
	m.right.Store(math.Float64bits(rmsR))
	return n, ok
}

func (m *levelMeter) Err() error { return m.streamer.Err() }

func (m *levelMeter) Levels() (float64, float64) {
	return math.Float64frombits(m.left.Load()), math.Float64frombits(m.right.Load())
}

type resampledSeekCloser struct {
	beep.Streamer
	original       beep.StreamSeekCloser
	length         int
	position       int
	originalFormat beep.Format
	targetFormat   beep.Format
	quality        int
	mu             sync.Mutex
}

func (s *resampledSeekCloser) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.original.Close()
}

func (s *resampledSeekCloser) Len() int {
	return s.length
}

func (s *resampledSeekCloser) Position() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.position
}

func (s *resampledSeekCloser) Seek(p int) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if p < 0 {
		p = 0
	}
	if s.length > 0 && p > s.length {
		p = s.length
	}
	targetDur := s.targetFormat.SampleRate.D(p)
	origPos := s.originalFormat.SampleRate.N(targetDur)
	if origLen := s.original.Len(); origLen > 0 && origPos >= origLen {
		origPos = max(0, origLen-1)
	}
	if err := s.original.Seek(origPos); err != nil {
		return err
	}
	s.Streamer = beep.Resample(s.quality, s.originalFormat.SampleRate, s.targetFormat.SampleRate, s.original)
	s.position = p
	return nil
}

func (s *resampledSeekCloser) Stream(samples [][2]float64) (int, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	n, ok := s.Streamer.Stream(samples)
	s.position += n
	return n, ok
}
