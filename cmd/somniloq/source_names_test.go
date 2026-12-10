package main

import (
	"bytes"
	"slices"
	"strings"
	"testing"

	"github.com/ryotapoi/somniloq/internal/core"
)

func TestEverySourceIsAcceptedByEveryCommand(t *testing.T) {
	for _, source := range core.Sources {
		name := source.CLIName()
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			cfg, err := loadConfig(writeConfigFixture(t, dir, "db = 'history.db'\n[[inputs]]\nsource = '"+name+"'\nroot = 'logs'\n"))
			if err != nil || len(cfg.Inputs) != 1 || cfg.Inputs[0].Source != source {
				t.Fatalf("config source %q: %+v %v", name, cfg.Inputs, err)
			}
			if _, err := parseImportSource(name); err != nil {
				t.Errorf("import --source %s: %v", name, err)
			}
			var out, errOut bytes.Buffer
			if code, err := searchCmd([]string{"--source", name}, staticDB(newShowFilterDB(t)), config{}, &out, &errOut); code != 0 || err != nil {
				t.Errorf("search --source %s: code=%d err=%v stderr=%s", name, code, err, errOut.String())
			}
			if !slices.ContainsFunc(defaultConfigInputs, func(input tomlInput) bool { return input.Source == name }) {
				t.Errorf("config init does not write an input for source %s", name)
			}
			if !strings.Contains(searchHelpDetails, name) {
				t.Errorf("search help does not list source %s", name)
			}
		})
	}
}
