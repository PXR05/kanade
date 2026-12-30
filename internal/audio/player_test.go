package audio

import (
	"encoding/binary"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func writeTestWAV(t *testing.T, path string, sampleRate, seconds int) {
	t.Helper()
	numSamples := sampleRate * seconds
	channels := 2
	bitsPerSample := 16
	dataSize := numSamples * channels * (bitsPerSample / 8)

	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()

	_, _ = f.Write([]byte("RIFF"))
	_ = binary.Write(f, binary.LittleEndian, uint32(36+dataSize))
	_, _ = f.Write([]byte("WAVE"))

	_, _ = f.Write([]byte("fmt "))
	_ = binary.Write(f, binary.LittleEndian, uint32(16))
	_ = binary.Write(f, binary.LittleEndian, uint16(1))
	_ = binary.Write(f, binary.LittleEndian, uint16(channels))
	_ = binary.Write(f, binary.LittleEndian, uint32(sampleRate))
	_ = binary.Write(f, binary.LittleEndian, uint32(sampleRate*channels*(bitsPerSample/8)))
	_ = binary.Write(f, binary.LittleEndian, uint16(channels*(bitsPerSample/8)))
	_ = binary.Write(f, binary.LittleEndian, uint16(bitsPerSample))

	_, _ = f.Write([]byte("data"))
	_ = binary.Write(f, binary.LittleEndian, uint32(dataSize))

	buf := make([]byte, dataSize)
	for i := range numSamples {
		v := int16(math.Sin(2*math.Pi*440*float64(i)/float64(sampleRate)) * 12000)
		off := i * 4
		binary.LittleEndian.PutUint16(buf[off:], uint16(v))
		binary.LittleEndian.PutUint16(buf[off+2:], uint16(v))
	}
	if _, err := f.Write(buf); err != nil {
		t.Fatal(err)
	}
}

func TestDecodeNativeWAVAndSeek(t *testing.T) {
	wavPath := filepath.Join(t.TempDir(), "tone.wav")
	writeTestWAV(t, wavPath, 44100, 2)

	s, format, info, err := decodeAudio(wavPath)
	if err != nil {
		t.Fatalf("decodeAudio wav failed: %v", err)
	}
	defer s.Close()

	if info.Backend != "native" || info.Codec != "WAV" {
		t.Fatalf("unexpected info: %+v", info)
	}
	if format.SampleRate != 44100 || s.Len() != 88200 {
		t.Fatalf("unexpected format/len: %v / %d", format.SampleRate, s.Len())
	}

	meter := &levelMeter{streamer: s}
	samples := make([][2]float64, 512)
	n, ok := meter.Stream(samples)
	if !ok || n != 512 {
		t.Fatalf("Stream returned %d, %v", n, ok)
	}
	l, r := meter.Levels()
	if l <= 0 || r <= 0 {
		t.Fatalf("expected non-zero VU levels, got (%v, %v)", l, r)
	}

	if err := s.Seek(44100); err != nil {
		t.Fatalf("Seek failed: %v", err)
	}
	if s.Position() != 44100 {
		t.Fatalf("expected position 44100, got %d", s.Position())
	}
}

func TestDecodeFFmpegFallbackOpus(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg not installed")
	}

	dir := t.TempDir()
	wavPath := filepath.Join(dir, "src.wav")
	opusPath := filepath.Join(dir, "tone.opus")
	writeTestWAV(t, wavPath, 48000, 2)

	cmd := exec.Command("ffmpeg", "-y", "-i", wavPath, "-c:a", "libopus", opusPath)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Skipf("ffmpeg opus encode unavailable: %v (%s)", err, string(out))
	}

	s, format, info, err := decodeAudio(opusPath)
	if err != nil {
		t.Fatalf("decodeAudio opus failed: %v", err)
	}
	defer s.Close()

	if info.Backend != "ffmpeg" {
		t.Fatalf("expected ffmpeg backend, got %+v", info)
	}
	if format.SampleRate != outputSampleRate {
		t.Fatalf("expected %v Hz, got %v", outputSampleRate, format.SampleRate)
	}

	samples := make([][2]float64, 1024)
	n, ok := s.Stream(samples)
	if !ok || n == 0 {
		t.Fatalf("ffmpeg stream returned %d, %v (err=%v)", n, ok, s.Err())
	}
	if err := s.Seek(int(outputSampleRate)); err != nil {
		t.Fatalf("ffmpeg seek failed: %v", err)
	}
	n, ok = s.Stream(samples)
	if !ok || n == 0 {
		t.Fatalf("ffmpeg stream after seek returned %d, %v", n, ok)
	}
}

