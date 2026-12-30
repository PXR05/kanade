package metadata

import (
	"testing"
	"time"
)

func TestParseLRCAndActiveIndex(t *testing.T) {
	raw := `
[ti:Sample]
[ar:Artist]
[00:10.50]Second line
[00:02.00][00:25.00]Chorus
[00:15.250]Third line
`
	l := ParseLRC(raw)
	if !l.Synced {
		t.Fatal("expected synced lyrics")
	}
	if len(l.Lines) != 4 {
		t.Fatalf("expected 4 timestamped lines, got %d", len(l.Lines))
	}
	if l.Lines[0].Text != "Chorus" || l.Lines[0].Time != 2*time.Second {
		t.Fatalf("unexpected first line: %+v", l.Lines[0])
	}
	if l.Lines[1].Text != "Second line" || l.Lines[1].Time != 10500*time.Millisecond {
		t.Fatalf("unexpected second line: %+v", l.Lines[1])
	}
	if l.Lines[3].Text != "Chorus" || l.Lines[3].Time != 25*time.Second {
		t.Fatalf("unexpected fourth line: %+v", l.Lines[3])
	}

	if got := l.ActiveIndex(1 * time.Second); got != -1 {
		t.Fatalf("expected -1 before first lyric, got %d", got)
	}
	if got := l.ActiveIndex(12 * time.Second); got != 1 {
		t.Fatalf("expected index 1 at 12s, got %d", got)
	}
	if got := l.ActiveIndex(30 * time.Second); got != 3 {
		t.Fatalf("expected index 3 at 30s, got %d", got)
	}
}

func TestParsePlainLyrics(t *testing.T) {
	l := ParseLRC("Line one\n\nLine two\n")
	if l.Synced {
		t.Fatal("expected unsynced lyrics")
	}
	if len(l.Lines) != 2 || l.ActiveIndex(time.Second) != -1 {
		t.Fatalf("unexpected plain lyrics: %+v", l)
	}
}
