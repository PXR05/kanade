package library

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestSupportedExtensions(t *testing.T) {
	supported := []string{"a.mp3", "b.FLAC", "c.wav", "d.ogg", "e.opus", "f.m4a", "g.aac", "h.wv", "i.dsf"}
	for _, f := range supported {
		if !IsSupportedAudioFile(f) {
			t.Errorf("expected %q to be supported", f)
		}
	}
	if IsSupportedAudioFile("notes.txt") || IsSupportedAudioFile("cover.png") {
		t.Error("non-audio file marked supported")
	}
	if !IsNativeFormat("track.flac") || IsNativeFormat("track.opus") {
		t.Error("IsNativeFormat mismatch")
	}
}

func TestSortAndM3URoundTrip(t *testing.T) {
	dir := t.TempDir()
	sub := filepath.Join(dir, "album")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}

	p1 := filepath.Join(dir, "z_track.wav")
	p2 := filepath.Join(sub, "a_track.opus")
	if err := os.WriteFile(p1, []byte("stub-wav"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p2, []byte("stub-opus"), 0o644); err != nil {
		t.Fatal(err)
	}

	lib := New()
	songs, err := lib.LoadPaths([]string{dir}, true)
	if err != nil {
		t.Fatalf("LoadPaths recursive failed: %v", err)
	}
	if len(songs) != 2 {
		t.Fatalf("expected 2 songs recursively, got %d", len(songs))
	}

	nonRec, err := lib.LoadPaths([]string{dir}, false)
	if err != nil {
		t.Fatalf("LoadPaths non-recursive failed: %v", err)
	}
	if len(nonRec) != 1 {
		t.Fatalf("expected 1 song non-recursively, got %d", len(nonRec))
	}

	SortSongs(songs, SortByTitle)
	if songs[0].Title != "a_track" {
		t.Fatalf("expected a_track first after SortByTitle, got %q", songs[0].Title)
	}

	m3u := filepath.Join(dir, "test.m3u8")
	songs[0].Duration = 123 * time.Second
	if err := SaveM3U(m3u, songs); err != nil {
		t.Fatalf("SaveM3U failed: %v", err)
	}
	entries, err := LoadM3U(m3u)
	if err != nil {
		t.Fatalf("LoadM3U failed: %v", err)
	}
	if len(entries) != 2 {
		t.Fatalf("expected 2 M3U entries, got %d", len(entries))
	}
}
