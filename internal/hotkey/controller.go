package hotkey

import (
	"time"

	"kanade/internal/config"
	"kanade/internal/library"
)

type Controller interface {
	Play()
	Pause()
	PlayPause()
	Stop()
	Next()
	Prev()
	SeekRelative(delta time.Duration)
	SetPosition(pos time.Duration)
	CurrentSong() *library.Song
	IsPlaying() bool
	Position() time.Duration
	Duration() time.Duration
	Volume() float64
	SetVolume(v float64)
	Shuffle() bool
	SetShuffle(enabled bool)
	Repeat() config.RepeatMode
	SetRepeat(mode config.RepeatMode)
}
