//go:build windows

package audio

import (
	"fmt"
	"runtime"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	modOle32             = windows.NewLazySystemDLL("ole32.dll")
	procCoInitializeEx   = modOle32.NewProc("CoInitializeEx")
	procCoUninitialize   = modOle32.NewProc("CoUninitialize")
	procCoCreateInstance = modOle32.NewProc("CoCreateInstance")
	procPropVariantClear = modOle32.NewProc("PropVariantClear")
	procCoTaskMemFree    = modOle32.NewProc("CoTaskMemFree")
)

var (
	clsidMMDeviceEnumerator      = windows.GUID{Data1: 0xbcde0395, Data2: 0xe52f, Data3: 0x467c, Data4: [8]byte{0x8e, 0x3d, 0xc4, 0x57, 0x92, 0x91, 0x69, 0x2e}}
	iidIMMDeviceEnumerator       = windows.GUID{Data1: 0xa95664d2, Data2: 0x9614, Data3: 0x4f35, Data4: [8]byte{0xa7, 0x46, 0xde, 0x8d, 0xb6, 0x36, 0x17, 0xe6}}
	iidIAudioClient              = windows.GUID{Data1: 0x1cb9ad4c, Data2: 0xdbfa, Data3: 0x4c32, Data4: [8]byte{0xb1, 0x78, 0xc2, 0xf5, 0x68, 0xa7, 0x03, 0xb2}}
	iidIAudioRenderClient        = windows.GUID{Data1: 0xf294acfc, Data2: 0x3146, Data3: 0x4483, Data4: [8]byte{0xa7, 0xbf, 0xad, 0xdc, 0xa7, 0xc2, 0x60, 0xe2}}
	iidIAudioEndpointVolume      = windows.GUID{Data1: 0x5cdf2c82, Data2: 0x841e, Data3: 0x4546, Data4: [8]byte{0x97, 0x22, 0x0c, 0xf7, 0x40, 0x78, 0x22, 0x9a}}
	ksDataFormatSubtypePCM       = windows.GUID{Data1: 0x00000001, Data2: 0x0000, Data3: 0x0010, Data4: [8]byte{0x80, 0x00, 0x00, 0xaa, 0x00, 0x38, 0x9b, 0x71}}
	ksDataFormatSubtypeIEEEFloat = windows.GUID{Data1: 0x00000003, Data2: 0x0000, Data3: 0x0010, Data4: [8]byte{0x80, 0x00, 0x00, 0xaa, 0x00, 0x38, 0x9b, 0x71}}
)

type propertyKey struct {
	fmtid windows.GUID
	pid   uint32
}

var pkeyDeviceFriendlyName = propertyKey{
	fmtid: windows.GUID{Data1: 0xa45c254e, Data2: 0xdf1c, Data3: 0x4efd, Data4: [8]byte{0x80, 0x20, 0x67, 0xd1, 0x46, 0xa8, 0x50, 0xe0}},
	pid:   14,
}

const (
	coinitMultithreaded              = 0x0
	clsctxAll                        = 0x1 | 0x2 | 0x4 | 0x10
	eRender                          = 0
	eConsole                         = 0
	deviceStateActive                = 0x1
	stgmRead                         = 0x0
	vtLPWSTR                         = 31
	waveFormatExtensibleTag          = 0xfffe
	audclntShareModeShared           = 0
	audclntShareModeExclusive        = 1
	audclntStreamFlagsEventCallback  = 0x00040000
	audclntStreamFlagsNoPersist      = 0x00080000
	audclntStreamFlagsAutoConvertPCM = 0x80000000
	audclntStreamFlagsSrcDefaultQual = 0x08000000
	audclntErrBufferSizeNotAligned   = 0x88890019
	rpcEChangedMode                  = 0x80010106
	reftimesPerSec                   = 10000000
)

type waveFormatExtensible struct {
	wFormatTag          uint16
	nChannels           uint16
	nSamplesPerSec      uint32
	nAvgBytesPerSec     uint32
	nBlockAlign         uint16
	wBitsPerSample      uint16
	cbSize              uint16
	wValidBitsPerSample uint16
	dwChannelMask       uint32
	subFormat           windows.GUID
}

