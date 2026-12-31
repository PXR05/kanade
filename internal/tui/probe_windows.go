//go:build windows

package tui

import (
	"os"
	"path/filepath"
)

func probeImageProtocolRaw() (ImageProtocol, int, int) {
	if os.Getenv("WT_SESSION") != "" {
		return ProtoSixel, 10, 20
	}
	return ProtoNone, 0, 0
}

func probeCellAspectRaw() float64 {
	if os.Getenv("WT_SESSION") == "" {
		return 0
	}
	localAppData := os.Getenv("LOCALAPPDATA")
	if localAppData == "" {
		return 0
	}
	candidates := []string{
		filepath.Join(localAppData, "Packages", "Microsoft.WindowsTerminal_8wekyb3d8bbwe", "LocalState", "settings.json"),
		filepath.Join(localAppData, "Packages", "Microsoft.WindowsTerminalPreview_8wekyb3d8bbwe", "LocalState", "settings.json"),
		filepath.Join(localAppData, "Microsoft", "Windows Terminal", "settings.json"),
	}
	for _, p := range candidates {
		data, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		if aspect := parseWTSettingsCellAspect(data); aspect > 0 {
			return aspect
		}
	}
	return 0
}
