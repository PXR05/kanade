//go:build linux

package hotkey

import (
	"testing"
	"time"

	"kanade/internal/config"
	"kanade/internal/library"
)

type stubController struct {
	song    *library.Song
	playing bool
	pos     time.Duration
	dur     time.Duration
	vol     float64
	shuffle bool
	repeat  config.RepeatMode
}

func (s *stubController) Play()                         { s.playing = true }
func (s *stubController) Pause()                        { s.playing = false }
func (s *stubController) PlayPause()                    { s.playing = !s.playing }
func (s *stubController) Stop()                         { s.playing = false }
func (s *stubController) Next()                         {}
func (s *stubController) Prev()                         {}
func (s *stubController) SeekRelative(d time.Duration)  { s.pos += d }
func (s *stubController) SetPosition(p time.Duration)   { s.pos = p }
func (s *stubController) CurrentSong() *library.Song    { return s.song }
func (s *stubController) IsPlaying() bool               { return s.playing }
func (s *stubController) Position() time.Duration       { return s.pos }
func (s *stubController) Duration() time.Duration       { return s.dur }
func (s *stubController) Volume() float64               { return s.vol }
func (s *stubController) SetVolume(v float64)           { s.vol = v }
func (s *stubController) Shuffle() bool                 { return s.shuffle }
func (s *stubController) SetShuffle(enabled bool)       { s.shuffle = enabled }
func (s *stubController) Repeat() config.RepeatMode     { return s.repeat }
func (s *stubController) SetRepeat(m config.RepeatMode) { s.repeat = m }

func TestMPRISLoopStatusAndMetadata(t *testing.T) {
	cases := []struct {
		mode config.RepeatMode
		loop string
	}{
		{config.RepeatOff, "None"},
		{config.RepeatOne, "Track"},
		{config.RepeatAll, "Playlist"},
	}
	for _, tc := range cases {
		if got := repeatToLoopStatus(tc.mode); got != tc.loop {
			t.Fatalf("repeatToLoopStatus(%q) = %q, want %q", tc.mode, got, tc.loop)
		}
		if got, ok := loopStatusToRepeat(tc.loop); !ok || got != tc.mode {
			t.Fatalf("loopStatusToRepeat(%q) = (%q, %v), want (%q, true)", tc.loop, got, ok, tc.mode)
		}
	}
	if _, ok := loopStatusToRepeat("Invalid"); ok {
		t.Fatal("expected invalid loop status to return false")
	}

	song := &library.Song{
		Title:    "Kanade",
		Artist:   "Sukima Switch",
		Album:    "Natsugumo Noise",
		Genre:    "J-Pop",
		TrackNum: 3,
		DiscNum:  1,
		Path:     "/nonexistent/kanade.flac",
	}
	mp := &mprisPlayer{ctrl: &stubController{song: song, dur: 5 * time.Minute}}
	meta := mp.buildMetadata(song, "/org/mpris/MediaPlayer2/kanade/track/1")
	if meta["xesam:title"].Value().(string) != "Kanade" {
		t.Fatalf("unexpected title metadata: %v", meta["xesam:title"])
	}
	if meta["xesam:trackNumber"].Value().(int32) != 3 {
		t.Fatalf("unexpected trackNumber metadata: %v", meta["xesam:trackNumber"])
	}
	if meta["mpris:length"].Value().(int64) != (5 * time.Minute).Microseconds() {
		t.Fatalf("unexpected length metadata: %v", meta["mpris:length"])
	}
}
