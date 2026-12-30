//go:build darwin

package audio

import (
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
)

const (
	kAudioObjectSystemObject                  uint32 = 1
	kAudioObjectPropertyScopeGlobal           uint32 = 0x676c6f62
	kAudioObjectPropertyScopeOutput           uint32 = 0x6f757470
	kAudioObjectPropertyElementMain           uint32 = 0
	kAudioHardwarePropertyDefaultOutputDevice uint32 = 0x644f7574
	kAudioHardwarePropertyDevices             uint32 = 0x64657623
	kAudioDevicePropertyStreams               uint32 = 0x73746d23
	kAudioDevicePropertyDeviceNameCFString    uint32 = 0x6c6e616d
	kAudioDevicePropertyDeviceUID             uint32 = 0x75696420
	kAudioDevicePropertyHogMode               uint32 = 0x6f696e6b
	kAudioDevicePropertyNominalSampleRate     uint32 = 0x6e737274
	kAudioQueuePropertyCurrentDevice          uint32 = 0x61716364

	kAudioFormatLinearPCM           uint32 = 0x6c70636d
	kAudioFormatFlagIsSignedInteger uint32 = 1 << 2
	kAudioFormatFlagIsPacked        uint32 = 1 << 3

	kCFStringEncodingUTF8 uint32 = 0x08000100
)

type audioObjectPropertyAddress struct {
	Selector uint32
	Scope    uint32
	Element  uint32
}

type audioStreamBasicDescription struct {
	SampleRate       float64
	FormatID         uint32
	FormatFlags      uint32
	BytesPerPacket   uint32
	FramesPerPacket  uint32
	BytesPerFrame    uint32
	ChannelsPerFrame uint32
	BitsPerChannel   uint32
	Reserved         uint32
}

type audioQueueBuffer struct {
	AudioDataBytesCapacity    uint32
	AudioData                 unsafe.Pointer
	AudioDataByteSize         uint32
	UserData                  uintptr
	PacketDescriptionCapacity uint32
	PacketDescriptions        uintptr
	PacketDescriptionCount    uint32
}

var (
	caInitOnce sync.Once
	caInitErr  error

	fnAudioObjectGetPropertyDataSize func(objectID uint32, addr *audioObjectPropertyAddress, qualSize uint32, qualData unsafe.Pointer, outSize *uint32) int32
	fnAudioObjectGetPropertyData     func(objectID uint32, addr *audioObjectPropertyAddress, qualSize uint32, qualData unsafe.Pointer, ioSize *uint32, outData unsafe.Pointer) int32
	fnAudioObjectSetPropertyData     func(objectID uint32, addr *audioObjectPropertyAddress, qualSize uint32, qualData unsafe.Pointer, inSize uint32, inData unsafe.Pointer) int32

	fnAudioQueueNewOutput      func(inFormat *audioStreamBasicDescription, cb uintptr, userData uintptr, runLoop uintptr, runLoopMode uintptr, flags uint32, outAQ *uintptr) int32
	fnAudioQueueSetProperty    func(aq uintptr, propID uint32, data unsafe.Pointer, dataSize uint32) int32
	fnAudioQueueAllocateBuffer func(aq uintptr, byteSize uint32, outBuf **audioQueueBuffer) int32
	fnAudioQueueEnqueueBuffer  func(aq uintptr, buf *audioQueueBuffer, numPacketDescs uint32, packetDescs unsafe.Pointer) int32
	fnAudioQueueStart          func(aq uintptr, startTime unsafe.Pointer) int32
	fnAudioQueueStop           func(aq uintptr, immediate uint8) int32
	fnAudioQueueDispose        func(aq uintptr, immediate uint8) int32

	fnCFStringGetCString func(cfStr uintptr, buf *byte, bufSize int64, encoding uint32) uint8
	fnCFRelease          func(cf uintptr)

	aqCallbackPtr uintptr
	aqRegistry    sync.Map
	aqNextID      atomic.Uintptr
)

