package metadata

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestExtractFallbackAndOggOpusTags(t *testing.T) {
	dir := t.TempDir()
	emptyPath := filepath.Join(dir, "My Track.mp3")
	if err := os.WriteFile(emptyPath, []byte("not-an-mp3"), 0o644); err != nil {
		t.Fatal(err)
	}
	meta := Extract(emptyPath)
	if meta.Title != "My Track" || meta.Artist != "Unknown Artist" || meta.Album != "Unknown Album" || meta.Genre != "Unknown" || meta.Format != "MP3" {
		t.Fatalf("unexpected fallback meta: %+v", meta)
	}

	var buf bytes.Buffer
	buf.WriteString("OggS")
	buf.WriteString("OpusTags")
	vendor := "kanade"
	_ = binary.Write(&buf, binary.LittleEndian, uint32(len(vendor)))
	buf.WriteString(vendor)
	comments := []string{
		"TITLE=Kanade",
		"ARTIST=Sukima Switch",
		"ALBUM=Natsugumo Noise",
		"GENRE=J-Pop",
		"DATE=2004-06-23",
		"TRACKNUMBER=3/12",
		"DISCNUMBER=2/2",
		"METADATA_BLOCK_PICTURE=AAAA",
	}
	_ = binary.Write(&buf, binary.LittleEndian, uint32(len(comments)))
	for _, c := range comments {
		_ = binary.Write(&buf, binary.LittleEndian, uint32(len(c)))
		buf.WriteString(c)
	}

	opusPath := filepath.Join(dir, "kanade.opus")
	if err := os.WriteFile(opusPath, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	got := Extract(opusPath)
	if got.Title != "Kanade" || got.Artist != "Sukima Switch" || got.Album != "Natsugumo Noise" ||
		got.Genre != "J-Pop" || got.Year != 2004 || got.TrackNum != 3 || got.DiscNum != 2 || !got.HasArt || got.Format != "OPUS" {
		t.Fatalf("unexpected opus meta: %+v", got)
	}
}

func TestLoadSidecarLyricsAndLRCEdgeCases(t *testing.T) {
	dir := t.TempDir()
	audioPath := filepath.Join(dir, "song.flac")
	if err := os.WriteFile(audioPath, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if lyr := LoadSidecarLyrics(audioPath); lyr != nil {
		t.Fatalf("expected nil when no sidecar exists, got %+v", lyr)
	}

	lrcPath := filepath.Join(dir, "song.lrc")
	lrcData := "[ti:Kanade]\n[00:10.00][01:20.500]Chorus line\n[00:05.25]Intro line\n"
	if err := os.WriteFile(lrcPath, []byte(lrcData), 0o644); err != nil {
		t.Fatal(err)
	}
	lyr := LoadSidecarLyrics(audioPath)
	if lyr == nil || !lyr.Synced || len(lyr.Lines) != 3 {
		t.Fatalf("expected 3 synced LRC lines, got %+v", lyr)
	}
	if lyr.Lines[0].Text != "Intro line" || lyr.Lines[0].Time != 5*time.Second+250*time.Millisecond {
		t.Fatalf("expected sorted first line at 5.25s, got %+v", lyr.Lines[0])
	}
	if lyr.Lines[2].Text != "Chorus line" || lyr.Lines[2].Time != time.Minute+20*time.Second+500*time.Millisecond {
		t.Fatalf("expected millisecond timestamp 1:20.500, got %+v", lyr.Lines[2])
	}

	_ = os.Remove(lrcPath)
	txtPath := filepath.Join(dir, "song.txt")
	if err := os.WriteFile(txtPath, []byte("Line one\nLine two\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	unsynced := LoadSidecarLyrics(audioPath)
	if unsynced == nil || unsynced.Synced || len(unsynced.Lines) != 2 {
		t.Fatalf("expected 2 unsynced txt lines, got %+v", unsynced)
	}
}
