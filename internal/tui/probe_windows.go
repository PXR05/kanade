//go:build windows

package tui

func probeImageProtocolRaw() (ImageProtocol, int, int) {
	return ProtoNone, 0, 0
}