func initCoreAudio() error {
	caInitOnce.Do(func() {
		ca, err := purego.Dlopen("/System/Library/Frameworks/CoreAudio.framework/CoreAudio", purego.RTLD_LAZY|purego.RTLD_GLOBAL)
		if err != nil {
			caInitErr = fmt.Errorf("dlopen CoreAudio: %w", err)
			return
		}
		at, err := purego.Dlopen("/System/Library/Frameworks/AudioToolbox.framework/AudioToolbox", purego.RTLD_LAZY|purego.RTLD_GLOBAL)
		if err != nil {
			caInitErr = fmt.Errorf("dlopen AudioToolbox: %w", err)
			return
		}
		cf, err := purego.Dlopen("/System/Library/Frameworks/CoreFoundation.framework/CoreFoundation", purego.RTLD_LAZY|purego.RTLD_GLOBAL)
		if err != nil {
			caInitErr = fmt.Errorf("dlopen CoreFoundation: %w", err)
			return
		}

		purego.RegisterLibFunc(&fnAudioObjectGetPropertyDataSize, ca, "AudioObjectGetPropertyDataSize")
		purego.RegisterLibFunc(&fnAudioObjectGetPropertyData, ca, "AudioObjectGetPropertyData")
		purego.RegisterLibFunc(&fnAudioObjectSetPropertyData, ca, "AudioObjectSetPropertyData")

		purego.RegisterLibFunc(&fnAudioQueueNewOutput, at, "AudioQueueNewOutput")
		purego.RegisterLibFunc(&fnAudioQueueSetProperty, at, "AudioQueueSetProperty")
		purego.RegisterLibFunc(&fnAudioQueueAllocateBuffer, at, "AudioQueueAllocateBuffer")
		purego.RegisterLibFunc(&fnAudioQueueEnqueueBuffer, at, "AudioQueueEnqueueBuffer")
		purego.RegisterLibFunc(&fnAudioQueueStart, at, "AudioQueueStart")
		purego.RegisterLibFunc(&fnAudioQueueStop, at, "AudioQueueStop")
		purego.RegisterLibFunc(&fnAudioQueueDispose, at, "AudioQueueDispose")

		purego.RegisterLibFunc(&fnCFStringGetCString, cf, "CFStringGetCString")
		purego.RegisterLibFunc(&fnCFRelease, cf, "CFRelease")

		aqCallbackPtr = purego.NewCallback(aqOutputCallback)
	})
	return caInitErr
}

func aqOutputCallback(userData uintptr, _ uintptr, buf *audioQueueBuffer) {
	if v, ok := aqRegistry.Load(userData); ok {
		out := v.(*coreAudioOutput)
		select {
		case out.freeBufs <- buf:
		case <-out.stopCh:
		}
	}
}

func cfStringToGo(cfStr uintptr) string {
	if cfStr == 0 {
		return ""
	}
	buf := make([]byte, 512)
	if fnCFStringGetCString(cfStr, &buf[0], int64(len(buf)), kCFStringEncodingUTF8) == 0 {
		return ""
	}
	for i, b := range buf {
		if b == 0 {
			return string(buf[:i])
		}
	}
	return string(buf)
}

func caDeviceHasOutput(devID uint32) bool {
	addr := audioObjectPropertyAddress{
		Selector: kAudioDevicePropertyStreams,
		Scope:    kAudioObjectPropertyScopeOutput,
		Element:  kAudioObjectPropertyElementMain,
	}
	var size uint32
	if st := fnAudioObjectGetPropertyDataSize(devID, &addr, 0, nil, &size); st != 0 {
		return false
	}
	return size > 0
}

