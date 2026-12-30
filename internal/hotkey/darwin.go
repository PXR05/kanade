//go:build darwin

package hotkey

import (
	"context"
	"log"

	hk "golang.design/x/hotkey"
)

const (
	keyF7 = hk.Key(98)
	keyF8 = hk.Key(100)
	keyF9 = hk.Key(101)
)

func Start(ctx context.Context, ctrl Controller) {
	startDarwinNowPlaying(ctx, ctrl)
	go func() {
		hkPlayPause := hk.New([]hk.Modifier{}, keyF8)
		if err := hkPlayPause.Register(); err != nil {
			log.Printf("hotkey: play/pause register failed: %v", err)
		} else {
			defer hkPlayPause.Unregister()
		}

		hkNext := hk.New([]hk.Modifier{}, keyF9)
		if err := hkNext.Register(); err != nil {
			log.Printf("hotkey: next register failed: %v", err)
		} else {
			defer hkNext.Unregister()
		}

		hkPrev := hk.New([]hk.Modifier{}, keyF7)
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
