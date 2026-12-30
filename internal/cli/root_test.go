package cli

import (
	"strings"
	"testing"
)

func TestVersionAndHelpExecute(t *testing.T) {
	if v := VersionString(); !strings.HasPrefix(v, Version) {
		t.Fatalf("unexpected VersionString: %q", v)
	}
	if code := Execute([]string{"version"}); code != 0 {
		t.Fatalf("Execute(version) = %d, want 0", code)
	}
	if code := Execute([]string{"--version"}); code != 0 {
		t.Fatalf("Execute(--version) = %d, want 0", code)
	}
	if code := Execute([]string{"help"}); code != 0 {
		t.Fatalf("Execute(help) = %d, want 0", code)
	}
	if code := Execute([]string{"-h"}); code != 0 {
		t.Fatalf("Execute(-h) = %d, want 0", code)
	}
	if code := Execute([]string{"--not-a-real-flag"}); code != 2 {
		t.Fatalf("Execute(invalid flag) = %d, want 2", code)
	}
}
