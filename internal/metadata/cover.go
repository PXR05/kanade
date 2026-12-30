package metadata

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/binary"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/dhowden/tag"
)

func ExtractPicture(filePath string) []byte {
	f, err := os.Open(filePath)
	if err == nil {
		m, err := tag.ReadFrom(f)
		_ = f.Close()
		if err == nil && m != nil {
			if pic := m.Picture(); pic != nil && len(pic.Data) > 0 {
				return pic.Data
			}
		}
	}

	lowExt := strings.ToLower(filepath.Ext(filePath))
	if lowExt == ".opus" || lowExt == ".ogg" || lowExt == ".oga" {
		if data := extractOggPicture(filePath); len(data) > 0 {
			return data
		}
	}

	dir := filepath.Dir(filePath)
	base := filepath.Base(filePath)
	stem := strings.TrimSuffix(base, filepath.Ext(base))
	imgExts := []string{".webp", ".jpg", ".jpeg", ".png", ".gif"}
	for _, suffix := range []string{"_image", "", "_cover", "-cover", ".cover"} {
		for _, ie := range imgExts {
			if data, err := os.ReadFile(filepath.Join(dir, stem+suffix+ie)); err == nil && len(data) > 0 {
				return data
			}
		}
	}

	for _, prefix := range []string{"cover", "folder", "front", "album", "art", "artwork", "Cover", "Folder", "Front"} {
		for _, ie := range imgExts[:4] {
			if data, err := os.ReadFile(filepath.Join(dir, prefix+ie)); err == nil && len(data) > 0 {
				return data
			}
		}
	}

	if ffmpeg, err := exec.LookPath("ffmpeg"); err == nil {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, ffmpeg, "-v", "error", "-i", filePath, "-an", "-vcodec", "png", "-vframes", "1", "-f", "image2pipe", "pipe:1")
		if out, err := cmd.Output(); err == nil && len(out) > 0 {
			return out
		}
	}

	return nil
}

func extractOggPicture(filePath string) []byte {
	f, err := os.Open(filePath)
	if err != nil {
		return nil
	}
	defer f.Close()

	raw := make([]byte, 2*1024*1024)
	n, err := io.ReadFull(f, raw)
	if err != nil && err != io.EOF && err != io.ErrUnexpectedEOF {
		return nil
	}
	raw = raw[:n]

	var stream bytes.Buffer
	for i := 0; i+27 <= len(raw); {
		if string(raw[i:i+4]) != "OggS" {
			next := bytes.Index(raw[i+1:], []byte("OggS"))
			if next < 0 {
				break
			}
			i += 1 + next
			continue
		}
		segCount := int(raw[i+26])
		hdrEnd := i + 27 + segCount
		if hdrEnd > len(raw) {
			break
		}
		bodyLen := 0
		for _, seg := range raw[i+27 : hdrEnd] {
			bodyLen += int(seg)
		}
		if hdrEnd+bodyLen > len(raw) {
			stream.Write(raw[hdrEnd:])
			break
		}
		stream.Write(raw[hdrEnd : hdrEnd+bodyLen])
		i = hdrEnd + bodyLen
	}

	buf := stream.Bytes()
	var payload []byte
	if idx := bytes.Index(buf, []byte("OpusTags")); idx >= 0 {
		payload = buf[idx+8:]
	} else if idx := bytes.Index(buf, []byte("\x03vorbis")); idx >= 0 {
		payload = buf[idx+7:]
	} else {
		return nil
	}

	if len(payload) < 8 {
		return nil
	}
	vendorLen := int(binary.LittleEndian.Uint32(payload[0:4]))
	off := 4 + vendorLen
	if vendorLen < 0 || off+4 > len(payload) {
		return nil
	}
	count := int(binary.LittleEndian.Uint32(payload[off : off+4]))
	off += 4
	if count < 0 || count > 256 {
		count = min(max(count, 0), 256)
	}

	const key = "METADATA_BLOCK_PICTURE="
	for range count {
		if off+4 > len(payload) {
			break
		}
		cLen := int(binary.LittleEndian.Uint32(payload[off : off+4]))
		off += 4
		if cLen < 0 || off+cLen > len(payload) {
			break
		}
		entry := payload[off : off+cLen]
		off += cLen
		if len(entry) <= len(key) || !strings.EqualFold(string(entry[:len(key)]), key) {
			continue
		}
		decoded, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(entry[len(key):])))
		if err != nil || len(decoded) < 32 {
			continue
		}

		pos := 4
		if pos+4 > len(decoded) {
			continue
		}
		mimeLen := int(binary.BigEndian.Uint32(decoded[pos : pos+4]))
		pos += 4 + mimeLen
		if pos+4 > len(decoded) {
			continue
		}
		descLen := int(binary.BigEndian.Uint32(decoded[pos : pos+4]))
		pos += 4 + descLen + 16
		if pos+4 > len(decoded) {
			continue
		}
		picLen := int(binary.BigEndian.Uint32(decoded[pos : pos+4]))
		pos += 4
		if picLen > 0 && pos+picLen <= len(decoded) {
			return decoded[pos : pos+picLen]
		}
	}
	return nil
}

type ffprobeOutput struct {
	Streams []struct {
		CodecType        string `json:"codec_type"`
		CodecName        string `json:"codec_name"`
		SampleRate       string `json:"sample_rate"`
		Channels         int    `json:"channels"`
		BitRate          string `json:"bit_rate"`
		BitsPerSample    int    `json:"bits_per_sample"`
		BitsPerRawSample string `json:"bits_per_raw_sample"`
	} `json:"streams"`
	Format struct {
		Duration string            `json:"duration"`
		BitRate  string            `json:"bit_rate"`
		Tags     map[string]string `json:"tags"`
	} `json:"format"`
}
