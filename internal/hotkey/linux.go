//go:build linux

package hotkey

import (
	"context"
	"crypto/sha256"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"time"

	"kanade/internal/config"
	"kanade/internal/library"
	"kanade/internal/metadata"

	"github.com/godbus/dbus/v5"
	"github.com/godbus/dbus/v5/prop"
)

const (
	mprisPath            = "/org/mpris/MediaPlayer2"
	mprisPlayerInterface = "org.mpris.MediaPlayer2.Player"
	mprisBaseInterface   = "org.mpris.MediaPlayer2"
)

type mprisPlayer struct {
	conn        *dbus.Conn
	ctrl        Controller
	props       *prop.Properties
	lastTrackID string
	lastStatus  string
	lastLoop    string
	lastShuffle bool
	lastVolume  float64
}

type mprisRoot struct{ ctrl Controller }

func (r *mprisRoot) Raise() *dbus.Error { return nil }
func (r *mprisRoot) Quit() *dbus.Error {
	r.ctrl.Stop()
	return nil
}

func (p *mprisPlayer) Next() *dbus.Error      { p.ctrl.Next(); return nil }
func (p *mprisPlayer) Previous() *dbus.Error  { p.ctrl.Prev(); return nil }
func (p *mprisPlayer) Play() *dbus.Error      { p.ctrl.Play(); return nil }
func (p *mprisPlayer) Pause() *dbus.Error     { p.ctrl.Pause(); return nil }
func (p *mprisPlayer) PlayPause() *dbus.Error { p.ctrl.PlayPause(); return nil }
func (p *mprisPlayer) Stop() *dbus.Error      { p.ctrl.Stop(); return nil }

func (p *mprisPlayer) mprisSeek(offset int64) *dbus.Error {
	p.ctrl.SeekRelative(time.Duration(offset) * time.Microsecond)
	if p.conn != nil {
		pos := max(int64(0), p.ctrl.Position().Microseconds()+offset)
		_ = p.conn.Emit(mprisPath, mprisPlayerInterface+".Seeked", pos)
	}
	return nil
}

func (p *mprisPlayer) SetPosition(_ dbus.ObjectPath, position int64) *dbus.Error {
	p.ctrl.SetPosition(time.Duration(position) * time.Microsecond)
	if p.conn != nil {
		_ = p.conn.Emit(mprisPath, mprisPlayerInterface+".Seeked", max(int64(0), position))
	}
	return nil
}

func repeatToLoopStatus(mode config.RepeatMode) string {
	switch mode {
	case config.RepeatOne:
		return "Track"
	case config.RepeatAll:
		return "Playlist"
	default:
		return "None"
	}
}

func loopStatusToRepeat(status string) (config.RepeatMode, bool) {
	switch status {
	case "None":
		return config.RepeatOff, true
	case "Track":
		return config.RepeatOne, true
	case "Playlist":
		return config.RepeatAll, true
	default:
		return "", false
	}
}

func (p *mprisPlayer) sync() {
	if p.props == nil {
		return
	}
	song := p.ctrl.CurrentSong()
	status := "Stopped"
	if song != nil {
		if p.ctrl.IsPlaying() {
			status = "Playing"
		} else {
			status = "Paused"
		}
	}
	if status != p.lastStatus {
		p.lastStatus = status
		_ = p.props.Set(mprisPlayerInterface, "PlaybackStatus", dbus.MakeVariant(status))
	}

	if song != nil {
		sum := sha256.Sum256([]byte(song.Path))
		trackID := fmt.Sprintf("/org/mpris/MediaPlayer2/kanade/track/%x", sum[:8])
		if trackID != p.lastTrackID {
			p.lastTrackID = trackID
			_ = p.props.Set(mprisPlayerInterface, "Metadata", dbus.MakeVariant(p.buildMetadata(song, trackID)))
		}
	}

	if loop := repeatToLoopStatus(p.ctrl.Repeat()); loop != p.lastLoop {
		p.lastLoop = loop
		_ = p.props.Set(mprisPlayerInterface, "LoopStatus", dbus.MakeVariant(loop))
	}
	if shuf := p.ctrl.Shuffle(); shuf != p.lastShuffle {
		p.lastShuffle = shuf
		_ = p.props.Set(mprisPlayerInterface, "Shuffle", dbus.MakeVariant(shuf))
	}
	if vol := p.ctrl.Volume(); vol != p.lastVolume {
		p.lastVolume = vol
		_ = p.props.Set(mprisPlayerInterface, "Volume", dbus.MakeVariant(vol))
	}

	pos := p.ctrl.Position().Microseconds()
	_ = p.props.Set(mprisPlayerInterface, "Position", dbus.MakeVariant(pos))
}

