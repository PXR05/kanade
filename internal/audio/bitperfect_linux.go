//go:build linux

package audio

import (
	"context"
	"fmt"
	"io"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

func resolvePlatformBitPerfectSink(device string) (bitPerfectSink, bool) {
	_, hasPW := exec.LookPath("pw-play")
	_, hasALSA := exec.LookPath("aplay")

	dev := strings.TrimSpace(device)
	low := strings.ToLower(dev)

	switch {
	case low == "" || low == "auto":
		if hasPW == nil {
			return bitPerfectSink{Kind: "pipewire", Label: "pipewire"}, true
		}
		if hasALSA == nil {
			return bitPerfectSink{Kind: "alsa", Device: "default", Label: "alsa"}, true
		}
		return bitPerfectSink{}, false

	case low == "pipewire" || low == "pw":
		if hasPW == nil {
			return bitPerfectSink{Kind: "pipewire", Label: "pipewire"}, true
		}
		return bitPerfectSink{}, false

	case low == "alsa":
		if hasALSA == nil {
			return bitPerfectSink{Kind: "alsa", Device: "default", Label: "alsa"}, true
		}
		return bitPerfectSink{}, false

	case isALSADeviceName(low):
		if hasALSA == nil {
			return bitPerfectSink{Kind: "alsa", Device: dev, Label: "alsa (" + dev + ")"}, true
		}
		return bitPerfectSink{}, false

	default:
		if hasPW == nil {
			return bitPerfectSink{Kind: "pipewire", Device: dev, Label: "pipewire (" + dev + ")"}, true
		}
		if hasALSA == nil {
			return bitPerfectSink{Kind: "alsa", Device: dev, Label: "alsa (" + dev + ")"}, true
		}
		return bitPerfectSink{}, false
	}
}

func isALSADeviceName(low string) bool {
	for _, prefix := range []string{"hw:", "plughw:", "sysdefault", "default", "iec958", "front:", "surround"} {
		if strings.HasPrefix(low, prefix) {
			return true
		}
	}
	return false
}

var alsaCardDeviceRe = regexp.MustCompile(`card\s+(\d+):.*device\s+(\d+):`)

func listPlatformOutputDevices() []string {
	out := []string{"auto"}
	if _, err := exec.LookPath("pw-play"); err == nil {
		out = append(out, "pipewire")
	}
	if _, err := exec.LookPath("aplay"); err == nil {
		out = append(out, "alsa")
		ctx, cancel := context.WithTimeout(context.Background(), 1500*time.Millisecond)
		defer cancel()
		if raw, err := exec.CommandContext(ctx, "aplay", "-l").Output(); err == nil {
			seen := map[string]bool{}
			for _, line := range strings.Split(string(raw), "\n") {
				m := alsaCardDeviceRe.FindStringSubmatch(line)
				if len(m) == 3 {
					id := "hw:" + m[1] + "," + m[2]
					if !seen[id] {
						seen[id] = true
						out = append(out, id)
					}
				}
			}
		}
	}
	return out
}

type linuxPipeOutput struct {
	spec    pcmSpec
	cmd     *exec.Cmd
	stdin   io.WriteCloser
	mu      sync.Mutex
	closed  bool
	drained bool
}

func openBitPerfectOutput(ctx context.Context, sink bitPerfectSink, sampleRate, channels int, spec pcmSpec) (bitPerfectOutput, error) {
	var cmd *exec.Cmd
	switch sink.Kind {
	case "pipewire":
		pwArgs := []string{
			"--raw",
			"--rate", strconv.Itoa(sampleRate),
			"--channels", strconv.Itoa(channels),
			"--format", spec.PWFormat,
			"--volume", "1.0",
			"--media-role", "Music",
			"-P", fmt.Sprintf("node.force-rate=%d", sampleRate),
		}
		if sink.Device != "" {
			pwArgs = append(pwArgs, "--target", sink.Device)
		}
		pwArgs = append(pwArgs, "-")
		cmd = exec.CommandContext(ctx, "pw-play", pwArgs...)
	case "alsa":
		alsaArgs := []string{
			"-q",
			"-t", "raw",
			"-r", strconv.Itoa(sampleRate),
			"-c", strconv.Itoa(channels),
			"-f", spec.ALSAFormat,
		}
		if sink.Device != "" && sink.Device != "default" {
			alsaArgs = append(alsaArgs, "-D", sink.Device)
		}
		alsaArgs = append(alsaArgs, "-")
		cmd = exec.CommandContext(ctx, "aplay", alsaArgs...)
	default:
		return nil, fmt.Errorf("unsupported linux bit-perfect sink: %s", sink.Kind)
	}

	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, fmt.Errorf("sink pipe: %w", err)
	}
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("failed to start %s: %w", sink.Kind, err)
	}

	return &linuxPipeOutput{
		spec:  spec,
		cmd:   cmd,
		stdin: stdin,
	}, nil
}

func (o *linuxPipeOutput) Spec() pcmSpec { return o.spec }

func (o *linuxPipeOutput) Write(pcm []byte) error {
	_, err := o.stdin.Write(pcm)
	return err
}

func (o *linuxPipeOutput) Drain() error {
	o.mu.Lock()
	if o.closed || o.drained {
		o.mu.Unlock()
		return nil
	}
	o.drained = true
	o.mu.Unlock()

	_ = o.stdin.Close()
	return o.cmd.Wait()
}

func (o *linuxPipeOutput) Close() error {
	o.mu.Lock()
	if o.closed {
		o.mu.Unlock()
		return nil
	}
	o.closed = true
	alreadyDrained := o.drained
	o.mu.Unlock()

	_ = o.stdin.Close()
	if !alreadyDrained {
		if o.cmd.Process != nil {
			_ = o.cmd.Process.Kill()
		}
		_ = o.cmd.Wait()
	}
	return nil
}
