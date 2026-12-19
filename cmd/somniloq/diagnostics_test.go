package main

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestCLIQuotesControlsInDiagnostics(t *testing.T) {
	home := t.TempDir()
	if code, _, stderr := runSomniloqMain(t, home, "config", "init"); code != 0 {
		t.Fatalf("config init exited %d: %s", code, stderr)
	}
	const input = "bad\n\x1b\u009b\u2028\u2029end"
	for _, tc := range []struct {
		name string
		args []string
		exit int
	}{
		{"command", []string{input}, 1},
		{"flag", []string{"--" + input}, 2},
		{"pattern", []string{"search", "[" + input}, 2},
		{"destination", []string{"config", "init", "--output", filepath.Join(home, input) + "/"}, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			code, stdout, stderr := runSomniloqMain(t, home, tc.args...)
			line, rest, terminated := strings.Cut(stderr, "\n")
			if code != tc.exit || stdout != "" || !terminated || !strings.Contains(line, `bad\n\x1b\u009b\u2028\u2029end`) {
				t.Fatalf("exit %d, stdout %q, stderr %q", code, stdout, stderr)
			}
			if tc.name == "flag" {
				if !strings.Contains(rest, "\nUsage:\n") {
					t.Fatalf("missing usage after flag diagnostic: %q", rest)
				}
			} else if rest != "" {
				t.Fatalf("unexpected extra diagnostic lines: %q", rest)
			}
		})
	}
}
