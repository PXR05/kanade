//go:build !windows

package audio

import (
	"github.com/gopxl/beep/v2"
	"github.com/gopxl/beep/v2/speaker"
)

func outputInit(sampleRate beep.SampleRate, bufferSize int) error {
	return speaker.Init(sampleRate, bufferSize)
}

func outputLock() {
	speaker.Lock()
}

func outputUnlock() {
	speaker.Unlock()
}

func outputClear() {
	speaker.Clear()
}

func outputPlay(s ...beep.Streamer) {
	speaker.Play(s...)
}