type propVariant struct {
	vt         uint16
	wReserved1 uint16
	wReserved2 uint16
	wReserved3 uint16
	val        unsafe.Pointer
	pad        uintptr
}

type immDeviceEnumerator struct{ vtbl *immDeviceEnumeratorVtbl }
type immDeviceEnumeratorVtbl struct {
	QueryInterface                         uintptr
	AddRef                                 uintptr
	Release                                uintptr
	EnumAudioEndpoints                     uintptr
	GetDefaultAudioEndpoint                uintptr
	GetDevice                              uintptr
	RegisterEndpointNotificationCallback   uintptr
	UnregisterEndpointNotificationCallback uintptr
}

type immDeviceCollection struct{ vtbl *immDeviceCollectionVtbl }
type immDeviceCollectionVtbl struct {
	QueryInterface uintptr
	AddRef         uintptr
	Release        uintptr
	GetCount       uintptr
	Item           uintptr
}

type immDevice struct{ vtbl *immDeviceVtbl }
type immDeviceVtbl struct {
	QueryInterface    uintptr
	AddRef            uintptr
	Release           uintptr
	Activate          uintptr
	OpenPropertyStore uintptr
	GetId             uintptr
	GetState          uintptr
}

type iPropertyStore struct{ vtbl *iPropertyStoreVtbl }
type iPropertyStoreVtbl struct {
	QueryInterface uintptr
	AddRef         uintptr
	Release        uintptr
	GetCount       uintptr
	GetAt          uintptr
	GetValue       uintptr
	SetValue       uintptr
	Commit         uintptr
}

type iAudioClient struct{ vtbl *iAudioClientVtbl }
type iAudioClientVtbl struct {
	QueryInterface    uintptr
	AddRef            uintptr
	Release           uintptr
	Initialize        uintptr
	GetBufferSize     uintptr
	GetStreamLatency  uintptr
	GetCurrentPadding uintptr
	IsFormatSupported uintptr
	GetMixFormat      uintptr
	GetDevicePeriod   uintptr
	Start             uintptr
	Stop              uintptr
	Reset             uintptr
	SetEventHandle    uintptr
	GetService        uintptr
}

type iAudioRenderClient struct{ vtbl *iAudioRenderClientVtbl }
type iAudioRenderClientVtbl struct {
	QueryInterface uintptr
	AddRef         uintptr
	Release        uintptr
	GetBuffer      uintptr
	ReleaseBuffer  uintptr
}

type iAudioEndpointVolume struct{ vtbl *iAudioEndpointVolumeVtbl }
type iAudioEndpointVolumeVtbl struct {
	QueryInterface                uintptr
	AddRef                        uintptr
	Release                       uintptr
	RegisterControlChangeNotify   uintptr
	UnregisterControlChangeNotify uintptr
	GetChannelCount               uintptr
	SetMasterVolumeLevel          uintptr
	SetMasterVolumeLevelScalar    uintptr
	GetMasterVolumeLevel          uintptr
	GetMasterVolumeLevelScalar    uintptr
	SetChannelVolumeLevel         uintptr
	SetChannelVolumeLevelScalar   uintptr
	GetChannelVolumeLevel         uintptr
	GetChannelVolumeLevelScalar   uintptr
	SetMute                       uintptr
	GetMute                       uintptr
	GetVolumeStepInfo             uintptr
	VolumeStepUp                  uintptr
	VolumeStepDown                uintptr
	QueryHardwareSupport          uintptr
	GetVolumeRange                uintptr
}

func (e *immDeviceEnumerator) release() {
	_, _, _ = syscall.SyscallN(e.vtbl.Release, uintptr(unsafe.Pointer(e)))
}

func (e *immDeviceEnumerator) getDefaultAudioEndpoint() (*immDevice, error) {
	var dev *immDevice
	hr, _, _ := syscall.SyscallN(e.vtbl.GetDefaultAudioEndpoint, uintptr(unsafe.Pointer(e)), eRender, eConsole, uintptr(unsafe.Pointer(&dev)))
	if uint32(hr) != 0 {
		return nil, fmt.Errorf("WASAPI GetDefaultAudioEndpoint failed: 0x%08x", uint32(hr))
	}
	return dev, nil
}

