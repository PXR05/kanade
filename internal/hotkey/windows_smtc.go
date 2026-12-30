//go:build windows

package hotkey

import (
	"context"
	"runtime"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	modCombase              = windows.NewLazySystemDLL("combase.dll")
	procRoInitialize        = modCombase.NewProc("RoInitialize")
	procRoUninitialize      = modCombase.NewProc("RoUninitialize")
	procRoGetActivationFact = modCombase.NewProc("RoGetActivationFactory")
	procWindowsCreateString = modCombase.NewProc("WindowsCreateString")
	procWindowsDeleteString = modCombase.NewProc("WindowsDeleteString")
	modUser32               = windows.NewLazySystemDLL("user32.dll")
	procCreateWindowExW     = modUser32.NewProc("CreateWindowExW")
	procDestroyWindow       = modUser32.NewProc("DestroyWindow")
	iidSMTCInterop          = windows.GUID{Data1: 0xddb0472d, Data2: 0xc911, Data3: 0x4a1f, Data4: [8]byte{0x86, 0xd9, 0xdc, 0x3d, 0x71, 0xa9, 0x5f, 0x5a}}
	iidSMTC                 = windows.GUID{Data1: 0x99fa3ff4, Data2: 0x1742, Data3: 0x42a6, Data4: [8]byte{0x90, 0x2e, 0x08, 0x7d, 0x41, 0xf9, 0x65, 0xec}}
)

const (
	roInitMultithreaded = 1
	hwndMessage         = ^uintptr(2)
	smtcStatusStopped   = 2
	smtcStatusPlaying   = 3
	smtcStatusPaused    = 4
	smtcTypeMusic       = 1
)

type comObj struct {
	vtbl *[36]uintptr
}

func (o *comObj) release() {
	if o != nil {
		_, _, _ = syscall.SyscallN(o.vtbl[2], uintptr(unsafe.Pointer(o)))
	}
}

func makeHString(s string) uintptr {
	u16, err := syscall.UTF16FromString(s)
	if err != nil || len(u16) == 0 {
		return 0
	}
	var hstr uintptr
	r, _, _ := procWindowsCreateString.Call(
		uintptr(unsafe.Pointer(&u16[0])),
		uintptr(len(u16)-1),
		uintptr(unsafe.Pointer(&hstr)),
	)
	if r != 0 {
		return 0
	}
	return hstr
}

func freeHString(h uintptr) {
	if h != 0 {
		_, _, _ = procWindowsDeleteString.Call(h)
	}
}

func startWindowsSMTC(ctx context.Context, ctrl Controller) {
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()

		hr, _, _ := procRoInitialize.Call(roInitMultithreaded)
		if hr == 0 || hr == 1 {
			defer procRoUninitialize.Call()
		}

		className, _ := syscall.UTF16PtrFromString("STATIC")
		winTitle, _ := syscall.UTF16PtrFromString("Kanade")
		hwnd, _, _ := procCreateWindowExW.Call(
			0,
			uintptr(unsafe.Pointer(className)),
			uintptr(unsafe.Pointer(winTitle)),
			0, 0, 0, 0, 0,
			hwndMessage, 0, 0, 0,
		)
		if hwnd == 0 {
			return
		}
		defer procDestroyWindow.Call(hwnd)

		rtClass := makeHString("Windows.Media.SystemMediaTransportControls")
		if rtClass == 0 {
			return
		}
		defer freeHString(rtClass)

		var interop *comObj
		r, _, _ := procRoGetActivationFact.Call(
			rtClass,
			uintptr(unsafe.Pointer(&iidSMTCInterop)),
			uintptr(unsafe.Pointer(&interop)),
		)
		if r != 0 || interop == nil {
			return
		}
		defer interop.release()

		var smtc *comObj
		r, _, _ = syscall.SyscallN(
			interop.vtbl[6],
			uintptr(unsafe.Pointer(interop)),
			hwnd,
			uintptr(unsafe.Pointer(&iidSMTC)),
			uintptr(unsafe.Pointer(&smtc)),
		)
		if r != 0 || smtc == nil {
			return
		}
		defer smtc.release()

		for _, slot := range []int{11, 13, 15, 17, 25, 27} {
			_, _, _ = syscall.SyscallN(smtc.vtbl[slot], uintptr(unsafe.Pointer(smtc)), 1)
		}

		var updater *comObj
		r, _, _ = syscall.SyscallN(smtc.vtbl[8], uintptr(unsafe.Pointer(smtc)), uintptr(unsafe.Pointer(&updater)))
		if r != 0 || updater == nil {
			return
		}
		defer updater.release()

		var lastPath string
		var lastStatus int32 = -1

		syncSMTC := func() {
			song := ctrl.CurrentSong()
			var status int32 = smtcStatusStopped
			if song != nil {
				if ctrl.IsPlaying() {
					status = smtcStatusPlaying
				} else {
					status = smtcStatusPaused
				}
			}
			if status != lastStatus {
				lastStatus = status
				_, _, _ = syscall.SyscallN(smtc.vtbl[7], uintptr(unsafe.Pointer(smtc)), uintptr(status))
			}

			if song != nil && song.Path != lastPath {
				lastPath = song.Path
				_, _, _ = syscall.SyscallN(updater.vtbl[7], uintptr(unsafe.Pointer(updater)), smtcTypeMusic)
				var musicProps *comObj
				r, _, _ := syscall.SyscallN(updater.vtbl[14], uintptr(unsafe.Pointer(updater)), uintptr(unsafe.Pointer(&musicProps)))
				if r == 0 && musicProps != nil {
					hTitle := makeHString(song.Title)
					hArtist := makeHString(song.Artist)
					hAlbum := makeHString(song.Album)
					_, _, _ = syscall.SyscallN(musicProps.vtbl[7], uintptr(unsafe.Pointer(musicProps)), hTitle)
					_, _, _ = syscall.SyscallN(musicProps.vtbl[11], uintptr(unsafe.Pointer(musicProps)), hArtist)
					_, _, _ = syscall.SyscallN(musicProps.vtbl[13], uintptr(unsafe.Pointer(musicProps)), hAlbum)
					freeHString(hTitle)
					freeHString(hArtist)
					freeHString(hAlbum)
					musicProps.release()
				}
				_, _, _ = syscall.SyscallN(updater.vtbl[19], uintptr(unsafe.Pointer(updater)))
			}
		}

		ticker := time.NewTicker(500 * time.Millisecond)
		defer ticker.Stop()
		syncSMTC()
		for {
			select {
			case <-ctx.Done():
				_, _, _ = syscall.SyscallN(updater.vtbl[18], uintptr(unsafe.Pointer(updater)))
				_, _, _ = syscall.SyscallN(updater.vtbl[19], uintptr(unsafe.Pointer(updater)))
				return
			case <-ticker.C:
				syncSMTC()
			}
		}
	}()
}
