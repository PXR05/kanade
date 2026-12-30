package metadata

import (
	"bytes"
	"encoding/binary"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func TestReplayGainParsingAndPeakClamp(t *testing.T) {
	var rg ReplayGain
	applyReplayGainTag(&rg, "TXXX:replaygain_track_gain", "-6.50 dB")
	applyReplayGainTag(&rg, "----:com.apple.iTunes:REPLAYGAIN_ALBUM_GAIN", "+4.0 dB")
	applyReplayGainTag(&rg, "REPLAYGAIN_ALBUM_PEAK", "0.8")

	if db, ok := rg.GainDB("off"); ok || db != 0 {
		t.Fatalf("expected off -> (0, false), got (%v, %v)", db, ok)
	}
	if db, ok := rg.GainDB("track"); !ok || math.Abs(db-(-6.5)) > 1e-6 {
		t.Fatalf("expected track gain -6.5, got (%v, %v)", db, ok)
	}
	maxNoClip := -20.0 * math.Log10(0.8)
	if db, ok := rg.GainDB("album"); !ok || math.Abs(db-maxNoClip) > 1e-6 {
		t.Fatalf("expected album gain clamped to %v, got (%v, %v)", maxNoClip, db, ok)
	}

	var r128 ReplayGain
	applyReplayGainTag(&r128, "R128_TRACK_GAIN", "-1280")
	if db, ok := r128.GainDB("track"); !ok || math.Abs(db-0.0) > 1e-6 {
		t.Fatalf("expected R128 -1280 -> 0 dB, got (%v, %v)", db, ok)
	}
	if db, ok := r128.GainDB("album"); !ok || math.Abs(db-0.0) > 1e-6 {
		t.Fatalf("expected album fallback to track gain 0 dB, got (%v, %v)", db, ok)
	}
}

func TestReadOggOpusReplayGain(t *testing.T) {
	var buf bytes.Buffer
	buf.WriteString("OggS")
	buf.WriteString("OpusTags")
	vendor := "kanade-test"
	_ = binary.Write(&buf, binary.LittleEndian, uint32(len(vendor)))
	buf.WriteString(vendor)
	comments := []string{
		"REPLAYGAIN_TRACK_GAIN=-5.25 dB",
		"REPLAYGAIN_TRACK_PEAK=0.95",
	}
	_ = binary.Write(&buf, binary.LittleEndian, uint32(len(comments)))
	for _, c := range comments {
		_ = binary.Write(&buf, binary.LittleEndian, uint32(len(c)))
		buf.WriteString(c)
	}

	p := filepath.Join(t.TempDir(), "test.opus")
	if err := os.WriteFile(p, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	rg := ReadReplayGain(p)
	if db, ok := rg.GainDB("track"); !ok || math.Abs(db-(-5.25)) > 1e-6 {
		t.Fatalf("expected -5.25 dB from opus tags, got (%v, %v)", db, ok)
	}
}