func (e *immDeviceEnumerator) enumAudioEndpoints() (*immDeviceCollection, error) {
	var col *immDeviceCollection
	hr, _, _ := syscall.SyscallN(e.vtbl.EnumAudioEndpoints, uintptr(unsafe.Pointer(e)), eRender, deviceStateActive, uintptr(unsafe.Pointer(&col)))
	if uint32(hr) != 0 {
		return nil, fmt.Errorf("WASAPI EnumAudioEndpoints failed: 0x%08x", uint32(hr))
	}
	return col, nil
}

func (c *immDeviceCollection) release() {
	_, _, _ = syscall.SyscallN(c.vtbl.Release, uintptr(unsafe.Pointer(c)))
}

func (c *immDeviceCollection) getCount() (uint32, error) {
	var n uint32
	hr, _, _ := syscall.SyscallN(c.vtbl.GetCount, uintptr(unsafe.Pointer(c)), uintptr(unsafe.Pointer(&n)))
	if uint32(hr) != 0 {
		return 0, fmt.Errorf("IMMDeviceCollection::GetCount failed: 0x%08x", uint32(hr))
	}
	return n, nil
}

func (c *immDeviceCollection) item(idx uint32) (*immDevice, error) {
	var dev *immDevice
	hr, _, _ := syscall.SyscallN(c.vtbl.Item, uintptr(unsafe.Pointer(c)), uintptr(idx), uintptr(unsafe.Pointer(&dev)))
	if uint32(hr) != 0 {
		return nil, fmt.Errorf("IMMDeviceCollection::Item failed: 0x%08x", uint32(hr))
	}
	return dev, nil
}

func (d *immDevice) release() {
	_, _, _ = syscall.SyscallN(d.vtbl.Release, uintptr(unsafe.Pointer(d)))
}

func (d *immDevice) activateAudioClient() (*iAudioClient, error) {
	var ac *iAudioClient
	hr, _, _ := syscall.SyscallN(d.vtbl.Activate,
		uintptr(unsafe.Pointer(d)),
		uintptr(unsafe.Pointer(&iidIAudioClient)),
		clsctxAll,
		0,
		uintptr(unsafe.Pointer(&ac)),
	)
	if uint32(hr) != 0 {
		return nil, fmt.Errorf("IMMDevice::Activate(IAudioClient) failed: 0x%08x", uint32(hr))
	}
	return ac, nil
}

func (d *immDevice) activateEndpointVolume() (*iAudioEndpointVolume, error) {
	var epv *iAudioEndpointVolume
	hr, _, _ := syscall.SyscallN(d.vtbl.Activate,
		uintptr(unsafe.Pointer(d)),
		uintptr(unsafe.Pointer(&iidIAudioEndpointVolume)),
		clsctxAll,
		0,
		uintptr(unsafe.Pointer(&epv)),
	)
	if uint32(hr) != 0 {
		return nil, fmt.Errorf("IMMDevice::Activate(IAudioEndpointVolume) failed: 0x%08x", uint32(hr))
	}
	return epv, nil
}

func (d *immDevice) id() string {
	var ptr *uint16
	hr, _, _ := syscall.SyscallN(d.vtbl.GetId, uintptr(unsafe.Pointer(d)), uintptr(unsafe.Pointer(&ptr)))
	if uint32(hr) != 0 || ptr == nil {
		return ""
	}
	defer func() {
		_, _, _ = procCoTaskMemFree.Call(uintptr(unsafe.Pointer(ptr)))
	}()
	return windows.UTF16PtrToString(ptr)
}

func defaultEndpointID(enum *immDeviceEnumerator) string {
	dev, err := enum.getDefaultAudioEndpoint()
	if err != nil || dev == nil {
		return ""
	}
	defer dev.release()
	return dev.id()
}

