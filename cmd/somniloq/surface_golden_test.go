package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/ryotapoi/somniloq/internal/testutil"
)

var updateGolden = testutil.RegisterGoldenUpdateFlag()

func TestCLIFlagsGolden(t *testing.T) {
	var lines []string
	collect := func(command string, fs *flag.FlagSet) {
		fs.VisitAll(func(f *flag.Flag) {
			kind := "bool"
			if flagConsumesValue(f) {
				kind = "value"
			}
			lines = append(lines, fmt.Sprintf("%s --%s %s %q", command, f.Name, kind, f.DefValue))
		})
	}
	root, _, _ := newRootFlagSet()
	collect(root.Name(), root)
	configInit, _, _ := newConfigInitFlagSet()
	collect(configInit.Name(), configInit)
	for command, newFlagSet := range configCommandFlagSets {
		collect(command, newFlagSet())
	}
	slices.Sort(lines)
	testutil.CheckGolden(t, "testdata/cli-flags.golden", []byte(strings.Join(lines, "\n")+"\n"), *updateGolden)
}

func TestConfigGolden(t *testing.T) {
	var got strings.Builder
	for _, typ := range []reflect.Type{reflect.TypeFor[tomlConfig](), reflect.TypeFor[tomlInput]()} {
		var fields []string
		for field := range typ.Fields() {
			key, _, _ := strings.Cut(field.Tag.Get("toml"), ",")
			if !field.IsExported() || key == "-" {
				continue
			}
			if key == "" {
				key = field.Name
			}
			fields = append(fields, fmt.Sprintf("%s %s", key, field.Type))
		}
		slices.Sort(fields)
		fmt.Fprintf(&got, "%s\n%s\n\n", typ.Name(), strings.Join(fields, "\n"))
	}

	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	code, stdout, stderr := runSomniloqMain(t, home, "config", "init")
	if code != 0 {
		t.Fatalf("config init exited %d: %s", code, stderr)
	}
	path := strings.TrimSuffix(stdout, "\n")
	relative, err := filepath.Rel(home, path)
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	fmt.Fprintf(&got, "config init: %s\n%s", filepath.ToSlash(relative), data)
	testutil.CheckGolden(t, "testdata/config.golden", []byte(got.String()), *updateGolden)
}
