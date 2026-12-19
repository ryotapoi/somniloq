package main

import (
	"flag"
	"slices"
	"strings"
	"testing"
)

func TestEveryValueFlagRejectsEmptyValue(t *testing.T) {
	home := t.TempDir()
	configPath := writeConfigFixture(t, home, minimalTOMLConfig)
	if code, _, stderr := runSomniloqMain(t, home, "import", "--config", configPath); code != 0 {
		t.Fatalf("initialize test database: exit %d, stderr %q", code, stderr)
	}

	check := func(t *testing.T, name string, args []string) {
		t.Helper()
		code, stdout, stderr := runSomniloqMain(t, t.TempDir(), args...)
		if code != 2 || stdout != "" || !strings.Contains(stderr, "-"+name) || !strings.Contains(stderr, "non-empty value") {
			t.Errorf("%q: exit %d, stdout %q, stderr %q; want exit 2, empty stdout, and an empty-value diagnostic naming %s", args, code, stdout, stderr, name)
		}
	}
	checkFlags := func(prefix []string, fs *flag.FlagSet) {
		fs.VisitAll(func(f *flag.Flag) {
			if !flagConsumesValue(f) {
				return
			}
			t.Run(fs.Name()+"/"+f.Name, func(t *testing.T) {
				check(t, f.Name, slices.Concat(prefix, []string{"--" + f.Name, ""}))
				check(t, f.Name, slices.Concat(prefix, []string{"--" + f.Name + "="}))
			})
		})
	}

	root, _, _ := newRootFlagSet()
	checkFlags(nil, root)
	configInit, _, _ := newConfigInitFlagSet()
	checkFlags([]string{"config", "init"}, configInit)
	for command := range configuredCommands {
		checkFlags([]string{"--config", configPath, command}, configCommandFlagSet(command))
		t.Run(command+"/config", func(t *testing.T) {
			check(t, "config", []string{command, "--config="})
		})
	}

	t.Run("repeated flags", func(t *testing.T) {
		check(t, "project", []string{"--config", configPath, "search", "--project=", "--project", "example"})
		check(t, "config", []string{"search", "--config=", "--config", configPath})
	})
}
