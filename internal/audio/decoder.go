package audio

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"kanade/internal/metadata"

	"github.com/gopxl/beep/v2"
	"github.com/gopxl/beep/v2/flac"
	"github.com/gopxl/beep/v2/mp3"
	"github.com/gopxl/beep/v2/vorbis"
	"github.com/gopxl/beep/v2/wav"
)

type memReadSeekCloser struct {
	*bytes.Reader
}

func (m memReadSeekCloser) Close() error { return nil }

func decodeAudio(filePath string) (beep.StreamSeekCloser, beep.Format, AudioInfo, error) {
	ext := strings.ToLower(filepath.Ext(filePath))
	codec := strings.TrimPrefix(strings.ToUpper(ext), ".")

	tryNative := func() (s beep.StreamSeekCloser, format beep.Format, err error) {
		var rc io.ReadCloser
		defer func() {
			if r := recover(); r != nil {
				if s != nil {
					_ = s.Close()
					s = nil
				} else if rc != nil {
					_ = rc.Close()
				}
				err = fmt.Errorf("native decoder panic: %v", r)
			}
		}()

		if ext == ".mp3" {
			if fi, serr := os.Stat(filePath); serr == nil && fi.Size() > 0 && fi.Size() <= 64*1024*1024 {
				if data, rerr := os.ReadFile(filePath); rerr == nil {
					rc = memReadSeekCloser{bytes.NewReader(data)}
				}
			}
		}
		if rc == nil {
			f, oerr := os.Open(filePath)
			if oerr != nil {
				return nil, beep.Format{}, oerr
			}
			rc = f
		}

		switch ext {
		case ".mp3":
			s, format, err = mp3.Decode(rc)
		case ".wav":
			s, format, err = wav.Decode(rc)
		case ".flac":
			s, format, err = flac.Decode(rc)
		case ".ogg":
			s, format, err = vorbis.Decode(rc)
		default:
			_ = rc.Close()
			return nil, beep.Format{}, errors.New("not a native format")
		}
		if err != nil {
			_ = rc.Close()
			return nil, beep.Format{}, err
		}
		if format.SampleRate <= 0 {
			_ = s.Close()
			return nil, beep.Format{}, errors.New("invalid sample rate")
		}
		return s, format, nil
	}

	var fileSize int64
	if fi, serr := os.Stat(filePath); serr == nil {
		fileSize = fi.Size()
	}

	if ext == ".mp3" || ext == ".wav" || ext == ".flac" || ext == ".ogg" {
		if s, f, err := tryNative(); err == nil {
			info := AudioInfo{
				Codec:      codec,
				SampleRate: int(f.SampleRate),
				Channels:   f.NumChannels,
				FileSize:   fileSize,
				Backend:    "native",
			}
			if (ext == ".flac" || ext == ".wav") && f.Precision > 0 {
				info.BitDepth = f.Precision * 8
			}
			if fileSize > 0 && s.Len() > 0 && f.SampleRate > 0 {
				durSec := float64(s.Len()) / float64(f.SampleRate)
				if durSec > 0.1 {
					info.Bitrate = int(float64(fileSize*8)/durSec/1000.0 + 0.5)
				}
			}
			return s, f, info, nil
		}
	}

	probed, hasProbe := metadata.ProbeAudio(filePath)
	s, f, err := openFFmpegStream(filePath, probed.Duration)
	if err != nil {
		return nil, beep.Format{}, AudioInfo{}, fmt.Errorf("cannot decode %s: %w", ext, err)
	}
	info := AudioInfo{
		Codec:      codec,
		SampleRate: int(f.SampleRate),
		Channels:   f.NumChannels,
		FileSize:   fileSize,
		Backend:    "ffmpeg",
	}
	if hasProbe {
		if probed.Format != "" {
			info.Codec = probed.Format
		}
		if probed.SampleRate > 0 {
			info.SampleRate = probed.SampleRate
		}
		if probed.BitDepth > 0 {
			info.BitDepth = probed.BitDepth
		}
		if probed.Channels > 0 {
			info.Channels = probed.Channels
		}
		info.Bitrate = probed.Bitrate
	}
	if info.Bitrate == 0 && fileSize > 0 && probed.Duration > 0 {
		info.Bitrate = int(float64(fileSize*8)/probed.Duration.Seconds()/1000.0 + 0.5)
	}
	return s, f, info, nil
}
