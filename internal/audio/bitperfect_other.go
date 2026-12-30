//go:build !linux && !windows && !darwin

package audio

import (
	"context"
	"errors"
)

func resolvePlatformBitPerfectSink(string) (bitPerfectSink, bool) {
	return bitPerfectSink{}, false
}

func listPlatformOutputDevices() []string {
	return []string{"auto"}
}

func openBitPerfectOutput(context.Context, bitPerfectSink, int, int, pcmSpec) (bitPerfectOutput, error) {
	return nil, errors.New("native bit-perfect output not supported on this platform")
}