type panickingStreamer struct{}

func (panickingStreamer) Stream([][2]float64) (int, bool) { panic("corrupt frame") }
func (panickingStreamer) Err() error                      { return nil }
func (panickingStreamer) Len() int                        { return 100 }
func (panickingStreamer) Position() int                   { return 0 }
func (panickingStreamer) Seek(int) error                  { return nil }
func (panickingStreamer) Close() error                    { return nil }

func TestTrackedStreamerRecoversPanic(t *testing.T) {
	ts := &trackedStreamer{inner: panickingStreamer{}}
	buf := make([][2]float64, 64)
	n, ok := ts.Stream(buf)
	if ok || n != 0 {
		t.Fatalf("expected (0, false) after panic, got (%d, %v)", n, ok)
	}
	if ts.Err() == nil {
		t.Fatal("expected non-nil Err() after panic")
	}
}

func TestFFmpegRejectsCorruptFileAtLoad(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg not installed")
	}
	bad := filepath.Join(t.TempDir(), "broken.opus")
	if err := os.WriteFile(bad, []byte("not-valid-audio-data"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := decodeAudio(bad); err == nil {
		t.Fatal("expected decodeAudio to reject corrupt opus file immediately")
	}
}

func TestSelectPCMSpec(t *testing.T) {
	cases := []struct {
		depth int
		bits  int
		ff    string
		pw    string
		alsa  string
	}{
		{16, 16, "s16le", "s16", "S16_LE"},
		{24, 24, "s24le", "s24", "S24_3LE"},
		{32, 32, "s32le", "s32", "S32_LE"},
		{0, 32, "s32le", "s32", "S32_LE"},
	}
	for _, tc := range cases {
		spec := selectPCMSpec(tc.depth)
		if spec.Bits != tc.bits || spec.FFmpegFormat != tc.ff || spec.PWFormat != tc.pw || spec.ALSAFormat != tc.alsa {
			t.Fatalf("depth %d: got %+v", tc.depth, spec)
		}
	}
}

func TestBitPerfectLoadAndSeek(t *testing.T) {
	wavPath := filepath.Join(t.TempDir(), "hi_res.wav")
	writeTestWAV(t, wavPath, 48000, 2)

	p := NewPlayer(0.8)
	defer p.Close()
	p.SetBitPerfect(true)

	if err := p.Load(wavPath); err != nil {
		t.Fatalf("bit-perfect Load failed: %v", err)
	}

	info := p.Info()
	if !info.BitPerfect {
		t.Fatalf("expected AudioInfo.BitPerfect=true, got %+v", info)
	}
	if runtime.GOOS == "linux" {
		if _, ok := resolveBitPerfectSink(""); ok {
			if info.OutputRate != 48000 {
				t.Fatalf("expected native 48000 Hz output on Linux bit-perfect, got %d", info.OutputRate)
			}
			if info.OutputDepth != 16 {
				t.Fatalf("expected 16-bit PCM spec for 16-bit WAV, got %d", info.OutputDepth)
			}
		}
	}

	if err := p.Seek(time.Second); err != nil {
		t.Fatalf("bit-perfect Seek failed: %v", err)
	}
	if pos := p.Position(); pos < 900*time.Millisecond || pos > 1100*time.Millisecond {
		t.Fatalf("expected position ~1s after Seek, got %v", pos)
	}
}

func TestListOutputDevicesIncludesAuto(t *testing.T) {
	devs := ListOutputDevices()
	if len(devs) == 0 || devs[0] != "auto" {
		t.Fatalf("expected ListOutputDevices to start with auto, got %v", devs)
	}
}

func TestPreloadAndReplayGain(t *testing.T) {
	wavPath := filepath.Join(t.TempDir(), "preload.wav")
	writeTestWAV(t, wavPath, 44100, 1)

	p := NewPlayer(0.8)
	defer p.Close()

	if err := p.Preload(wavPath); err != nil {
		t.Fatalf("Preload failed: %v", err)
	}
	if got := p.PreloadedFile(); got != wavPath {
		t.Fatalf("expected PreloadedFile=%q, got %q", wavPath, got)
	}

	p.SetReplayGainDB(-6.0)
	if got := p.ReplayGainDB(); got != -6.0 {
		t.Fatalf("expected ReplayGainDB=-6.0, got %v", got)
	}

	p.SetBitPerfect(true)
	if got := p.PreloadedFile(); got != "" {
		t.Fatalf("expected SetBitPerfect(true) to clear preload, got %q", got)
	}
	if err := p.Preload(wavPath); err != nil {
		t.Fatalf("Preload in bit-perfect should be no-op, got %v", err)
	}
	if got := p.PreloadedFile(); got != "" {
		t.Fatalf("expected no preload while bit-perfect enabled, got %q", got)
	}
}

func TestPlayerVolumeMuteAndLifecycle(t *testing.T) {
	p := NewPlayer(1.5)
	if p.Volume() != 1.0 {
		t.Fatalf("expected clamped initial volume 1.0, got %v", p.Volume())
	}
	p.SetAudioDevice("  pipewire  ")
	if p.AudioDevice() != "pipewire" {
		t.Fatalf("expected trimmed device pipewire, got %q", p.AudioDevice())
	}

	p.SetVolume(0.6)
	if p.Volume() != 0.6 || p.IsMuted() {
		t.Fatalf("expected volume 0.6 unmuted, got %v muted=%v", p.Volume(), p.IsMuted())
	}
	if !p.ToggleMute() || !p.IsMuted() || p.Volume() != 0 {
		t.Fatalf("expected muted after ToggleMute, vol=%v muted=%v", p.Volume(), p.IsMuted())
	}
	if p.ToggleMute() || p.IsMuted() || p.Volume() != 0.6 {
		t.Fatalf("expected restored 0.6 after unmute, vol=%v muted=%v", p.Volume(), p.IsMuted())
	}

	p.SetVolume(0)
	if !p.IsMuted() || p.Volume() != 0 {
		t.Fatalf("expected 0 volume to mute, vol=%v muted=%v", p.Volume(), p.IsMuted())
	}
	p.ToggleMute()
	if p.IsMuted() || p.Volume() <= 0 {
		t.Fatalf("expected unmuting from 0 to restore positive volume, got %v", p.Volume())
	}

	if err := p.Play(); err == nil {
		t.Fatal("expected Play without loaded track to fail")
	}
	if err := p.Pause(); err == nil {
		t.Fatal("expected Pause without loaded track to fail")
	}
	if _, err := p.TogglePlayPause(); err == nil {
		t.Fatal("expected TogglePlayPause without loaded track to fail")
	}
	if err := p.Seek(time.Second); err == nil {
		t.Fatal("expected Seek without loaded track to fail")
	}
	if p.Position() != 0 || p.Duration() != 0 || p.IsPlaying() {
		t.Fatal("expected zeroed position/duration/playing before load")
	}
	if l, r := p.PeakLevels(); l != 0 || r != 0 {
		t.Fatalf("expected zero peak levels when stopped, got (%v, %v)", l, r)
	}

	if err := p.Close(); err != nil {
		t.Fatalf("Close failed: %v", err)
	}
	if err := p.Close(); err != nil {
		t.Fatalf("second Close should be idempotent, got %v", err)
	}
	if err := p.Load("/nonexistent.wav"); err == nil {
		t.Fatal("expected Load on closed player to fail")
	}
}