func (d *immDevice) friendlyName() string {
	var ps *iPropertyStore
	hr, _, _ := syscall.SyscallN(d.vtbl.OpenPropertyStore, uintptr(unsafe.Pointer(d)), stgmRead, uintptr(unsafe.Pointer(&ps)))
	if uint32(hr) != 0 || ps == nil {
		return ""
	}
	defer func() {
		_, _, _ = syscall.SyscallN(ps.vtbl.Release, uintptr(unsafe.Pointer(ps)))
	}()

	var pv propVariant
	hr, _, _ = syscall.SyscallN(ps.vtbl.GetValue, uintptr(unsafe.Pointer(ps)), uintptr(unsafe.Pointer(&pkeyDeviceFriendlyName)), uintptr(unsafe.Pointer(&pv)))
	if uint32(hr) != 0 {
		return ""
	}
	defer func() {
		_, _, _ = procPropVariantClear.Call(uintptr(unsafe.Pointer(&pv)))
	}()
	if pv.vt != vtLPWSTR || pv.val == nil {
		return ""
	}
	return windows.UTF16PtrToString((*uint16)(pv.val))
}

func (ac *iAudioClient) release() {
	_, _, _ = syscall.SyscallN(ac.vtbl.Release, uintptr(unsafe.Pointer(ac)))
}

func (ac *iAudioClient) isFormatSupportedExclusive(wfx *waveFormatExtensible) bool {
	hr, _, _ := syscall.SyscallN(ac.vtbl.IsFormatSupported,
		uintptr(unsafe.Pointer(ac)),
		audclntShareModeExclusive,
		uintptr(unsafe.Pointer(wfx)),
		0,
	)
	runtime.KeepAlive(wfx)
	return uint32(hr) == 0
}

func (ac *iAudioClient) getDevicePeriod() (defaultPeriod, minPeriod int64, err error) {
	hr, _, _ := syscall.SyscallN(ac.vtbl.GetDevicePeriod,
		uintptr(unsafe.Pointer(ac)),
		uintptr(unsafe.Pointer(&defaultPeriod)),
		uintptr(unsafe.Pointer(&minPeriod)),
	)
	if uint32(hr) != 0 {
		return 0, 0, fmt.Errorf("IAudioClient::GetDevicePeriod failed: 0x%08x", uint32(hr))
	}
	return defaultPeriod, minPeriod, nil
}

func (ac *iAudioClient) initializeExclusive(hnsDuration int64, wfx *waveFormatExtensible) uint32 {
	var hr uintptr
	if unsafe.Sizeof(uintptr(0)) == 8 {
		hr, _, _ = syscall.SyscallN(ac.vtbl.Initialize,
			uintptr(unsafe.Pointer(ac)),
			audclntShareModeExclusive,
			audclntStreamFlagsEventCallback,
			uintptr(hnsDuration),
			uintptr(hnsDuration),
			uintptr(unsafe.Pointer(wfx)),
			0,
		)
	} else {
		hr, _, _ = syscall.SyscallN(ac.vtbl.Initialize,
			uintptr(unsafe.Pointer(ac)),
			audclntShareModeExclusive,
			audclntStreamFlagsEventCallback,
			uintptr(hnsDuration),
			uintptr(hnsDuration>>32),
			uintptr(hnsDuration),
			uintptr(hnsDuration>>32),
			uintptr(unsafe.Pointer(wfx)),
			0,
		)
	}
	runtime.KeepAlive(wfx)
	return uint32(hr)
}

func (ac *iAudioClient) initializeShared(hnsDuration int64, wfx *waveFormatExtensible) uint32 {
	flags := uintptr(audclntStreamFlagsEventCallback | audclntStreamFlagsNoPersist | audclntStreamFlagsAutoConvertPCM | audclntStreamFlagsSrcDefaultQual)
	var hr uintptr
	if unsafe.Sizeof(uintptr(0)) == 8 {
		hr, _, _ = syscall.SyscallN(ac.vtbl.Initialize,
			uintptr(unsafe.Pointer(ac)),
			audclntShareModeShared,
			flags,
			uintptr(hnsDuration),
			0,
			uintptr(unsafe.Pointer(wfx)),
			0,
		)
	} else {
		hr, _, _ = syscall.SyscallN(ac.vtbl.Initialize,
			uintptr(unsafe.Pointer(ac)),
			audclntShareModeShared,
			flags,
			uintptr(hnsDuration),
			uintptr(hnsDuration>>32),
			0,
			0,
			uintptr(unsafe.Pointer(wfx)),
			0,
		)
	}
	runtime.KeepAlive(wfx)
	return uint32(hr)
}

