package main

import (
	"bytes"
	"flag"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ryotapoi/somniloq/internal/core"
)

func TestEveryValueFlagRejectsEmptyValue(t *testing.T) {
	type runner func(args []string, out, errOut *bytes.Buffer) (int, error)
	commands := []struct {
		name       string
		positional []string
		run        runner
	}{
		{"import", []string{"--yes"}, func(args []string, out, errOut *bytes.Buffer) (int, error) {
			return importConfiguredCmd(args, staticImportDB(newShowFilterDB(t)), config{DB: filepath.Join(t.TempDir(), "sessions.db"), Inputs: []core.Input{{Source: core.SourceCodex, Root: t.TempDir()}}}, strings.NewReader(""), out, errOut, false)
		}},
		{"show", []string{fixtureREF(core.SourceCodex, "a")}, func(args []string, out, errOut *bytes.Buffer) (int, error) {
			return showCmd(args, staticDB(newShowFilterDB(t)), config{}, out, errOut)
		}},
		{"search", []string{"a"}, func(args []string, out, errOut *bytes.Buffer) (int, error) {
			return searchCmd(args, staticDB(newShowFilterDB(t)), config{}, out, errOut)
		}},
		{"projects", nil, func(args []string, out, errOut *bytes.Buffer) (int, error) {
			return projectsCmd(args, staticDB(newShowFilterDB(t)), config{}, out, errOut)
		}},
	}
	for _, command := range commands {
		var out, errOut bytes.Buffer
		if code, err := command.run(command.positional, &out, &errOut); code != 0 || err != nil {
			t.Fatalf("%s %v: code=%d err=%v stderr=%s", command.name, command.positional, code, err, errOut.String())
		}
		configCommandFlagSet(command.name).VisitAll(func(f *flag.Flag) {
			if !flagConsumesValue(f) {
				return
			}
			t.Run(command.name+" --"+f.Name, func(t *testing.T) {
				var out, errOut bytes.Buffer
				args := append([]string{"--" + f.Name, ""}, command.positional...)
				if code, _ := command.run(args, &out, &errOut); code == 0 {
					t.Errorf("--%s \"\" exited 0; reject the empty value instead of treating it as absent", f.Name)
				}
			})
		})
	}
}
