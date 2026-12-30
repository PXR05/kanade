//go:build darwin

package audio

import (
	"fmt"
	"math"
	"strings"
	"unsafe"
)

const (
	kAudioDevicePropertyVolumeScalar   uint32 = 0x766f6c6d
	kAudioDevicePropertyVolumeDecibels uint32 = 0x766f6c64
	kAudioDevicePropertyMute           uint32 = 0x6d757465
)

func resolveCADeviceID(device string) (uint32, error) {
	if err := initCoreAudio(); err != nil {
		return 0, err
	}
	dev := strings.TrimSpace(device)
	low := strings.ToLower(dev)
	if low == "" || low == "auto" || low == "coreaudio" {
		return caDefaultOutputDevice()
	}
	var partial uint32
	for _, d := range caListOutputDevices() {
		dn := strings.ToLower(d.name)
		if dn == low {
			return d.id, nil
		}
		if partial == 0 && strings.Contains(dn, low) {
			partial = d.id
		}
	}
	if partial != 0 {
		return partial, nil
	}
	return 0, fmt.Errorf("CoreAudio output device %q not found", device)
}

func caGetVolumeScalar(devID uint32) (float32, uint32, bool) {
	for _, elem := range []uint32{0, 1} {
		addr := audioObjectPropertyAddress{
			Selector: kAudioDevicePropertyVolumeScalar,
			Scope:    kAudioObjectPropertyScopeOutput,
			Element:  elem,
		}
		var vol float32
		size := uint32(unsafe.Sizeof(vol))
		if fnAudioObjectGetPropertyData(devID, &addr, 0, nil, &size, unsafe.Pointer(&vol)) == 0 {
			return vol, elem, true
		}
	}
	return 0, 0, false
}

func caSetVolumeScalar(devID uint32, vol float32) error {
	if vol < 0 {
		vol = 0
	}
	if vol > 1 {
		vol = 1
	}
	addr := audioObjectPropertyAddress{
		Selector: kAudioDevicePropertyVolumeScalar,
		Scope:    kAudioObjectPropertyScopeOutput,
		Element:  0,
	}
	if fnAudioObjectSetPropertyData(devID, &addr, 0, nil, uint32(unsafe.Sizeof(vol)), unsafe.Pointer(&vol)) == 0 {
		return nil
	}
	ok := false
	for _, elem := range []uint32{1, 2} {
		addr.Element = elem
		if fnAudioObjectSetPropertyData(devID, &addr, 0, nil, uint32(unsafe.Sizeof(vol)), unsafe.Pointer(&vol)) == 0 {
			ok = true
		}
	}
	if !ok {
		return fmt.Errorf("CoreAudio device does not support hardware volume control")
	}
	return nil
}

func caReadVolumeState(devID uint32) (HWVolumeState, error) {
	vol, elem, ok := caGetVolumeScalar(devID)
	if !ok {
		return HWVolumeState{}, fmt.Errorf("CoreAudio device does not expose hardware volume")
	}
	st := HWVolumeState{Scalar: float64(vol)}

	dbAddr := audioObjectPropertyAddress{
		Selector: kAudioDevicePropertyVolumeDecibels,
		Scope:    kAudioObjectPropertyScopeOutput,
		Element:  elem,
	}
	var db float32
	dbSize := uint32(unsafe.Sizeof(db))
	if fnAudioObjectGetPropertyData(devID, &dbAddr, 0, nil, &dbSize, unsafe.Pointer(&db)) == 0 {
		st.DB = float64(db)
		st.HasDB = true
	}

	muteAddr := audioObjectPropertyAddress{
		Selector: kAudioDevicePropertyMute,
		Scope:    kAudioObjectPropertyScopeOutput,
		Element:  elem,
	}
	var muted uint32
	mSize := uint32(unsafe.Sizeof(muted))
	if fnAudioObjectGetPropertyData(devID, &muteAddr, 0, nil, &mSize, unsafe.Pointer(&muted)) == 0 {
		st.Muted = muted != 0
	}
	return st, nil
}

func getPlatformHardwareVolume(device string) (HWVolumeState, error) {
	devID, err := resolveCADeviceID(device)
	if err != nil {
		return HWVolumeState{}, err
	}
	return caReadVolumeState(devID)
}

func caSetMute(devID uint32, muted bool) bool {
	var val uint32
	if muted {
		val = 1
	}
	set := false
	for _, elem := range []uint32{0, 1, 2} {
		addr := audioObjectPropertyAddress{
			Selector: kAudioDevicePropertyMute,
			Scope:    kAudioObjectPropertyScopeOutput,
			Element:  elem,
		}
		if fnAudioObjectSetPropertyData(devID, &addr, 0, nil, uint32(unsafe.Sizeof(val)), unsafe.Pointer(&val)) == 0 {
			set = true
			if elem == 0 {
				break
			}
		}
	}
	return set
}

func stepPlatformHardwareVolume(device string, up bool) (HWVolumeState, error) {
	devID, err := resolveCADeviceID(device)
	if err != nil {
		return HWVolumeState{}, err
	}
	cur, _, ok := caGetVolumeScalar(devID)
	if !ok {
		return HWVolumeState{}, fmt.Errorf("CoreAudio device does not expose hardware volume")
	}
	if up {
		caSetMute(devID, false)
	}
	step := float32(0.01)
	next := cur + step
	if !up {
		next = cur - step
	}
	next = float32(math.Round(float64(next)*100) / 100)
	if err := caSetVolumeScalar(devID, next); err != nil {
		return HWVolumeState{}, err
	}
	if !up && next <= 0.001 {
		caSetMute(devID, true)
	}
	return caReadVolumeState(devID)
}

func setPlatformHardwareVolume(device string, scalar float64) (HWVolumeState, error) {
	devID, err := resolveCADeviceID(device)
	if err != nil {
		return HWVolumeState{}, err
	}
	if scalar > 0.001 {
		caSetMute(devID, false)
	}
	if err := caSetVolumeScalar(devID, float32(scalar)); err != nil {
		return HWVolumeState{}, err
	}
	if scalar <= 0.001 {
		caSetMute(devID, true)
	}
	return caReadVolumeState(devID)
}

func togglePlatformHardwareMute(device string) (HWVolumeState, error) {
	devID, err := resolveCADeviceID(device)
	if err != nil {
		return HWVolumeState{}, err
	}
	st, err := caReadVolumeState(devID)
	if err != nil {
		return HWVolumeState{}, err
	}
	if !caSetMute(devID, !st.Muted) {
		return HWVolumeState{}, fmt.Errorf("CoreAudio device does not support hardware mute")
	}
	return caReadVolumeState(devID)
}
