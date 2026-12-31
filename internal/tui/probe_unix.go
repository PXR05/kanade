//go:build !windows

package tui

import (
	"bytes"
	"os"
	"time"

	"golang.org/x/sys/unix"
)

func probeImageProtocolRaw() (ImageProtocol, int, int) {
	inFd := int(os.Stdin.Fd())
	outFd := int(os.Stdout.Fd())
	termios, err := unix.IoctlGetTermios(inFd, ioctlReadTermios)
	if err != nil {
		return ProtoNone, 0, 0
	}
	if _, err := unix.IoctlGetTermios(outFd, ioctlReadTermios); err != nil {
		return ProtoNone, 0, 0
	}

	raw := *termios
	raw.Lflag &^= unix.ICANON | unix.ECHO | unix.ISIG
	raw.Iflag &^= unix.ICRNL | unix.IXON
	raw.Cc[unix.VMIN] = 0
	raw.Cc[unix.VTIME] = 0
	if err := unix.IoctlSetTermios(inFd, ioctlWriteTermios, &raw); err != nil {
		return ProtoNone, 0, 0
	}
	defer func() {
		_ = unix.IoctlSetTermios(inFd, ioctlWriteTermios, termios)
	}()

	const query = "\x1b_Gi=31,s=1,v=1,a=q,t=d,f=24;AAAA\x1b\\\x1b[16t\x1b[c"
	if _, err := os.Stdout.WriteString(query); err != nil {
		return ProtoNone, 0, 0
	}

	var buf bytes.Buffer
	tmp := make([]byte, 256)
	deadline := time.Now().Add(150 * time.Millisecond)
	fds := []unix.PollFd{{Fd: int32(inFd), Events: unix.POLLIN}}

	for time.Now().Before(deadline) {
		rem := int(time.Until(deadline).Milliseconds())
		if rem <= 0 {
			break
		}
		n, err := unix.Poll(fds, rem)
		if err != nil || n <= 0 {
			break
		}
		if fds[0].Revents&unix.POLLIN == 0 {
			break
		}
		rn, err := unix.Read(inFd, tmp)
		if err != nil || rn <= 0 {
			break
		}
		buf.Write(tmp[:rn])
		data := buf.Bytes()
		if idx := bytes.Index(data, []byte("\x1b[?")); idx >= 0 && bytes.IndexByte(data[idx+3:], 'c') >= 0 {
			break
		}
		if buf.Len() >= 1024 {
			break
		}
	}

	resp := buf.String()
	proto := parseProbeResponse(resp)
	cellW, cellH := parseCellSizeResponse(resp)
	if cellW == 0 || cellH == 0 {
		if ws, err := unix.IoctlGetWinsize(outFd, unix.TIOCGWINSZ); err == nil && ws.Col > 0 && ws.Row > 0 && ws.Xpixel > 0 && ws.Ypixel > 0 {
			cellW = int(ws.Xpixel / ws.Col)
			cellH = int(ws.Ypixel / ws.Row)
		}
	}
	return proto, cellW, cellH
}

func probeCellAspectRaw() float64 {
	return 0
}
