//go:build windows

package hotkey

import (
	"context"
	"log"

	hk "golang.design/x/hotkey"
)

const (
	keyMediaNextTrack = hk.Key(0xB0)
	keyMediaPrevTrack = hk.Key(0xB1)
	keyMediaPlayPause = hk.Key(0xB3)
)

func Start(ctx context.Context, ctrl Controller) {
	startWindowsSMTC(ctx, ctrl)
	go func() {
		hkPlayPause := hk.New([]hk.Modifier{}, keyMediaPlayPause)
		if err := hkPlayPause.Register(); err != nil {
			log.Printf("hotkey: play/pause register failed: %v", err)
		} else {
			defer hkPlayPause.Unregister()
		}

		hkNext := hk.New([]hk.Modifier{}, keyMediaNextTrack)
		if err := hkNext.Register(); err != nil {
			log.Printf("hotkey: next register failed: %v", err)
		} else {
			defer hkNext.Unregister()
		}

		hkPrev := hk.New([]hk.Modifier{}, keyMediaPrevTrack)
		if err := hkPrev.Register(); err != nil {
			log.Printf("hotkey: prev register failed: %v", err)
		} else {
			defer hkPrev.Unregister()
		}

		for {
			select {
			case <-ctx.Done():
				return
			case <-hkPlayPause.Keydown():
				ctrl.PlayPause()
			case <-hkNext.Keydown():
				ctrl.Next()
			case <-hkPrev.Keydown():
				ctrl.Prev()
			}
		}
	}()
}
