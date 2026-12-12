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
			if code != 2 || err == nil || !strings.Contains(err.Error(), flag) || out.Len() != 0 {
				t.Fatalf("exit code = %d, error = %v, stdout = %q; want 2, an error naming %s, and empty stdout", code, err, out.String(), flag)
			}
		})
	}
}