func (p *mprisPlayer) buildMetadata(song *library.Song, trackID string) map[string]dbus.Variant {
	meta := map[string]dbus.Variant{
		"mpris:trackid": dbus.MakeVariant(dbus.ObjectPath(trackID)),
		"xesam:title":   dbus.MakeVariant(song.Title),
		"xesam:album":   dbus.MakeVariant(song.Album),
		"xesam:artist":  dbus.MakeVariant([]string{song.Artist}),
		"xesam:url":     dbus.MakeVariant("file://" + song.Path),
	}
	if song.TrackNum > 0 {
		meta["xesam:trackNumber"] = dbus.MakeVariant(int32(song.TrackNum))
	}
	if song.DiscNum > 0 {
		meta["xesam:discNumber"] = dbus.MakeVariant(int32(song.DiscNum))
	}
	if song.Genre != "" && song.Genre != "Unknown" {
		meta["xesam:genre"] = dbus.MakeVariant([]string{song.Genre})
	}
	if dur := p.ctrl.Duration().Microseconds(); dur > 0 {
		meta["mpris:length"] = dbus.MakeVariant(dur)
	}
	if art := metadata.ExtractPicture(song.Path); len(art) > 0 {
		hash := sha256.Sum256(art)
		artPath := filepath.Join(os.TempDir(), fmt.Sprintf("kanade-art-%x.jpg", hash[:8]))
		if _, err := os.Stat(artPath); os.IsNotExist(err) {
			_ = os.WriteFile(artPath, art, 0o644)
		}
		meta["mpris:artUrl"] = dbus.MakeVariant("file://" + artPath)
	}
	return meta
}

func Start(ctx context.Context, ctrl Controller) {
	go func() {
		conn, err := dbus.ConnectSessionBus()
		if err != nil {
			log.Printf("mpris: session bus unavailable: %v", err)
			return
		}
		defer conn.Close()

		reply, err := conn.RequestName("org.mpris.MediaPlayer2.kanade", dbus.NameFlagDoNotQueue)
		if err != nil || reply != dbus.RequestNameReplyPrimaryOwner {
			return
		}

		player := &mprisPlayer{
			conn:       conn,
			ctrl:       ctrl,
			lastVolume: -1,
		}
		playerMethods := map[string]any{
			"Next":        player.Next,
			"Previous":    player.Previous,
			"Play":        player.Play,
			"Pause":       player.Pause,
			"PlayPause":   player.PlayPause,
			"Stop":        player.Stop,
			"Seek":        player.mprisSeek,
			"SetPosition": player.SetPosition,
		}
		if err := conn.ExportMethodTable(playerMethods, mprisPath, mprisPlayerInterface); err != nil {
			return
		}
		if err := conn.Export(&mprisRoot{ctrl: ctrl}, mprisPath, mprisBaseInterface); err != nil {
			return
		}

		propsSpec := map[string]map[string]*prop.Prop{
			mprisPlayerInterface: {
				"CanGoNext":      {Value: true, Emit: prop.EmitTrue},
				"CanGoPrevious":  {Value: true, Emit: prop.EmitTrue},
				"CanPlay":        {Value: true, Emit: prop.EmitTrue},
				"CanPause":       {Value: true, Emit: prop.EmitTrue},
				"CanSeek":        {Value: true, Emit: prop.EmitTrue},
				"CanControl":     {Value: true, Emit: prop.EmitTrue},
				"PlaybackStatus": {Value: "Stopped", Emit: prop.EmitTrue},
				"LoopStatus": {
					Value:    repeatToLoopStatus(ctrl.Repeat()),
					Writable: true,
					Emit:     prop.EmitTrue,
					Callback: func(c *prop.Change) *dbus.Error {
						if s, ok := c.Value.(string); ok {
							if mode, valid := loopStatusToRepeat(s); valid {
								ctrl.SetRepeat(mode)
							}
						}
						return nil
					},
				},
				"Shuffle": {
					Value:    ctrl.Shuffle(),
					Writable: true,
					Emit:     prop.EmitTrue,
					Callback: func(c *prop.Change) *dbus.Error {
						if b, ok := c.Value.(bool); ok {
							ctrl.SetShuffle(b)
						}
						return nil
					},
				},
				"Volume": {
					Value:    ctrl.Volume(),
					Writable: true,
					Emit:     prop.EmitTrue,
					Callback: func(c *prop.Change) *dbus.Error {
						if v, ok := c.Value.(float64); ok {
							ctrl.SetVolume(min(max(v, 0), 1))
						}
						return nil
					},
				},
				"Metadata": {Value: map[string]dbus.Variant{}, Emit: prop.EmitTrue},
				"Position": {Value: int64(0), Emit: prop.EmitFalse},
			},
			mprisBaseInterface: {
				"CanQuit":             {Value: true, Emit: prop.EmitTrue},
				"CanRaise":            {Value: false, Emit: prop.EmitTrue},
				"HasTrackList":        {Value: false, Emit: prop.EmitTrue},
				"Identity":            {Value: "Kanade", Emit: prop.EmitTrue},
				"DesktopEntry":        {Value: "kanade", Emit: prop.EmitTrue},
				"SupportedUriSchemes": {Value: []string{"file"}, Emit: prop.EmitTrue},
				"SupportedMimeTypes": {Value: []string{
					"audio/mpeg", "audio/flac", "audio/x-wav", "audio/ogg",
					"audio/opus", "audio/mp4", "audio/aac", "audio/x-m4a",
				}, Emit: prop.EmitTrue},
			},
		}

		props, err := prop.Export(conn, mprisPath, propsSpec)
		if err != nil {
			return
		}
		player.props = props

		ticker := time.NewTicker(500 * time.Millisecond)
		defer ticker.Stop()

		player.sync()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				player.sync()
			}
		}
	}()
}