func (ac *iAudioClient) getCurrentPadding() (uint32, error) {
	var frames uint32
	hr, _, _ := syscall.SyscallN(ac.vtbl.GetCurrentPadding, uintptr(unsafe.Pointer(ac)), uintptr(unsafe.Pointer(&frames)))
	if uint32(hr) != 0 {
		return 0, fmt.Errorf("IAudioClient::GetCurrentPadding failed: 0x%08x", uint32(hr))
	}
	return frames, nil
}

func (ac *iAudioClient) getBufferSize() (uint32, error) {
	var frames uint32
	hr, _, _ := syscall.SyscallN(ac.vtbl.GetBufferSize, uintptr(unsafe.Pointer(ac)), uintptr(unsafe.Pointer(&frames)))
	if uint32(hr) != 0 {
		return 0, fmt.Errorf("IAudioClient::GetBufferSize failed: 0x%08x", uint32(hr))
	}
	return frames, nil
}

func (ac *iAudioClient) setEventHandle(h windows.Handle) error {
	hr, _, _ := syscall.SyscallN(ac.vtbl.SetEventHandle, uintptr(unsafe.Pointer(ac)), uintptr(h))
	if uint32(hr) != 0 {
		return fmt.Errorf("IAudioClient::SetEventHandle failed: 0x%08x", uint32(hr))
	}
	return nil
}

func (ac *iAudioClient) getRenderClient() (*iAudioRenderClient, error) {
	var rc *iAudioRenderClient
	hr, _, _ := syscall.SyscallN(ac.vtbl.GetService, uintptr(unsafe.Pointer(ac)), uintptr(unsafe.Pointer(&iidIAudioRenderClient)), uintptr(unsafe.Pointer(&rc)))
	if uint32(hr) != 0 {
		return nil, fmt.Errorf("IAudioClient::GetService(IAudioRenderClient) failed: 0x%08x", uint32(hr))
	}
	return rc, nil
}

func (ac *iAudioClient) start() error {
	hr, _, _ := syscall.SyscallN(ac.vtbl.Start, uintptr(unsafe.Pointer(ac)))
	if uint32(hr) != 0 {
		return fmt.Errorf("IAudioClient::Start failed: 0x%08x", uint32(hr))
	}
	return nil
}

func (ac *iAudioClient) stop() {
	_, _, _ = syscall.SyscallN(ac.vtbl.Stop, uintptr(unsafe.Pointer(ac)))
}

func (rc *iAudioRenderClient) release() {
	_, _, _ = syscall.SyscallN(rc.vtbl.Release, uintptr(unsafe.Pointer(rc)))
}

func (rc *iAudioRenderClient) getBuffer(frames uint32) (*byte, error) {
	var ptr *byte
	hr, _, _ := syscall.SyscallN(rc.vtbl.GetBuffer, uintptr(unsafe.Pointer(rc)), uintptr(frames), uintptr(unsafe.Pointer(&ptr)))
	if uint32(hr) != 0 {
		return nil, fmt.Errorf("IAudioRenderClient::GetBuffer failed: 0x%08x", uint32(hr))
	}
	return ptr, nil
}

func (rc *iAudioRenderClient) releaseBuffer(frames uint32, flags uint32) error {
	hr, _, _ := syscall.SyscallN(rc.vtbl.ReleaseBuffer, uintptr(unsafe.Pointer(rc)), uintptr(frames), uintptr(flags))
	if uint32(hr) != 0 {
		return fmt.Errorf("IAudioRenderClient::ReleaseBuffer failed: 0x%08x", uint32(hr))
	}
	return nil
}

func (v *iAudioEndpointVolume) release() {
	_, _, _ = syscall.SyscallN(v.vtbl.Release, uintptr(unsafe.Pointer(v)))
}

