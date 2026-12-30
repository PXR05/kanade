//go:build !linux && !windows && !darwin

package audio

import "errors"

func getPlatformHardwareVolume(string) (HWVolumeState, error) {
	return HWVolumeState{}, errors.New("hardware volume control unsupported on this platform")
}

func stepPlatformHardwareVolume(string, bool) (HWVolumeState, error) {
	return HWVolumeState{}, errors.New("hardware volume control unsupported on this platform")
}

func setPlatformHardwareVolume(string, float64) (HWVolumeState, error) {
	return HWVolumeState{}, errors.New("hardware volume control unsupported on this platform")
}

func togglePlatformHardwareMute(string) (HWVolumeState, error) {
	return HWVolumeState{}, errors.New("hardware volume control unsupported on this platform")
}
