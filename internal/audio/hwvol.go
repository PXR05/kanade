package audio

import "fmt"

type HWVolumeState struct {
	Scalar    float64
	DB        float64
	HasDB     bool
	Muted     bool
	Step      uint32
	StepCount uint32
}

func (s HWVolumeState) Label() string {
	if s.Muted {
		return "HW muted"
	}
	pct := int(s.Scalar*100 + 0.5)
	if s.HasDB {
		return fmt.Sprintf("HW %d%% (%.1f dB)", pct, s.DB)
	}
	return fmt.Sprintf("HW %d%%", pct)
}

func GetHardwareVolume(device string) (HWVolumeState, error) {
	return getPlatformHardwareVolume(device)
}

func StepHardwareVolume(device string, up bool) (HWVolumeState, error) {
	return stepPlatformHardwareVolume(device, up)
}

func SetHardwareVolume(device string, scalar float64) (HWVolumeState, error) {
	if scalar < 0 {
		scalar = 0
	}
	if scalar > 1 {
		scalar = 1
	}
	return setPlatformHardwareVolume(device, scalar)
}

func ToggleHardwareMute(device string) (HWVolumeState, error) {
	return togglePlatformHardwareMute(device)
}
