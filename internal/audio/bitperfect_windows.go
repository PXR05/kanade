//go:build windows

package audio

import (
	"context"
	"errors"
	"fmt"
	"math"
	"runtime"
	"strings"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

func resolvePlatformBitPerfectSink(device string) (bitPerfectSink, bool) {
	dev := strings.TrimSpace(device)
	low := strings.ToLower(dev)
	if low == "" || low == "auto" || low == "wasapi" {
		return bitPerfectSink{Kind: "wasapi", Label: "wasapi exclusive"}, true
	}
	return bitPerfectSink{Kind: "wasapi", Device: dev, Label: "wasapi (" + dev + ")"}, true
}

func listPlatformOutputDevices() []string {
	out := []string{"auto", "wasapi"}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	needUninit := coInit()
	if needUninit {
		defer procCoUninitialize.Call()
	}

	enum, err := newDeviceEnumerator()
	if err != nil {
		return out
	}
	defer enum.release()

	col, err := enum.enumAudioEndpoints()
	if err != nil {
		return out
	}
	defer col.release()

	count, err := col.getCount()
	if err != nil {
		return out
	}
	seen := map[string]bool{}
	for i := uint32(0); i < count; i++ {
		dev, err := col.item(i)
		if err != nil || dev == nil {
			continue
		}
		name := strings.TrimSpace(dev.friendlyName())
		dev.release()
		if name != "" && !seen[name] {
			seen[name] = true
			out = append(out, name)
		}
	}
	return out
}

func channelMaskFor(channels int) uint32 {
	switch channels {
	case 1:
		return 0x4
	case 2:
		return 0x1 | 0x2
	case 6:
		return 0x1 | 0x2 | 0x4 | 0x8 | 0x10 | 0x20
	case 8:
		return 0x1 | 0x2 | 0x4 | 0x8 | 0x10 | 0x20 | 0x200 | 0x400
	default:
		return 0
	}
}

func buildWaveFormat(sampleRate, channels int, spec pcmSpec) waveFormatExtensible {
	validBits := spec.ValidBits
	if validBits <= 0 {
		validBits = spec.Bits
	}
	blockAlign := uint16(channels * spec.BytesPerSample)
	return waveFormatExtensible{
		wFormatTag:          waveFormatExtensibleTag,
		nChannels:           uint16(channels),
		nSamplesPerSec:      uint32(sampleRate),
		nAvgBytesPerSec:     uint32(sampleRate) * uint32(blockAlign),
		nBlockAlign:         blockAlign,
		wBitsPerSample:      uint16(spec.BytesPerSample * 8),
		cbSize:              22,
		wValidBitsPerSample: uint16(validBits),
		dwChannelMask:       channelMaskFor(channels),
		subFormat:           ksDataFormatSubtypePCM,
	}
}

func negotiateWASAPISpec(ac *iAudioClient, sampleRate, channels int, requested pcmSpec) (pcmSpec, waveFormatExtensible, error) {

	var candidates []pcmSpec
	candidates = append(candidates, requested)
	if requested.Bits == 24 {
		candidates = append(candidates, pcmSpec{
			FFmpegFormat:   "s32le",
			FFmpegCodec:    "pcm_s32le",
			BytesPerSample: 4,
			Bits:           32,
			ValidBits:      24,
		})
	}
	if requested.Bits != 32 {
		candidates = append(candidates, selectPCMSpec(32))
	}
	if requested.Bits != 16 {
		candidates = append(candidates, selectPCMSpec(16))
	}

	for _, c := range candidates {
		wfx := buildWaveFormat(sampleRate, channels, c)
		if ac.isFormatSupportedExclusive(&wfx) {
			return c, wfx, nil
		}
	}
	return pcmSpec{}, waveFormatExtensible{}, fmt.Errorf("WASAPI exclusive device rejected %d Hz %dch PCM", sampleRate, channels)
}

func findWASAPIDevice(enum *immDeviceEnumerator, name string) (*immDevice, error) {
	if name == "" {
		return enum.getDefaultAudioEndpoint()
	}
	col, err := enum.enumAudioEndpoints()
	if err != nil {
		return nil, err
	}
	defer col.release()

	count, err := col.getCount()
	if err != nil {
		return nil, err
	}
	low := strings.ToLower(name)
	var partial *immDevice
	for i := uint32(0); i < count; i++ {
		dev, err := col.item(i)
		if err != nil || dev == nil {
			continue
		}
		fn := strings.ToLower(strings.TrimSpace(dev.friendlyName()))
		if fn == low {
			if partial != nil {
				partial.release()
			}
			return dev, nil
		}
		if partial == nil && strings.Contains(fn, low) {
			partial = dev
			continue
		}
		dev.release()
	}
	if partial != nil {
		return partial, nil
	}
	return nil, fmt.Errorf("WASAPI output device %q not found", name)
}

type wasapiOutput struct {
	spec    pcmSpec
	writeCh chan []byte
	drainCh chan chan error
	stopCh  chan struct{}
	doneCh  chan struct{}
	mu      sync.Mutex
	closed  bool
	lastErr error
}

func (o *wasapiOutput) setErr(err error) {
	if err == nil {
		return
	}
	o.mu.Lock()
	if o.lastErr == nil {
		o.lastErr = err
	}
	o.mu.Unlock()
}

func (o *wasapiOutput) err() error {
	o.mu.Lock()
	err := o.lastErr
	o.mu.Unlock()
	if err != nil {
		return err
	}
	return errors.New("wasapi output stopped")
}

func openBitPerfectOutput(ctx context.Context, sink bitPerfectSink, sampleRate, channels int, requested pcmSpec) (bitPerfectOutput, error) {
	type initRes struct {
		spec pcmSpec
		err  error
	}
	ready := make(chan initRes, 1)
	out := &wasapiOutput{
		writeCh: make(chan []byte, 8),
		drainCh: make(chan chan error, 1),
		stopCh:  make(chan struct{}),
		doneCh:  make(chan struct{}),
	}

	go func() {
		defer close(out.doneCh)
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()

		needUninit := coInit()
		if needUninit {
			defer procCoUninitialize.Call()
		}

		enum, err := newDeviceEnumerator()
		if err != nil {
			ready <- initRes{err: err}
			return
		}
		defer enum.release()

		dev, err := findWASAPIDevice(enum, sink.Device)
		if err != nil {
			ready <- initRes{err: err}
			return
		}
		defer dev.release()
		devID := dev.id()

		ac, err := dev.activateAudioClient()
		if err != nil {
			ready <- initRes{err: err}
			return
		}

		activeSpec, wfx, err := negotiateWASAPISpec(ac, sampleRate, channels, requested)
		if err != nil {
			ac.release()
			ready <- initRes{err: err}
			return
		}

		defPeriod, _, err := ac.getDevicePeriod()
		if err != nil {
			ac.release()
			ready <- initRes{err: err}
			return
		}

		hr := ac.initializeExclusive(defPeriod, &wfx)
		if hr == audclntErrBufferSizeNotAligned {

			frames, berr := ac.getBufferSize()
			ac.release()
			if berr != nil {
				ready <- initRes{err: berr}
				return
			}
			aligned := int64(math.Round(float64(reftimesPerSec) * float64(frames) / float64(sampleRate)))
			ac, err = dev.activateAudioClient()
			if err != nil {
				ready <- initRes{err: err}
				return
			}
			hr = ac.initializeExclusive(aligned, &wfx)
		}
		if hr != 0 {
			ac.release()
			ready <- initRes{err: fmt.Errorf("WASAPI exclusive Initialize failed: 0x%08x", hr)}
			return
		}
		defer ac.release()

		eventHandle, err := windows.CreateEvent(nil, 0, 0, nil)
		if err != nil {
			ready <- initRes{err: fmt.Errorf("CreateEvent failed: %w", err)}
			return
		}
		defer windows.CloseHandle(eventHandle)

		if err := ac.setEventHandle(eventHandle); err != nil {
			ready <- initRes{err: err}
			return
		}

		bufFrames, err := ac.getBufferSize()
		if err != nil {
			ready <- initRes{err: err}
			return
		}

		rc, err := ac.getRenderClient()
		if err != nil {
			ready <- initRes{err: err}
			return
		}
		defer rc.release()

		frameBytes := channels * activeSpec.BytesPerSample
		periodBytes := int(bufFrames) * frameBytes

		if ptr, err := rc.getBuffer(bufFrames); err == nil {
			dst := unsafe.Slice(ptr, periodBytes)
			clear(dst)
			_ = rc.releaseBuffer(bufFrames, 0)
		}

		if err := ac.start(); err != nil {
			ready <- initRes{err: err}
			return
		}
		defer ac.stop()

		ready <- initRes{spec: activeSpec}

		var pending []byte
		lastDevCheck := time.Now()
		writePeriod := func(data []byte) error {
			timeouts := 0
			for {
				waitRes, werr := windows.WaitForSingleObject(eventHandle, 200)
				if werr != nil {
					return werr
				}
				select {
				case <-out.stopCh:
					return errors.New("closed")
				case <-ctx.Done():
					return ctx.Err()
				default:
				}
				if waitRes == uint32(windows.WAIT_OBJECT_0) {
					break
				}
				if waitRes == uint32(windows.WAIT_TIMEOUT) {
					timeouts++
					if sink.Device == "" {
						if id := defaultEndpointID(enum); id != "" && id != devID {
							return errors.New("default audio device changed")
						}
					}
					if timeouts >= 5 {
						return errors.New("WASAPI device disconnected")
					}
					continue
				}
				return fmt.Errorf("WASAPI wait failed: %d", waitRes)
			}
			if sink.Device == "" && time.Since(lastDevCheck) >= 500*time.Millisecond {
				lastDevCheck = time.Now()
				if id := defaultEndpointID(enum); id != "" && id != devID {
					return errors.New("default audio device changed")
				}
			}
			ptr, err := rc.getBuffer(bufFrames)
			if err != nil {
				return err
			}
			dst := unsafe.Slice(ptr, periodBytes)
			n := copy(dst, data)
			if n < periodBytes {
				clear(dst[n:])
			}
			return rc.releaseBuffer(bufFrames, 0)
		}

		for {
			select {
			case <-out.stopCh:
				return
			case <-ctx.Done():
				return
			case chunk := <-out.writeCh:
				pending = append(pending, chunk...)
				for len(pending) >= periodBytes {
					if err := writePeriod(pending[:periodBytes]); err != nil {
						out.setErr(err)
						return
					}
					pending = pending[periodBytes:]
				}
			case ack := <-out.drainCh:
				var drainErr error
				if len(pending) > 0 {
					drainErr = writePeriod(pending)
					pending = nil
				}
				if drainErr == nil {
					_, _ = windows.WaitForSingleObject(eventHandle, 250)
				} else {
					out.setErr(drainErr)
				}
				ack <- drainErr
				return
			}
		}
	}()

	res := <-ready
	if res.err != nil {
		<-out.doneCh
		return nil, res.err
	}
	out.spec = res.spec
	return out, nil
}

func (o *wasapiOutput) Spec() pcmSpec { return o.spec }

func (o *wasapiOutput) Write(pcm []byte) error {
	if len(pcm) == 0 {
		return nil
	}
	cp := make([]byte, len(pcm))
	copy(cp, pcm)
	select {
	case o.writeCh <- cp:
		return nil
	case <-o.stopCh:
		return errors.New("wasapi output closed")
	case <-o.doneCh:
		return o.err()
	}
}

func (o *wasapiOutput) Drain() error {
	ack := make(chan error, 1)
	select {
	case o.drainCh <- ack:
	case <-o.stopCh:
		return nil
	case <-o.doneCh:
		return nil
	}
	select {
	case err := <-ack:
		return err
	case <-o.stopCh:
		return nil
	case <-o.doneCh:
		return nil
	}
}

func (o *wasapiOutput) Close() error {
	o.mu.Lock()
	if !o.closed {
		o.closed = true
		close(o.stopCh)
	}
	o.mu.Unlock()
	<-o.doneCh
	return nil
}
