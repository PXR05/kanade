//go:build linux

package audio

import (
	"context"
	"fmt"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var (
	amixerPctRe  = regexp.MustCompile(`\[(\d+)%\]`)
	amixerDBRe   = regexp.MustCompile(`\[([-+]?\d+(?:\.\d+)?)dB\]`)
	alsaCardNoRe = regexp.MustCompile(`(?:plug)?hw:(\d+)`)
)

func runHWVolCmd(name string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 1500*time.Millisecond)
	defer cancel()
	out, err := exec.CommandContext(ctx, name, args...).CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("%s failed: %w", name, err)
	}
	return string(out), nil
}

func alsaCardArgs(device string) []string {
	if m := alsaCardNoRe.FindStringSubmatch(strings.ToLower(device)); len(m) == 2 {
		return []string{"-c", m[1]}
	}
	return nil
}

func useWPCTL(device string) bool {
	if _, err := exec.LookPath("wpctl"); err != nil {
		return false
	}
	return !isALSADeviceName(strings.ToLower(strings.TrimSpace(device)))
}

func parseWPCTLVolume(out string) (HWVolumeState, error) {
	fields := strings.Fields(out)
	for i, f := range fields {
		if strings.EqualFold(f, "Volume:") && i+1 < len(fields) {
			v, err := strconv.ParseFloat(fields[i+1], 64)
			if err != nil {
				return HWVolumeState{}, err
			}
			return HWVolumeState{
				Scalar: v,
				Muted:  strings.Contains(strings.ToUpper(out), "[MUTED]"),
			}, nil
		}
	}
	return HWVolumeState{}, fmt.Errorf("unexpected wpctl output: %s", strings.TrimSpace(out))
}

func parseAmixerVolume(out string) (HWVolumeState, error) {
	m := amixerPctRe.FindStringSubmatch(out)
	if len(m) < 2 {
		return HWVolumeState{}, fmt.Errorf("could not parse amixer volume")
	}
	pct, err := strconv.Atoi(m[1])
	if err != nil {
		return HWVolumeState{}, err
	}
	st := HWVolumeState{
		Scalar: float64(pct) / 100.0,
		Muted:  strings.Contains(out, "[off]"),
	}
	if dm := amixerDBRe.FindStringSubmatch(out); len(dm) == 2 {
		if db, err := strconv.ParseFloat(dm[1], 64); err == nil {
			st.DB = db
			st.HasDB = true
		}
	}
	return st, nil
}

func getPlatformHardwareVolume(device string) (HWVolumeState, error) {
	if useWPCTL(device) {
		out, err := runHWVolCmd("wpctl", "get-volume", "@DEFAULT_AUDIO_SINK@")
		if err != nil {
			return HWVolumeState{}, err
		}
		return parseWPCTLVolume(out)
	}
	if _, err := exec.LookPath("amixer"); err == nil {
		args := append(alsaCardArgs(device), "sget", "Master")
		out, err := runHWVolCmd("amixer", args...)
		if err != nil {
			return HWVolumeState{}, err
		}
		return parseAmixerVolume(out)
	}
	return HWVolumeState{}, fmt.Errorf("no hardware mixer found (need wpctl or amixer)")
}

func stepPlatformHardwareVolume(device string, up bool) (HWVolumeState, error) {
	delta := "1%-"
	if up {
		delta = "1%+"
	}
	if useWPCTL(device) {
		if up {
			_, _ = runHWVolCmd("wpctl", "set-mute", "@DEFAULT_AUDIO_SINK@", "0")
		}
		if _, err := runHWVolCmd("wpctl", "set-volume", "-l", "1.0", "@DEFAULT_AUDIO_SINK@", delta); err != nil {
			return HWVolumeState{}, err
		}
		st, err := getPlatformHardwareVolume(device)
		if err != nil {
			return HWVolumeState{}, err
		}
		if !up && st.Scalar <= 0.001 && !st.Muted {
			if _, merr := runHWVolCmd("wpctl", "set-mute", "@DEFAULT_AUDIO_SINK@", "1"); merr == nil {
				st.Muted = true
			}
		}
		return st, nil
	}
	if _, err := exec.LookPath("amixer"); err == nil {
		if up {
			_, _ = runHWVolCmd("amixer", append(alsaCardArgs(device), "sset", "Master", "unmute")...)
		}
		args := append(alsaCardArgs(device), "sset", "Master", delta)
		out, err := runHWVolCmd("amixer", args...)
		if err != nil {
			return HWVolumeState{}, err
		}
		st, err := parseAmixerVolume(out)
		if err != nil {
			return HWVolumeState{}, err
		}
		if !up && st.Scalar <= 0.001 && !st.Muted {
			if _, merr := runHWVolCmd("amixer", append(alsaCardArgs(device), "sset", "Master", "mute")...); merr == nil {
				st.Muted = true
			}
		}
		return st, nil
	}
	return HWVolumeState{}, fmt.Errorf("no hardware mixer found (need wpctl or amixer)")
}

func setPlatformHardwareVolume(device string, scalar float64) (HWVolumeState, error) {
	pct := int(scalar*100 + 0.5)
	if useWPCTL(device) {
		if pct > 0 {
			_, _ = runHWVolCmd("wpctl", "set-mute", "@DEFAULT_AUDIO_SINK@", "0")
		}
		if _, err := runHWVolCmd("wpctl", "set-volume", "-l", "1.0", "@DEFAULT_AUDIO_SINK@", fmt.Sprintf("%d%%", pct)); err != nil {
			return HWVolumeState{}, err
		}
		if pct == 0 {
			_, _ = runHWVolCmd("wpctl", "set-mute", "@DEFAULT_AUDIO_SINK@", "1")
		}
		return getPlatformHardwareVolume(device)
	}
	if _, err := exec.LookPath("amixer"); err == nil {
		if pct > 0 {
			_, _ = runHWVolCmd("amixer", append(alsaCardArgs(device), "sset", "Master", "unmute")...)
		}
		args := append(alsaCardArgs(device), "sset", "Master", fmt.Sprintf("%d%%", pct))
		out, err := runHWVolCmd("amixer", args...)
		if err != nil {
			return HWVolumeState{}, err
		}
		if pct == 0 {
			if mout, merr := runHWVolCmd("amixer", append(alsaCardArgs(device), "sset", "Master", "mute")...); merr == nil {
				return parseAmixerVolume(mout)
			}
		}
		return parseAmixerVolume(out)
	}
	return HWVolumeState{}, fmt.Errorf("no hardware mixer found (need wpctl or amixer)")
}

func togglePlatformHardwareMute(device string) (HWVolumeState, error) {
	if useWPCTL(device) {
		if _, err := runHWVolCmd("wpctl", "set-mute", "@DEFAULT_AUDIO_SINK@", "toggle"); err != nil {
			return HWVolumeState{}, err
		}
		return getPlatformHardwareVolume(device)
	}
	if _, err := exec.LookPath("amixer"); err == nil {
		args := append(alsaCardArgs(device), "sset", "Master", "toggle")
		out, err := runHWVolCmd("amixer", args...)
		if err != nil {
			return HWVolumeState{}, err
		}
		return parseAmixerVolume(out)
	}
	return HWVolumeState{}, fmt.Errorf("no hardware mixer found (need wpctl or amixer)")
}
