//go:build windows

package audio

import (
	"math"
	"runtime"
	"strings"
)

func cleanWASAPIDeviceName(device string) string {
	dev := strings.TrimSpace(device)
	low := strings.ToLower(dev)
	if low == "" || low == "auto" || low == "wasapi" {
		return ""
	}
	return dev
}

func withWASAPIEndpointVolume(device string, fn func(*iAudioEndpointVolume) error) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	needUninit := coInit()
	if needUninit {
		defer procCoUninitialize.Call()
	}

	enum, err := newDeviceEnumerator()
	if err != nil {
		return err
	}
	defer enum.release()

	dev, err := findWASAPIDevice(enum, cleanWASAPIDeviceName(device))
	if err != nil {
		return err
	}
	defer dev.release()

	epv, err := dev.activateEndpointVolume()
	if err != nil {
		return err
	}
	defer epv.release()

	return fn(epv)
}

func readWASAPIVolumeState(epv *iAudioEndpointVolume) (HWVolumeState, error) {
	scalar, err := epv.getMasterVolumeLevelScalar()
	if err != nil {
		return HWVolumeState{}, err
	}
	st := HWVolumeState{Scalar: float64(scalar)}
	if db, err := epv.getMasterVolumeLevel(); err == nil {
		st.DB = float64(db)
		st.HasDB = true
	}
	if muted, err := epv.getMute(); err == nil {
		st.Muted = muted
	}
	if step, count, err := epv.getVolumeStepInfo(); err == nil {
		st.Step = step
		st.StepCount = count
	}
	return st, nil
}

func getPlatformHardwareVolume(device string) (HWVolumeState, error) {
	var st HWVolumeState
	err := withWASAPIEndpointVolume(device, func(epv *iAudioEndpointVolume) error {
		var rerr error
		st, rerr = readWASAPIVolumeState(epv)
		return rerr
	})
	return st, err
}

func stepPlatformHardwareVolume(device string, up bool) (HWVolumeState, error) {
	var st HWVolumeState
	err := withWASAPIEndpointVolume(device, func(epv *iAudioEndpointVolume) error {
		if up {
			if muted, merr := epv.getMute(); merr == nil && muted {
				_ = epv.setMute(false)
			}
			if err := epv.volumeStepUp(); err != nil {
				return err
			}
		} else {
			if err := epv.volumeStepDown(); err != nil {
				return err
			}
		}
		var rerr error
		st, rerr = readWASAPIVolumeState(epv)
		if rerr != nil {
			return rerr
		}
		if !up && (st.Step == 0 || st.Scalar <= 0.001) && !st.Muted {
			if err := epv.setMute(true); err == nil {
				st.Muted = true
			}
		}
		return nil
	})
	return st, err
}

func setPlatformHardwareVolume(device string, target float64) (HWVolumeState, error) {
	var st HWVolumeState
	err := withWASAPIEndpointVolume(device, func(epv *iAudioEndpointVolume) error {
		if target > 0.001 {
			if muted, merr := epv.getMute(); merr == nil && muted {
				_ = epv.setMute(false)
			}
		}
		cur, count, err := epv.getVolumeStepInfo()
		if err != nil {
			return err
		}
		if count > 1 {
			want := uint32(math.Round(target * float64(count-1)))
			if want >= count {
				want = count - 1
			}
			for cur < want {
				if err := epv.volumeStepUp(); err != nil {
					break
				}
				cur++
			}
			for cur > want {
				if err := epv.volumeStepDown(); err != nil {
					break
				}
				cur--
			}
		}
		if target <= 0.001 {
			_ = epv.setMute(true)
		}
		var rerr error
		st, rerr = readWASAPIVolumeState(epv)
		return rerr
	})
	return st, err
}

func togglePlatformHardwareMute(device string) (HWVolumeState, error) {
	var st HWVolumeState
	err := withWASAPIEndpointVolume(device, func(epv *iAudioEndpointVolume) error {
		muted, err := epv.getMute()
		if err != nil {
			return err
		}
		if err := epv.setMute(!muted); err != nil {
			return err
		}
		var rerr error
		st, rerr = readWASAPIVolumeState(epv)
		return rerr
	})
	return st, err
}