func caDeviceStringProp(devID uint32, selector uint32) (cfStr uintptr, goStr string) {
	addr := audioObjectPropertyAddress{
		Selector: selector,
		Scope:    kAudioObjectPropertyScopeGlobal,
		Element:  kAudioObjectPropertyElementMain,
	}
	size := uint32(unsafe.Sizeof(cfStr))
	if st := fnAudioObjectGetPropertyData(devID, &addr, 0, nil, &size, unsafe.Pointer(&cfStr)); st != 0 || cfStr == 0 {
		return 0, ""
	}
	return cfStr, cfStringToGo(cfStr)
}

func caListOutputDevices() []struct {
	id   uint32
	name string
} {
	if err := initCoreAudio(); err != nil {
		return nil
	}
	addr := audioObjectPropertyAddress{
		Selector: kAudioHardwarePropertyDevices,
		Scope:    kAudioObjectPropertyScopeGlobal,
		Element:  kAudioObjectPropertyElementMain,
	}
	var size uint32
	if st := fnAudioObjectGetPropertyDataSize(kAudioObjectSystemObject, &addr, 0, nil, &size); st != 0 || size == 0 {
		return nil
	}
	count := int(size / 4)
	ids := make([]uint32, count)
	if st := fnAudioObjectGetPropertyData(kAudioObjectSystemObject, &addr, 0, nil, &size, unsafe.Pointer(&ids[0])); st != 0 {
		return nil
	}
	var result []struct {
		id   uint32
		name string
	}
	for _, id := range ids {
		if !caDeviceHasOutput(id) {
			continue
		}
		cf, name := caDeviceStringProp(id, kAudioDevicePropertyDeviceNameCFString)
		if cf != 0 {
			fnCFRelease(cf)
		}
		name = strings.TrimSpace(name)
		if name != "" {
			result = append(result, struct {
				id   uint32
				name string
			}{id: id, name: name})
		}
	}
	return result
}

func caDefaultOutputDevice() (uint32, error) {
	addr := audioObjectPropertyAddress{
		Selector: kAudioHardwarePropertyDefaultOutputDevice,
		Scope:    kAudioObjectPropertyScopeGlobal,
		Element:  kAudioObjectPropertyElementMain,
	}
	var devID uint32
	size := uint32(unsafe.Sizeof(devID))
	if st := fnAudioObjectGetPropertyData(kAudioObjectSystemObject, &addr, 0, nil, &size, unsafe.Pointer(&devID)); st != 0 || devID == 0 {
		return 0, fmt.Errorf("CoreAudio default output device lookup failed (OSStatus %d)", st)
	}
	return devID, nil
}

func caGetSampleRate(devID uint32) (float64, bool) {
	addr := audioObjectPropertyAddress{
		Selector: kAudioDevicePropertyNominalSampleRate,
		Scope:    kAudioObjectPropertyScopeGlobal,
		Element:  kAudioObjectPropertyElementMain,
	}
	var sr float64
	size := uint32(unsafe.Sizeof(sr))
	if st := fnAudioObjectGetPropertyData(devID, &addr, 0, nil, &size, unsafe.Pointer(&sr)); st != 0 {
		return 0, false
	}
	return sr, true
}

func caSetSampleRate(devID uint32, sr float64) bool {
	addr := audioObjectPropertyAddress{
		Selector: kAudioDevicePropertyNominalSampleRate,
		Scope:    kAudioObjectPropertyScopeGlobal,
		Element:  kAudioObjectPropertyElementMain,
	}
	if st := fnAudioObjectSetPropertyData(devID, &addr, 0, nil, uint32(unsafe.Sizeof(sr)), unsafe.Pointer(&sr)); st != 0 {
		return false
	}

	deadline := time.Now().Add(300 * time.Millisecond)
	for time.Now().Before(deadline) {
		if cur, ok := caGetSampleRate(devID); ok && math.Abs(cur-sr) < 1.0 {
			return true
		}
		time.Sleep(15 * time.Millisecond)
	}
	return true
}