func (v *iAudioEndpointVolume) getMasterVolumeLevel() (float32, error) {
	var db float32
	hr, _, _ := syscall.SyscallN(v.vtbl.GetMasterVolumeLevel, uintptr(unsafe.Pointer(v)), uintptr(unsafe.Pointer(&db)))
	if uint32(hr) != 0 {
		return 0, fmt.Errorf("IAudioEndpointVolume::GetMasterVolumeLevel failed: 0x%08x", uint32(hr))
	}
	return db, nil
}

func (v *iAudioEndpointVolume) getMasterVolumeLevelScalar() (float32, error) {
	var level float32
	hr, _, _ := syscall.SyscallN(v.vtbl.GetMasterVolumeLevelScalar, uintptr(unsafe.Pointer(v)), uintptr(unsafe.Pointer(&level)))
	if uint32(hr) != 0 {
		return 0, fmt.Errorf("IAudioEndpointVolume::GetMasterVolumeLevelScalar failed: 0x%08x", uint32(hr))
	}
	return level, nil
}

func (v *iAudioEndpointVolume) getMute() (bool, error) {
	var muted int32
	hr, _, _ := syscall.SyscallN(v.vtbl.GetMute, uintptr(unsafe.Pointer(v)), uintptr(unsafe.Pointer(&muted)))
	if uint32(hr) != 0 {
		return false, fmt.Errorf("IAudioEndpointVolume::GetMute failed: 0x%08x", uint32(hr))
	}
	return muted != 0, nil
}

func (v *iAudioEndpointVolume) setMute(muted bool) error {
	var b int32
	if muted {
		b = 1
	}
	hr, _, _ := syscall.SyscallN(v.vtbl.SetMute, uintptr(unsafe.Pointer(v)), uintptr(b), 0)
	if uint32(hr) != 0 {
		return fmt.Errorf("IAudioEndpointVolume::SetMute failed: 0x%08x", uint32(hr))
	}
	return nil
}

func (v *iAudioEndpointVolume) getVolumeStepInfo() (step, stepCount uint32, err error) {
	hr, _, _ := syscall.SyscallN(v.vtbl.GetVolumeStepInfo,
		uintptr(unsafe.Pointer(v)),
		uintptr(unsafe.Pointer(&step)),
		uintptr(unsafe.Pointer(&stepCount)),
	)
	if uint32(hr) != 0 {
		return 0, 0, fmt.Errorf("IAudioEndpointVolume::GetVolumeStepInfo failed: 0x%08x", uint32(hr))
	}
	return step, stepCount, nil
}

func (v *iAudioEndpointVolume) volumeStepUp() error {
	hr, _, _ := syscall.SyscallN(v.vtbl.VolumeStepUp, uintptr(unsafe.Pointer(v)), 0)
	if uint32(hr) != 0 {
		return fmt.Errorf("IAudioEndpointVolume::VolumeStepUp failed: 0x%08x", uint32(hr))
	}
	return nil
}

func (v *iAudioEndpointVolume) volumeStepDown() error {
	hr, _, _ := syscall.SyscallN(v.vtbl.VolumeStepDown, uintptr(unsafe.Pointer(v)), 0)
	if uint32(hr) != 0 {
		return fmt.Errorf("IAudioEndpointVolume::VolumeStepDown failed: 0x%08x", uint32(hr))
	}
	return nil
}

func coInit() bool {
	hr, _, _ := procCoInitializeEx.Call(0, coinitMultithreaded)
	code := uint32(hr)
	return code == 0 || code == 1
}

func newDeviceEnumerator() (*immDeviceEnumerator, error) {
	var enum *immDeviceEnumerator
	hr, _, _ := procCoCreateInstance.Call(
		uintptr(unsafe.Pointer(&clsidMMDeviceEnumerator)),
		0,
		clsctxAll,
		uintptr(unsafe.Pointer(&iidIMMDeviceEnumerator)),
		uintptr(unsafe.Pointer(&enum)),
	)
	if uint32(hr) != 0 {
		return nil, fmt.Errorf("CoCreateInstance(MMDeviceEnumerator) failed: 0x%08x", uint32(hr))
	}
	return enum, nil
}
