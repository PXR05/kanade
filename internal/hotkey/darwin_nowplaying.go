//go:build darwin

package hotkey

import (
	"context"
	"time"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

const (
	mpPlaybackStatePlaying uint64 = 1
	mpPlaybackStatePaused  uint64 = 2
	mpPlaybackStateStopped uint64 = 3
)

func nsString(s string) objc.ID {
	cls := objc.ID(objc.GetClass("NSString"))
	return objc.Send[objc.ID](cls, objc.RegisterName("stringWithUTF8String:"), s)
}

func nsNumberFloat64(v float64) objc.ID {
	cls := objc.ID(objc.GetClass("NSNumber"))
	return objc.Send[objc.ID](cls, objc.RegisterName("numberWithDouble:"), v)
}

func startDarwinNowPlaying(ctx context.Context, ctrl Controller) {
	go func() {
		if _, err := purego.Dlopen("/System/Library/Frameworks/Foundation.framework/Foundation", purego.RTLD_LAZY|purego.RTLD_GLOBAL); err != nil {
			return
		}
		if _, err := purego.Dlopen("/System/Library/Frameworks/MediaPlayer.framework/MediaPlayer", purego.RTLD_LAZY|purego.RTLD_GLOBAL); err != nil {
			return
		}

		centerCls := objc.ID(objc.GetClass("MPNowPlayingInfoCenter"))
		dictCls := objc.ID(objc.GetClass("NSMutableDictionary"))
		if centerCls == 0 || dictCls == 0 {
			return
		}

		selDefaultCenter := objc.RegisterName("defaultCenter")
		selDictionary := objc.RegisterName("dictionary")
		selSetObject := objc.RegisterName("setObject:forKey:")
		selSetInfo := objc.RegisterName("setNowPlayingInfo:")
		selSetState := objc.RegisterName("setPlaybackState:")

		keyTitle := nsString("title")
		keyArtist := nsString("artist")
		keyAlbum := nsString("albumTitle")
		keyDuration := nsString("playbackDuration")
		keyElapsed := nsString("MPNowPlayingInfoPropertyElapsedPlaybackTime")
		keyRate := nsString("MPNowPlayingInfoPropertyPlaybackRate")

		center := objc.Send[objc.ID](centerCls, selDefaultCenter)
		if center == 0 {
			return
		}

		update := func() {
			song := ctrl.CurrentSong()
			if song == nil {
				objc.Send[objc.ID](center, selSetInfo, objc.ID(0))
				objc.Send[objc.ID](center, selSetState, mpPlaybackStateStopped)
				return
			}
			dict := objc.Send[objc.ID](dictCls, selDictionary)
			if dict == 0 {
				return
			}
			if keyTitle != 0 {
				objc.Send[objc.ID](dict, selSetObject, nsString(song.Title), keyTitle)
			}
			if keyArtist != 0 {
				objc.Send[objc.ID](dict, selSetObject, nsString(song.Artist), keyArtist)
			}
			if keyAlbum != 0 {
				objc.Send[objc.ID](dict, selSetObject, nsString(song.Album), keyAlbum)
			}
			if keyDuration != 0 {
				objc.Send[objc.ID](dict, selSetObject, nsNumberFloat64(ctrl.Duration().Seconds()), keyDuration)
			}
			if keyElapsed != 0 {
				objc.Send[objc.ID](dict, selSetObject, nsNumberFloat64(ctrl.Position().Seconds()), keyElapsed)
			}
			rate := 0.0
			state := mpPlaybackStatePaused
			if ctrl.IsPlaying() {
				rate = 1.0
				state = mpPlaybackStatePlaying
			}
			if keyRate != 0 {
				objc.Send[objc.ID](dict, selSetObject, nsNumberFloat64(rate), keyRate)
			}
			objc.Send[objc.ID](center, selSetInfo, dict)
			objc.Send[objc.ID](center, selSetState, state)
		}

		ticker := time.NewTicker(500 * time.Millisecond)
		defer ticker.Stop()
		update()
		for {
			select {
			case <-ctx.Done():
				objc.Send[objc.ID](center, selSetInfo, objc.ID(0))
				objc.Send[objc.ID](center, selSetState, mpPlaybackStateStopped)
				return
			case <-ticker.C:
				update()
			}
		}
	}()
}
