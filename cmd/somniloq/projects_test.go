package main

import (
	"bytes"
	"strings"
	"testing"

	"github.com/ryotapoi/somniloq/internal/core"
)

func TestProjectsRejectsEmptyTimeFlagsBeforeDB(t *testing.T) {
	for _, flag := range []string{"--since", "--until"} {
		t.Run(flag, func(t *testing.T) {
			var out, errOut bytes.Buffer
			code, err := projectsCmd([]string{flag, ""}, func() (*core.ReadDB, error) {
				t.Fatal("DB opened for an empty time flag")
				return nil, nil
			}, config{}, &out, &errOut)
			if code != 2 || err != nil || !strings.Contains(errOut.String(), flag[1:]) || out.Len() != 0 {
				t.Fatalf("exit code = %d, error = %v, stdout = %q, stderr = %q; want 2, a diagnostic naming %s, and empty stdout", code, err, out.String(), errOut.String(), flag)
			}
		})
	}
}