func caSetHogMode(devID uint32, pid int32) bool {
	addr := audioObjectPropertyAddress{
		Selector: kAudioDevicePropertyHogMode,
		Scope:    kAudioObjectPropertyScopeOutput,
		Element:  kAudioObjectPropertyElementMain,
	}
	st := fnAudioObjectSetPropertyData(devID, &addr, 0, nil, uint32(unsafe.Sizeof(pid)), unsafe.Pointer(&pid))
	return st == 0
}

func resolvePlatformBitPerfectSink(device string) (bitPerfectSink, bool) {
	dev := strings.TrimSpace(device)
	low := strings.ToLower(dev)
	if low == "" || low == "auto" || low == "coreaudio" {
		return bitPerfectSink{Kind: "coreaudio", Label: "coreaudio hog"}, true
	}
	return bitPerfectSink{Kind: "coreaudio", Device: dev, Label: "coreaudio (" + dev + ")"}, true
}

func listPlatformOutputDevices() []string {
	out := []string{"auto", "coreaudio"}
	seen := map[string]bool{}
	for _, d := range caListOutputDevices() {
		if !seen[d.name] {
			seen[d.name] = true
			out = append(out, d.name)
		}
	}
	return out
}

type coreAudioOutput struct {
	spec      pcmSpec
	regID     uintptr
	aq        uintptr
	devID     uint32
	hogged    bool
	origRate  float64
	changedSR bool
	bufSize   int
	freeBufs  chan *audioQueueBuffer
	stopCh    chan struct{}
	ctx       context.Context
	mu        sync.Mutex
	started   bool
	drained   bool
	closed    bool
	preQueued int
	totalBufs int
}

func openBitPerfectOutput(ctx context.Context, sink bitPerfectSink, sampleRate, channels int, spec pcmSpec) (bitPerfectOutput, error) {
	if err := initCoreAudio(); err != nil {
		return nil, err
	}

	var devID uint32
	if sink.Device == "" {
		var err error
		devID, err = caDefaultOutputDevice()
		if err != nil {
			return nil, err
		}
	} else {
		low := strings.ToLower(sink.Device)
		var partial uint32
		for _, d := range caListOutputDevices() {
			dn := strings.ToLower(d.name)
			if dn == low {
				devID = d.id
				break
			}
			if partial == 0 && strings.Contains(dn, low) {
				partial = d.id
			}
		}
		if devID == 0 {
			devID = partial
		}
		if devID == 0 {
			return nil, fmt.Errorf("CoreAudio output device %q not found", sink.Device)
		}
	}

	origRate, hasOrigRate := caGetSampleRate(devID)
	hogged := caSetHogMode(devID, int32(os.Getpid()))
	changedSR := false
	if !hasOrigRate || math.Abs(origRate-float64(sampleRate)) >= 1.0 {
		if caSetSampleRate(devID, float64(sampleRate)) {
			changedSR = hasOrigRate
		}
	}

	frameBytes := channels * spec.BytesPerSample
	asbd := audioStreamBasicDescription{
		SampleRate:       float64(sampleRate),
		FormatID:         kAudioFormatLinearPCM,
		FormatFlags:      kAudioFormatFlagIsSignedInteger | kAudioFormatFlagIsPacked,
		BytesPerPacket:   uint32(frameBytes),
		FramesPerPacket:  1,
		BytesPerFrame:    uint32(frameBytes),
		ChannelsPerFrame: uint32(channels),
		BitsPerChannel:   uint32(spec.Bits),
	}

	const numBufs = 4
	bufSize := (16384 / frameBytes) * frameBytes
	if bufSize < frameBytes {
		bufSize = frameBytes
	}

	regID := aqNextID.Add(1)
	out := &coreAudioOutput{
		spec:      spec,
		regID:     regID,
		devID:     devID,
		hogged:    hogged,
		origRate:  origRate,
		changedSR: changedSR,
		bufSize:   bufSize,
		freeBufs:  make(chan *audioQueueBuffer, numBufs),
		stopCh:    make(chan struct{}),
		ctx:       ctx,
		totalBufs: numBufs,
	}
	aqRegistry.Store(regID, out)

	var aq uintptr
	if st := fnAudioQueueNewOutput(&asbd, aqCallbackPtr, regID, 0, 0, 0, &aq); st != 0 {
		aqRegistry.Delete(regID)
		if hogged {
			caSetHogMode(devID, -1)
		}
		if changedSR {
			caSetSampleRate(devID, origRate)
		}
		return nil, fmt.Errorf("AudioQueueNewOutput failed (OSStatus %d)", st)
	}
	out.aq = aq

	if cfUID, _ := caDeviceStringProp(devID, kAudioDevicePropertyDeviceUID); cfUID != 0 {
		_ = fnAudioQueueSetProperty(aq, kAudioQueuePropertyCurrentDevice, unsafe.Pointer(&cfUID), uint32(unsafe.Sizeof(cfUID)))
		fnCFRelease(cfUID)
	}

	for range numBufs {
		var buf *audioQueueBuffer
		if st := fnAudioQueueAllocateBuffer(aq, uint32(bufSize), &buf); st != 0 {
			_ = out.Close()
			return nil, fmt.Errorf("AudioQueueAllocateBuffer failed (OSStatus %d)", st)
		}
		out.freeBufs <- buf
	}

	return out, nil
}

