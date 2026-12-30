package config

import (
	"path/filepath"
	"reflect"
	"testing"
)

func TestDefaultAndNormalize(t *testing.T) {
	cfg := Config{
		Volume:      1.5,
		Repeat:      RepeatMode("invalid"),
		SeekSeconds: 0,
	}
	cfg.Normalize()

	if cfg.Volume != 1 {
		t.Fatalf("expected clamped volume 1, got %v", cfg.Volume)
	}
	if cfg.Repeat != RepeatAll {
		t.Fatalf("expected fallback repeat %q, got %q", RepeatAll, cfg.Repeat)
	}
	if cfg.SeekSeconds != 5 {
		t.Fatalf("expected fallback seek 5, got %d", cfg.SeekSeconds)
	}

	cfg.Volume = -0.2
	cfg.Normalize()
	if cfg.Volume != 0 {
		t.Fatalf("expected clamped volume 0, got %v", cfg.Volume)
	}
}

func TestSaveAndLoadRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	want := Config{
		Volume:        0.65,
		Shuffle:       true,
		Repeat:        RepeatOne,
		Recursive:     false,
		DynamicAccent: false,
		ShowArt:       false,
		ArtMode:       "kitty",
		ArtSize:       2,
		ShowInfo:      true,
		ShowLyrics:    true,
		SeekSeconds:   10,
		LastDir:       "/tmp/music",
	}
	if err := want.SaveTo(path); err != nil {
		t.Fatalf("SaveTo failed: %v", err)
	}
	got := LoadFrom(path)
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("roundtrip mismatch:\ngot:  %+v\nwant: %+v", got, want)
	}
}

func TestBitPerfectDefaultsOffAndNotPersisted(t *testing.T) {
	if Default().BitPerfect {
		t.Fatal("expected Default().BitPerfect to be false")
	}
	path := filepath.Join(t.TempDir(), "config.json")
	cfg := Default()
	cfg.BitPerfect = true
	if err := cfg.SaveTo(path); err != nil {
		t.Fatalf("SaveTo failed: %v", err)
	}
	got := LoadFrom(path)
	if got.BitPerfect {
		t.Fatal("expected BitPerfect not to persist across restarts")
	}
}

func TestNormalizeExtendedFieldsAndCorruptLoad(t *testing.T) {
	queue := make([]string, 600)
	for i := range queue {
		queue[i] = "/track.flac"
	}
	cfg := Config{
		ArtMode:      "bogus",
		ArtSize:      99,
		LastPosition: -5,
		LastView:     "bogus",
		GroupMode:    "bogus",
		SortField:    "bogus",
		ReplayGain:   "bogus",
		LastQueue:    queue,
	}
	cfg.Normalize()

	if cfg.ArtMode != "halfblock" || cfg.ArtSize != 20 || cfg.LastPosition != 0 ||
		cfg.LastView != "library" || cfg.GroupMode != "flat" || cfg.SortField != "artist" ||
		cfg.ReplayGain != "off" || len(cfg.LastQueue) != 500 {
		t.Fatalf("unexpected normalized config: %+v (queue len=%d)", cfg, len(cfg.LastQueue))
	}

	missing := LoadFrom(filepath.Join(t.TempDir(), "does-not-exist.json"))
	if missing.Volume != Default().Volume || missing.Repeat != Default().Repeat {
		t.Fatalf("expected Default() on missing file, got %+v", missing)
	}
}
