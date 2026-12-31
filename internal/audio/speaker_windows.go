//go:build windows

package audio

import (
	"runtime"
	"sync"
	"time"
	"unsafe"

	"github.com/gopxl/beep/v2"
	"golang.org/x/sys/windows"
)

var (
	winOutMu    sync.Mutex
	winOutMixer beep.Mixer
)

func outputInit(sampleRate beep.SampleRate, _ int) error {
	winOutMu.Lock()
	winOutMixer = beep.Mixer{}
	winOutMu.Unlock()

	ready := make(chan struct{}, 1)
	go runWASAPISharedLoop(uint32(sampleRate), ready)
	<-ready
	return nil
}

func outputLock() {
	winOutMu.Lock()
}

func outputUnlock() {
	winOutMu.Unlock()
}

func outputClear() {
	winOutMu.Lock()
	winOutMixer.Clear()
	winOutMu.Unlock()
}

func outputPlay(s ...beep.Streamer) {
	winOutMu.Lock()
	winOutMixer.Add(s...)
	winOutMu.Unlock()
}

func runWASAPISharedLoop(sampleRate uint32, ready chan<- struct{}) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	needUninit := coInit()
	if needUninit {
		defer procCoUninitialize.Call()
	}

	signaled := false
	signalReady := func() {
		if !signaled {
			signaled = true
			close(ready)
		}
	}

	var sampleBuf [][2]float64
	for {
		runWASAPISharedSession(sampleRate, &sampleBuf, signalReady)
		signalReady()
		time.Sleep(200 * time.Millisecond)
	}
}

func runWASAPISharedSession(sampleRate uint32, sampleBuf *[][2]float64, onReady func()) {
	enum, err := newDeviceEnumerator()
	if err != nil {
		return
	}
	defer enum.release()

	dev, err := enum.getDefaultAudioEndpoint()
	if err != nil {
		return
	}
	defer dev.release()
	devID := dev.id()

	ac, err := dev.activateAudioClient()
	if err != nil {
		return
	}
	defer ac.release()

	const channels = 2
	const bits = 32
	blockAlign := uint16(channels * (bits / 8))
	wfx := waveFormatExtensible{
		wFormatTag:          waveFormatExtensibleTag,
		nChannels:           channels,
		nSamplesPerSec:      sampleRate,
		nAvgBytesPerSec:     sampleRate * uint32(blockAlign),
		nBlockAlign:         blockAlign,
		wBitsPerSample:      bits,
		cbSize:              22,
		wValidBitsPerSample: bits,
		dwChannelMask:       0x3,
		subFormat:           ksDataFormatSubtypeIEEEFloat,
	}

	if hr := ac.initializeShared(500000, &wfx); hr != 0 {
		return
	}

	eventHandle, err := windows.CreateEvent(nil, 0, 0, nil)
	if err != nil {
		return
	}
	defer windows.CloseHandle(eventHandle)

	if err := ac.setEventHandle(eventHandle); err != nil {
		return
	}

	bufFrames, err := ac.getBufferSize()
	if err != nil || bufFrames == 0 {
		return
	}

	rc, err := ac.getRenderClient()
	if err != nil {
		return
	}
	defer rc.release()

	if err := ac.start(); err != nil {
		return
	}
	defer ac.stop()

	onReady()

	timeouts := 0
	lastCheck := time.Now()
	for {
		waitRes, werr := windows.WaitForSingleObject(eventHandle, 200)
		if werr != nil {
			return
		}
		if waitRes == uint32(windows.WAIT_TIMEOUT) {
			timeouts++
			if id := defaultEndpointID(enum); id != "" && id != devID {
				return
			}
			if timeouts >= 3 {
				return
			}
			continue
		}
		if waitRes != uint32(windows.WAIT_OBJECT_0) {
			return
		}
		timeouts = 0

		padding, err := ac.getCurrentPadding()
		if err != nil {
			return
		}
		if padding < bufFrames {
			frames := int(bufFrames - padding)
			ptr, err := rc.getBuffer(uint32(frames))
			if err != nil {
				return
			}
			if len(*sampleBuf) < frames {
				*sampleBuf = make([][2]float64, frames)
			}
			buf := (*sampleBuf)[:frames]
			winOutMu.Lock()
			n, _ := winOutMixer.Stream(buf)
			winOutMu.Unlock()

			dst := unsafe.Slice((*float32)(unsafe.Pointer(ptr)), frames*channels)
			for i := range n {
				l := buf[i][0]
				if l < -1 {
					l = -1
				} else if l > 1 {
					l = 1
				}
				r := buf[i][1]
				if r < -1 {
					r = -1
				} else if r > 1 {
					r = 1
				}
				dst[i*2] = float32(l)
				dst[i*2+1] = float32(r)
			}
			for i := n * 2; i < frames*2; i++ {
				dst[i] = 0
			}
			if err := rc.releaseBuffer(uint32(frames), 0); err != nil {
				return
			}
		}

		if time.Since(lastCheck) >= 500*time.Millisecond {
			lastCheck = time.Now()
			if id := defaultEndpointID(enum); id != "" && id != devID {
				return
			}
		}
	}
}