func (o *coreAudioOutput) Spec() pcmSpec { return o.spec }

func (o *coreAudioOutput) Write(pcm []byte) error {
	for len(pcm) > 0 {
		var buf *audioQueueBuffer
		select {
		case buf = <-o.freeBufs:
		case <-o.stopCh:
			return errors.New("coreaudio output closed")
		case <-o.ctx.Done():
			return o.ctx.Err()
		}

		n := min(len(pcm), int(buf.AudioDataBytesCapacity))
		dst := unsafe.Slice((*byte)(buf.AudioData), n)
		copy(dst, pcm[:n])
		buf.AudioDataByteSize = uint32(n)
		pcm = pcm[n:]

		if st := fnAudioQueueEnqueueBuffer(o.aq, buf, 0, nil); st != 0 {
			return fmt.Errorf("AudioQueueEnqueueBuffer failed (OSStatus %d)", st)
		}

		o.mu.Lock()
		o.preQueued++
		if !o.started && o.preQueued >= 2 {
			o.started = true
			if st := fnAudioQueueStart(o.aq, nil); st != 0 {
				o.mu.Unlock()
				return fmt.Errorf("AudioQueueStart failed (OSStatus %d)", st)
			}
		}
		o.mu.Unlock()
	}
	return nil
}

func (o *coreAudioOutput) Drain() error {
	o.mu.Lock()
	if o.closed || o.drained {
		o.mu.Unlock()
		return nil
	}
	if !o.started && o.preQueued > 0 {
		o.started = true
		_ = fnAudioQueueStart(o.aq, nil)
	}
	o.drained = true
	aq := o.aq
	o.mu.Unlock()

	if aq != 0 {

		_ = fnAudioQueueStop(aq, 0)
	}
	return nil
}

func (o *coreAudioOutput) Close() error {
	o.mu.Lock()
	if o.closed {
		o.mu.Unlock()
		return nil
	}
	o.closed = true
	close(o.stopCh)
	aq := o.aq
	o.aq = 0
	alreadyDrained := o.drained
	o.mu.Unlock()

	aqRegistry.Delete(o.regID)
	if aq != 0 {
		if !alreadyDrained {
			_ = fnAudioQueueStop(aq, 1)
		}
		_ = fnAudioQueueDispose(aq, 1)
	}
	if o.hogged {
		caSetHogMode(o.devID, -1)
	}
	if o.changedSR {
		caSetSampleRate(o.devID, o.origRate)
	}
	return nil
}
