package main

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/pelletier/go-toml/v2"
	"github.com/ryotapoi/somniloq/internal/core"
)

const minimalTOMLConfig = "db = 'history.db'\n[[inputs]]\nsource = 'codex'\nroot = 'logs'\n"

func writeConfigFixture(t *testing.T, dir, body string) string {
	t.Helper()
	path := filepath.Join(dir, "config.toml")
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestLoadConfigStrictValidation(t *testing.T) {
	tests := map[string]string{
		"old JSON":                 `{"db":"history.db"}`,
		"unknown key":              "unknown = 1\n" + minimalTOMLConfig,
		"excluded patterns":        "excludeUserMessagePatterns = ['^/']\n" + minimalTOMLConfig,
		"unknown input key":        minimalTOMLConfig + "extra = 'x'\n",
		"database type":            "db = 3\n[[inputs]]\nsource = 'codex'\nroot = 'logs'\n",
		"root type":                "db = 'history.db'\n[[inputs]]\nsource = 'codex'\nroot = 3\n",
		"name type":                minimalTOMLConfig + "name = 3\n",
		"alias type":               minimalTOMLConfig + "[projectAliases]\napp = [3]\n",
		"empty database":           "db = ''\n[[inputs]]\nsource = 'codex'\nroot = 'logs'\n",
		"missing database":         "[[inputs]]\nsource = 'codex'\nroot = 'logs'\n",
		"empty inputs":             "db = 'history.db'\ninputs = []\n",
		"missing inputs":           "db = 'history.db'\n",
		"empty root":               "db = 'history.db'\n[[inputs]]\nsource = 'codex'\nroot = ''\n",
		"database source":          "db = 'history.db'\n[[inputs]]\nsource = 'claude_code'\nroot = 'logs'\n",
		"unknown source":           "db = 'history.db'\n[[inputs]]\nsource = 'other'\nroot = 'logs'\n",
		"day boundary":             "dayBoundary = '24:00'\n" + minimalTOMLConfig,
		"empty day boundary":       "dayBoundary = ''\n" + minimalTOMLConfig,
		"signed day boundary":      "dayBoundary = '+1:00'\n" + minimalTOMLConfig,
		"day boundary type":        "dayBoundary = 4\n" + minimalTOMLConfig,
		"alias canonical conflict": minimalTOMLConfig + "[projectAliases]\napp = ['other']\nother = ['old']\n",
		"alias group conflict":     minimalTOMLConfig + "[projectAliases]\napp = ['old']\nother = ['old']\n",
	}
	for name, body := range tests {
		t.Run(name, func(t *testing.T) {
			path := writeConfigFixture(t, t.TempDir(), body)
			if _, err := loadConfig(path); err == nil {
				t.Fatal("expected validation error")
			}
		})
	}
}

func TestLoadConfigNameAndDefaults(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	dir := filepath.Join(home, ".somniloq", "config")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "work_2.toml")
	if err := os.WriteFile(path, []byte(minimalTOMLConfig), 0o600); err != nil {
		t.Fatal(err)
	}
	c, err := loadConfig("work_2")
	if err != nil {
		t.Fatal(err)
	}
	realDir, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatal(err)
	}
	if c.DB != filepath.Join(realDir, "history.db") || c.Inputs[0].Root != filepath.Join(realDir, "logs") || c.DayBoundary != "00:00" {
		t.Fatalf("config = %+v", c)
	}
	for _, value := range []string{"", "missing", filepath.Join(home, "missing.toml")} {
		if _, err := loadConfig(value); err == nil || !strings.Contains(err.Error(), configSetupHint) {
			t.Fatalf("loadConfig(%q): %v", value, err)
		}
	}
}

func configParentSymlink(t *testing.T) (string, string) {
	t.Helper()
	dir := t.TempDir()
	real := filepath.Join(dir, "real")
	if err := os.MkdirAll(filepath.Join(real, "child"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("real/child", filepath.Join(dir, "link")); err != nil {
		t.Fatal(err)
	}
	return dir, real
}

func TestLoadConfigResolvesParentAfterSymlink(t *testing.T) {
	dir, real := configParentSymlink(t)
	writeConfigFixture(t, dir, strings.Replace(minimalTOMLConfig, "history.db", "wrong.db", 1))
	writeConfigFixture(t, real, minimalTOMLConfig)
	t.Setenv("HOME", dir)
	t.Chdir(dir)
	canonicalReal, err := filepath.EvalSymlinks(real)
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{dir + "/link/../config.toml", "link/../config.toml", "~/link/../config.toml"} {
		c, err := loadConfig(path)
		if err != nil {
			t.Fatalf("loadConfig(%q): %v", path, err)
		}
		if c.Path != filepath.Join(canonicalReal, "config.toml") || c.DB != filepath.Join(canonicalReal, "history.db") || c.Inputs[0].Root != filepath.Join(canonicalReal, "logs") {
			t.Errorf("loadConfig(%q) = %+v", path, c)
		}
	}
}

func TestLoadConfigDatabaseAndInputResolveParentAfterSymlink(t *testing.T) {
	dir, real := configParentSymlink(t)
	t.Setenv("HOME", dir)
	t.Chdir(t.TempDir())
	if err := os.Mkdir(filepath.Join(real, "logs"), 0o700); err != nil {
		t.Fatal(err)
	}
	canonicalReal, err := filepath.EvalSymlinks(real)
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(canonicalReal, "logs")
	for _, prefix := range []string{dir + "/link/../", "link/../", "~/link/../"} {
		data, err := toml.Marshal(tomlConfig{
			DB: prefix + "new/history.db",
			Inputs: []tomlInput{
				{Name: "first", Source: "codex", Root: prefix + "logs"},
				{Name: "second", Source: "codex", Root: root},
			},
		})
		if err != nil {
			t.Fatal(err)
		}
		cfg, err := loadConfig(writeConfigFixture(t, dir, string(data)))
		if err != nil {
			t.Fatal(err)
		}
		if want := filepath.Join(canonicalReal, "new", "history.db"); cfg.DB != want {
			t.Errorf("db for %q = %q, want %q", prefix, cfg.DB, want)
		}
		want := []core.Input{{Name: "first", Source: core.SourceCodex, Root: root}}
		if !reflect.DeepEqual(cfg.Inputs, want) {
			t.Errorf("inputs for %q = %+v, want %+v", prefix, cfg.Inputs, want)
		}
	}
}

func TestConfigRejectsParentReferenceThroughUnsearchableDirectory(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root can search directories without execute permission")
	}
	dir, real := configParentSymlink(t)
	writeConfigFixture(t, real, minimalTOMLConfig)
	child := filepath.Join(real, "child")
	if err := os.Chmod(child, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chmod(child, 0o700); err != nil {
			t.Error(err)
		}
	})
	if _, err := loadConfig(dir + "/link/../config.toml"); !errors.Is(err, os.ErrPermission) {
		t.Errorf("loadConfig: err=%v, want permission denied", err)
	}
	var out, errOut bytes.Buffer
	code, err := configInitCmd([]string{"--output", dir + "/link/../new/output.toml", "--db", "history.db"}, &out, &errOut)
	if code != 1 || !errors.Is(err, os.ErrPermission) || out.Len() != 0 {
		t.Errorf("init: code=%d err=%v stdout=%q stderr=%q, want permission denied", code, err, out.String(), errOut.String())
	}
	for _, base := range []string{dir, real} {
		if _, err := os.Lstat(filepath.Join(base, "new")); !os.IsNotExist(err) {
			t.Errorf("%q should remain absent: %v", filepath.Join(base, "new"), err)
		}
	}
}

func TestLoadConfigSymlinkBaseAndDuplicateInputs(t *testing.T) {
	dir := t.TempDir()
	real := filepath.Join(dir, "real")
	linkDir := filepath.Join(dir, "link")
	for _, d := range []string{real, linkDir, filepath.Join(real, "logs")} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink("logs", filepath.Join(real, "alias")); err != nil {
		t.Fatal(err)
	}
	body := minimalTOMLConfig + "[[inputs]]\nname = 'renamed'\nsource = 'codex'\nroot = 'alias'\n[[inputs]]\nsource = 'claude-code'\nroot = 'alias'\n[projectAliases]\napp = ['old']\n"
	target := writeConfigFixture(t, real, body)
	path := filepath.Join(linkDir, "chosen.toml")
	if err := os.Symlink(target, path); err != nil {
		t.Fatal(err)
	}
	c, err := loadConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	canonicalReal, err := filepath.EvalSymlinks(real)
	if err != nil {
		t.Fatal(err)
	}
	if c.DB != filepath.Join(canonicalReal, "history.db") || len(c.Inputs) != 2 || c.Inputs[0].Root != filepath.Join(canonicalReal, "logs") || c.Inputs[1].Source != core.SourceClaudeCode {
		t.Fatalf("config = %+v", c)
	}
	want := core.SearchCandidates{Projects: []string{"app", "old"}}
	if got := c.searchProjects("old"); !reflect.DeepEqual(got, want) {
		t.Errorf("searchProjects(%q) = %+v, want %+v", "old", got, want)
	}
}

func TestConfiguredImportInputRootsDifferingInCase(t *testing.T) {
	dir := t.TempDir()
	lower := filepath.Join(dir, "logs")
	upper := filepath.Join(dir, "LOGS")
	if err := os.Mkdir(lower, 0o700); err != nil {
		t.Fatal(err)
	}
	err := os.Mkdir(upper, 0o700)
	sameRoot := os.IsExist(err)
	if err != nil && !sameRoot {
		t.Fatal(err)
	}
	resolvedLower, err := filepath.EvalSymlinks(lower)
	if err != nil {
		t.Fatal(err)
	}
	resolvedUpper, err := filepath.EvalSymlinks(upper)
	if err != nil {
		t.Fatal(err)
	}
	path := writeConfigFixture(t, dir, minimalTOMLConfig+"[[inputs]]\nsource = 'codex'\nroot = 'LOGS'\n")
	var out, errOut bytes.Buffer
	code, err := runCommand([]string{"--config", path, "import"}, nil, &out, &errOut, false)
	if sameRoot && resolvedLower != resolvedUpper {
		if code != 2 || err == nil || out.Len() != 0 {
			t.Fatalf("import: code=%d err=%v stdout=%q stderr=%q", code, err, out.String(), errOut.String())
		}
		if _, err := os.Lstat(filepath.Join(dir, "history.db")); !os.IsNotExist(err) {
			t.Fatalf("database should remain absent: %v", err)
		}
		return
	}
	if code != 0 || err != nil {
		t.Fatalf("import: code=%d err=%v stdout=%q stderr=%q", code, err, out.String(), errOut.String())
	}
	wantInputs := 2
	if sameRoot {
		wantInputs = 1
	}
	cfg, err := loadConfig(path)
	if err != nil || len(cfg.Inputs) != wantInputs {
		t.Fatalf("inputs=%+v want=%d err=%v", cfg.Inputs, wantInputs, err)
	}
}

func TestConfiguredImportConfigAndDatabaseIdentity(t *testing.T) {
	for _, name := range []string{"Profile.toml", "profile.toml", "hardlink.toml"} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "Profile.toml")
			db := filepath.Join(dir, name)
			body := []byte("db = '" + name + "'\n[[inputs]]\nsource = 'codex'\nroot = 'logs'\n")
			if err := os.WriteFile(path, body, 0o600); err != nil {
				t.Fatal(err)
			}
			if name == "hardlink.toml" {
				if err := os.Link(path, db); err != nil {
					t.Fatal(err)
				}
			}
			_, statErr := os.Stat(db)
			if statErr != nil && !os.IsNotExist(statErr) {
				t.Fatal(statErr)
			}
			var out, errOut bytes.Buffer
			code, err := runCommand([]string{"--config", path, "import"}, nil, &out, &errOut, false)
			if statErr == nil {
				if code != 2 || err == nil || out.Len() != 0 {
					t.Fatalf("import: code=%d err=%v stdout=%q stderr=%q", code, err, out.String(), errOut.String())
				}
			} else if code != 0 || err != nil {
				t.Fatalf("import distinct DB path: code=%d err=%v stdout=%q stderr=%q", code, err, out.String(), errOut.String())
			}
			data, err := os.ReadFile(path)
			if err != nil || !bytes.Equal(data, body) {
				t.Fatalf("config contents changed: %q, %v", data, err)
			}
		})
	}
}

func TestConfigInitConfigAndDatabaseNamesDifferingInCase(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "probe"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	_, statErr := os.Stat(filepath.Join(dir, "PROBE"))
	if statErr != nil && !os.IsNotExist(statErr) {
		t.Fatal(statErr)
	}
	destination := filepath.Join(dir, "new-config", "Profile.toml")
	db := filepath.Join(filepath.Dir(destination), "profile.toml")
	var out, errOut bytes.Buffer
	code, err := runCommand([]string{"config", "init", "--output", destination, "--db", "profile.toml"}, nil, &out, &errOut, false)
	if statErr == nil {
		if code != 2 || err != nil || out.Len() != 0 || errOut.Len() == 0 {
			t.Fatalf("init: code=%d err=%v stdout=%q stderr=%q", code, err, out.String(), errOut.String())
		}
		if _, err := os.Lstat(destination); !os.IsNotExist(err) {
			t.Fatalf("config file should remain absent: %v", err)
		}
	} else {
		if code != 0 || err != nil || out.Len() == 0 || errOut.Len() != 0 {
			t.Fatalf("init distinct DB path: code=%d err=%v stdout=%q stderr=%q", code, err, out.String(), errOut.String())
		}
		if _, err := loadConfig(destination); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := os.Lstat(db); !os.IsNotExist(err) {
		t.Fatalf("database should remain absent: %v", err)
	}
}

func TestConfigInitNewParentAndDatabaseNamesDifferingInCase(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "PROBE"), 0o700); err != nil {
		t.Fatal(err)
	}
	_, statErr := os.Lstat(filepath.Join(dir, "probe"))
	if statErr != nil && !os.IsNotExist(statErr) {
		t.Fatal(statErr)
	}

	destination := filepath.Join(dir, "NewParent", "config.toml")
	db := filepath.Join(dir, "newparent")
	var out, errOut bytes.Buffer
	code, err := runCommand([]string{"config", "init", "--output", destination, "--db", db}, nil, &out, &errOut, false)
	if statErr == nil {
		if code != 2 || err != nil || out.Len() != 0 || errOut.Len() == 0 {
			t.Fatalf("init: code=%d err=%v stdout=%q stderr=%q", code, err, out.String(), errOut.String())
		}
		if _, err := os.Lstat(destination); !os.IsNotExist(err) {
			t.Fatalf("config file should remain absent: %v", err)
		}
		return
	}
	if code != 0 || err != nil || out.Len() == 0 || errOut.Len() != 0 {
		t.Fatalf("init distinct DB path: code=%d err=%v stdout=%q stderr=%q", code, err, out.String(), errOut.String())
	}
	if _, err := loadConfig(destination); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(db); !os.IsNotExist(err) {
		t.Fatalf("database should remain absent: %v", err)
	}
}

func TestConfigInitNamedArbitraryOutputAndNoDatabase(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	destination := filepath.Join(home, "custom", "profile.toml")
	var out, errOut bytes.Buffer
	code, err := configInitCmd([]string{"work", "--output", destination}, &out, &errOut)
	if err != nil || code != 0 {
		t.Fatalf("code=%d err=%v stderr=%s", code, err, errOut.String())
	}
	canonicalHome, err := filepath.EvalSymlinks(home)
	if err != nil {
		t.Fatal(err)
	}
	if out.String() != filepath.Join(canonicalHome, "custom", "profile.toml")+"\n" {
		t.Fatalf("stdout=%q", out.String())
	}
	c, err := loadConfig(destination)
	if err != nil {
		t.Fatal(err)
	}
	if c.DB != filepath.Join(canonicalHome, ".somniloq", "work.db") || len(c.Inputs) != 3 {
		t.Fatalf("config=%+v", c)
	}
	if _, err := os.Stat(filepath.Join(home, ".somniloq")); !os.IsNotExist(err) {
		t.Fatalf("init created DB parent: %v", err)
	}
	if c.Inputs[0].Name != "Claude" || c.Inputs[1].Name != "Codex" || c.Inputs[2].Name != "Cursor" {
		t.Fatalf("default names = %+v", c.Inputs)
	}
}

func TestConfigInitExclusiveDestinations(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	for _, kind := range []string{"file", "directory", "symlink", "dangling symlink"} {
		t.Run(kind, func(t *testing.T) {
			dir := t.TempDir()
			destination := filepath.Join(dir, "config.toml")
			target := filepath.Join(dir, "target")
			switch kind {
			case "file":
				if err := os.WriteFile(destination, []byte("keep"), 0o600); err != nil {
					t.Fatal(err)
				}
			case "directory":
				if err := os.Mkdir(destination, 0o700); err != nil {
					t.Fatal(err)
				}
			case "symlink":
				if err := os.WriteFile(target, []byte("keep"), 0o600); err != nil {
					t.Fatal(err)
				}
				fallthrough
			case "dangling symlink":
				if err := os.Symlink(target, destination); err != nil {
					t.Fatal(err)
				}
			}
			var out, errOut bytes.Buffer
			code, err := configInitCmd([]string{"--output", destination}, &out, &errOut)
			if err != nil || code != 2 || out.Len() != 0 {
				t.Fatalf("code=%d err=%v stdout=%q", code, err, out.String())
			}
			if kind == "file" || kind == "symlink" {
				data, err := os.ReadFile(destination)
				if err != nil || string(data) != "keep" {
					t.Fatalf("contents changed: %s, %v", data, err)
				}
			}
			if kind == "dangling symlink" {
				if _, err := os.Stat(target); !os.IsNotExist(err) {
					t.Fatalf("dangling target created: %v", err)
				}
			}
		})
	}
}

func TestConfigInitDefaultAndExplicitDatabase(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	var out, errOut bytes.Buffer
	code, err := configInitCmd([]string{"--db", "custom.db"}, &out, &errOut)
	if err != nil || code != 0 {
		t.Fatalf("code=%d err=%v", code, err)
	}
	c, err := loadConfig("default")
	if err != nil {
		t.Fatal(err)
	}
	if c.DB != filepath.Join(filepath.Dir(c.Path), "custom.db") {
		t.Fatalf("db=%q", c.DB)
	}
	if _, err := os.Stat(c.DB); !os.IsNotExist(err) {
		t.Fatalf("DB created: %v", err)
	}
	for _, args := range [][]string{{"bad.name"}, {"one", "two"}, {"--unknown"}} {
		code, err := configInitCmd(args, &bytes.Buffer{}, &bytes.Buffer{})
		if err != nil || code != 2 {
			t.Fatalf("args=%v code=%d err=%v", args, code, err)
		}
	}
}

func TestLoadConfigLiteralPathAndHomeExpansion(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("CONFIG_ROOT", "expanded")
	path := writeConfigFixture(t, home, "db = '~/missing/history.db'\n[[inputs]]\nsource = 'codex'\nroot = '~'\n[[inputs]]\nsource = 'codex'\nroot = '~other'\n[[inputs]]\nsource = 'codex'\nroot = '$CONFIG_ROOT'\n")
	c, err := loadConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	realHome, err := filepath.EvalSymlinks(home)
	if err != nil {
		t.Fatal(err)
	}
	if c.DB != filepath.Join(realHome, "missing", "history.db") || c.Inputs[0].Root != realHome || c.Inputs[1].Root != filepath.Join(realHome, "~other") || c.Inputs[2].Root != filepath.Join(realHome, "$CONFIG_ROOT") {
		t.Fatalf("config = %+v", c)
	}
	// Relative config paths use cwd, while their contents use the config parent.
	t.Chdir(home)
	if _, err := loadConfig("./config.toml"); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(path, filepath.Join(home, "bare")); err != nil {
		t.Fatal(err)
	}
	if _, err := loadConfig("./bare"); err != nil {
		t.Fatal(err)
	}
	if _, err := loadConfig("bare"); err == nil {
		t.Fatal("bare should resolve a config name, not a cwd file")
	}
	if err := os.Symlink(filepath.Join(home, "missing"), filepath.Join(home, "dangling.toml")); err != nil {
		t.Fatal(err)
	}
	if _, err := loadConfig("./dangling.toml"); err == nil || !strings.Contains(err.Error(), configSetupHint) {
		t.Fatalf("missing symlink error = %v", err)
	}
}

func TestLoadConfigMissingSuffixBelowSymlinkParent(t *testing.T) {
	dir := t.TempDir()
	real := filepath.Join(dir, "real")
	if err := os.Mkdir(real, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("real", filepath.Join(dir, "alias")); err != nil {
		t.Fatal(err)
	}
	path := writeConfigFixture(t, dir, "db = 'alias/missing/db.sqlite'\n[[inputs]]\nsource = 'cursor-agent'\nroot = 'alias/missing/logs'\n")
	c, err := loadConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	real, err = filepath.EvalSymlinks(real)
	if err != nil {
		t.Fatal(err)
	}
	if c.DB != filepath.Join(real, "missing", "db.sqlite") || c.Inputs[0].Root != filepath.Join(real, "missing", "logs") {
		t.Fatalf("config = %+v", c)
	}
	if _, err := os.Stat(filepath.Join(real, "missing")); !os.IsNotExist(err) {
		t.Fatalf("load created missing suffix: %v", err)
	}
}

func TestConfigReadFailureExitsOneAndInvalidConfigExitsTwo(t *testing.T) {
	dir := t.TempDir()
	invalid := writeConfigFixture(t, dir, "db = ''\n")
	for _, tt := range []struct {
		name   string
		config string
		want   int
	}{
		{"unreadable directory", dir, 1},
		{"invalid settings", invalid, 2},
		{"missing file", filepath.Join(dir, "missing.toml"), 2},
	} {
		for _, args := range [][]string{{"import", "--yes"}, {"show", "x"}, {"search", "x"}, {"projects"}} {
			t.Run(tt.name+"/"+args[0], func(t *testing.T) {
				var out, errOut bytes.Buffer
				code, err := runCommand(append([]string{"--config", tt.config}, args...), strings.NewReader(""), &out, &errOut, false)
				if code != tt.want || err == nil || out.Len() != 0 {
					t.Fatalf("code=%d err=%v stdout=%q, want code %d with an error and no stdout", code, err, out.String(), tt.want)
				}
			})
		}
	}
}

func TestConfigInitPreservesExistingConfigAndDatabase(t *testing.T) {
	for _, tt := range []struct {
		explicitDB bool
		existing   string
	}{
		{false, "config"},
		{false, "database"},
		{true, "database"},
	} {
		t.Run(fmt.Sprintf("explicit=%t/%s", tt.explicitDB, tt.existing), func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("HOME", home)
			dir := filepath.Join(home, ".somniloq", "config")
			if err := os.MkdirAll(dir, 0o700); err != nil {
				t.Fatal(err)
			}
			configPath := filepath.Join(dir, "work.toml")
			dbPath := filepath.Join(home, ".somniloq", "work.db")
			args := []string{"work"}
			if tt.explicitDB {
				dbPath = filepath.Join(dir, "custom.db")
				args = append(args, "--db", "custom.db")
			}
			existingPath := dbPath
			if tt.existing == "config" {
				existingPath = configPath
			}
			if err := os.WriteFile(existingPath, []byte("keep "+existingPath), 0o600); err != nil {
				t.Fatal(err)
			}
			var out, errOut bytes.Buffer
			code, err := configInitCmd(args, &out, &errOut)
			if code != 2 || err != nil || out.Len() != 0 || !strings.Contains(errOut.String(), "already exists") {
				t.Fatalf("init: %d %v %q %q", code, err, out.String(), errOut.String())
			}
			data, err := os.ReadFile(existingPath)
			if err != nil || string(data) != "keep "+existingPath {
				t.Fatalf("modified %s: %q %v", existingPath, data, err)
			}
			if tt.existing == "database" {
				if _, err := os.Lstat(configPath); !os.IsNotExist(err) {
					t.Fatalf("created config: %v", err)
				}
			}
		})
	}
}

func TestConfigInitDatabaseEntriesAndPathBase(t *testing.T) {
	for _, kind := range []string{"file", "directory", "symlink", "dangling symlink", "home"} {
		t.Run(kind, func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("HOME", home)
			// The command cwd differs from the output parent, which itself is a symlink.
			t.Chdir(t.TempDir())
			real := filepath.Join(home, "real")
			if err := os.Mkdir(real, 0o700); err != nil {
				t.Fatal(err)
			}
			alias := filepath.Join(home, "alias")
			if err := os.Symlink(real, alias); err != nil {
				t.Fatal(err)
			}
			dbPath := filepath.Join(real, "history.db")
			argument := "history.db"
			target := filepath.Join(real, "target")
			switch kind {
			case "home":
				argument = "~/real/history.db"
				fallthrough
			case "file":
				if err := os.WriteFile(dbPath, []byte("keep"), 0o600); err != nil {
					t.Fatal(err)
				}
			case "directory":
				if err := os.Mkdir(dbPath, 0o700); err != nil {
					t.Fatal(err)
				}
			case "symlink":
				if err := os.WriteFile(target, []byte("keep"), 0o600); err != nil {
					t.Fatal(err)
				}
				fallthrough
			case "dangling symlink":
				if err := os.Symlink(target, dbPath); err != nil {
					t.Fatal(err)
				}
			}
			destination := filepath.Join(alias, "profile.toml")
			var out, errOut bytes.Buffer
			code, err := configInitCmd([]string{"--output", destination, "--db", argument}, &out, &errOut)
			if code != 2 || err != nil || out.Len() != 0 || !strings.Contains(errOut.String(), "database destination already exists") {
				t.Fatalf("init: %d %v %q %q", code, err, out.String(), errOut.String())
			}
			if _, err := os.Lstat(destination); !os.IsNotExist(err) {
				t.Fatalf("created config: %v", err)
			}
			if kind == "file" || kind == "symlink" || kind == "home" {
				data, err := os.ReadFile(dbPath)
				if err != nil || string(data) != "keep" {
					t.Fatalf("changed database: %q %v", data, err)
				}
			}
			if kind == "dangling symlink" {
				if link, err := os.Readlink(dbPath); err != nil || link != target {
					t.Fatalf("changed symlink: %q %v", link, err)
				}
				if _, err := os.Stat(target); !os.IsNotExist(err) {
					t.Fatalf("created target: %v", err)
				}
			}
		})
	}
}

func TestConfigInitOverlappingPaths(t *testing.T) {
	for _, tc := range []struct {
		name   string
		output string
		db     string
	}{
		{"absolute same path", "new/profile.toml", "new/profile.toml"},
		{"relative same path", "new/profile.toml", "./profile.toml"},
		{"absolute parent", "new/profile.toml", "new"},
		{"relative ancestor", "new/nested/profile.toml", ".."},
		{"absolute descendant", "new/profile.toml", "new/profile.toml/history.db"},
		{"relative descendant", "new/profile.toml", "profile.toml/history.db"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			destination := filepath.Join(dir, tc.output)
			db := tc.db
			if strings.HasPrefix(tc.name, "absolute") {
				db = filepath.Join(dir, db)
			}
			var out, errOut bytes.Buffer
			code, err := configInitCmd([]string{"--output", destination, "--db", db}, &out, &errOut)
			if code != 2 || err != nil || out.Len() != 0 || !strings.Contains(errOut.String(), "database destination overlaps config path") {
				t.Fatalf("init: %d %v %q %q", code, err, out.String(), errOut.String())
			}
			entries, err := os.ReadDir(dir)
			if err != nil || len(entries) != 0 {
				t.Fatalf("created entries: %v, %v", entries, err)
			}
		})
	}
}

func TestConfigInitOverlapThroughParentSymlink(t *testing.T) {
	dir := t.TempDir()
	real := filepath.Join(dir, "real")
	if err := os.Mkdir(real, 0o700); err != nil {
		t.Fatal(err)
	}
	alias := filepath.Join(dir, "alias")
	if err := os.Symlink(real, alias); err != nil {
		t.Fatal(err)
	}
	destination := filepath.Join(alias, "new", "profile.toml")
	db := filepath.Join(real, "new", "profile.toml")
	var out, errOut bytes.Buffer
	code, err := configInitCmd([]string{"--output", destination, "--db", db}, &out, &errOut)
	if code != 2 || err != nil || out.Len() != 0 || !strings.Contains(errOut.String(), "database destination overlaps config path") {
		t.Fatalf("init: %d %v %q %q", code, err, out.String(), errOut.String())
	}
	entries, err := os.ReadDir(real)
	if err != nil || len(entries) != 0 {
		t.Fatalf("created entries: %v, %v", entries, err)
	}
}

func TestConfigInitDatabaseResolvesParentAfterSymlink(t *testing.T) {
	for _, kind := range []string{"existing file", "dangling symlink", "overlap"} {
		t.Run(kind, func(t *testing.T) {
			dir, real := configParentSymlink(t)
			destination := filepath.Join(real, "profile.toml")
			db := dir + "/link/../history.db"
			want := "database destination already exists"
			switch kind {
			case "existing file":
				if err := os.WriteFile(filepath.Join(real, "history.db"), []byte("keep"), 0o600); err != nil {
					t.Fatal(err)
				}
			case "dangling symlink":
				destination = filepath.Join(dir, "profile.toml")
				db = "link/../history.db"
				if err := os.Symlink("missing.db", filepath.Join(real, "history.db")); err != nil {
					t.Fatal(err)
				}
			case "overlap":
				t.Setenv("HOME", dir)
				db = "~/link/../profile.toml"
				want = "database destination overlaps config path"
			}
			var out, errOut bytes.Buffer
			code, err := configInitCmd([]string{"--output", destination, "--db", db}, &out, &errOut)
			if code != 2 || err != nil || out.Len() != 0 || !strings.Contains(errOut.String(), want) {
				t.Errorf("init: code=%d err=%v stdout=%q stderr=%q, want %q", code, err, out.String(), errOut.String(), want)
			}
			if _, err := os.Lstat(destination); !os.IsNotExist(err) {
				t.Errorf("config should remain absent: %v", err)
			}
		})
	}
}

func TestConfigInitDatabaseKeepsLiteralTildeInRelativePaths(t *testing.T) {
	for _, tc := range []struct {
		db          string
		destination string
		existingDB  string
		want        string
	}{
		{"./~/existing.db", "profile.toml", "~/existing.db", "database destination already exists"},
		{"../~/overlap.toml", "~/overlap.toml", "", "database destination overlaps config path"},
	} {
		t.Run(tc.db, func(t *testing.T) {
			t.Setenv("HOME", t.TempDir())
			dir := t.TempDir()
			if err := os.Mkdir(filepath.Join(dir, "~"), 0o700); err != nil {
				t.Fatal(err)
			}
			if tc.existingDB != "" {
				if err := os.WriteFile(filepath.Join(dir, tc.existingDB), []byte("keep"), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			destination := filepath.Join(dir, tc.destination)
			var out, errOut bytes.Buffer
			code, err := configInitCmd([]string{"--output", destination, "--db", tc.db}, &out, &errOut)
			if code != 2 || err != nil || out.Len() != 0 || !strings.Contains(errOut.String(), tc.want) {
				t.Errorf("init: code=%d err=%v stdout=%q stderr=%q, want %q", code, err, out.String(), errOut.String(), tc.want)
			}
			if _, err := os.Lstat(destination); !os.IsNotExist(err) {
				t.Errorf("config should remain absent: %v", err)
			}
		})
	}
}

func TestConfigInitDatabaseCanTraversePlannedConfigParent(t *testing.T) {
	for _, kind := range []string{"relative", "absolute", "absolute with different case", "home", "planned parent then symlink"} {
		for _, exists := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/existing_db=%t", kind, exists), func(t *testing.T) {
				home := t.TempDir()
				t.Setenv("HOME", home)
				dbDir := home
				destination := filepath.Join(home, "profile", "example.toml")
				dbArg := "../history.db"
				switch kind {
				case "absolute":
					dbArg = home + "/profile/../history.db"
				case "absolute with different case":
					dbArg = home + "/PROFILE/../history.db"
				case "home":
					dbArg = "~/profile/../history.db"
				case "planned parent then symlink":
					dbDir = filepath.Join(home, "real")
					if err := os.MkdirAll(filepath.Join(dbDir, "inner"), 0o700); err != nil {
						t.Fatal(err)
					}
					if err := os.Symlink("real/inner", filepath.Join(home, "link")); err != nil {
						t.Fatal(err)
					}
					dbArg = "~/profile/../link/../history.db"
				}
				database := filepath.Join(dbDir, "history.db")
				if exists {
					if err := os.WriteFile(database, []byte("keep"), 0o600); err != nil {
						t.Fatal(err)
					}
				}
				var out, errOut bytes.Buffer
				code, err := configInitCmd([]string{"--output", destination, "--db", dbArg}, &out, &errOut)
				if exists {
					if code != 2 || err != nil || out.Len() != 0 || !strings.Contains(errOut.String(), "database destination already exists") {
						t.Fatalf("init: code=%d err=%v stdout=%q stderr=%q, want existing DB refusal", code, err, out.String(), errOut.String())
					}
					if _, err := os.Lstat(filepath.Dir(destination)); !os.IsNotExist(err) {
						t.Fatalf("config parent should remain absent: %v", err)
					}
					return
				}
				if code != 0 || err != nil || errOut.Len() != 0 {
					t.Fatalf("init: code=%d err=%v stdout=%q stderr=%q", code, err, out.String(), errOut.String())
				}
				cfg, err := loadConfig(destination)
				if err != nil {
					t.Fatal(err)
				}
				canonicalDBDir, err := filepath.EvalSymlinks(dbDir)
				if err != nil {
					t.Fatal(err)
				}
				if want := filepath.Join(canonicalDBDir, "history.db"); cfg.DB != want {
					t.Errorf("db = %q, want %q", cfg.DB, want)
				}
				if _, err := os.Lstat(database); !os.IsNotExist(err) {
					t.Errorf("database should remain absent: %v", err)
				}
			})
		}
	}
}

func TestConfigInitDatabasePathWithTrailingDirectoryComponents(t *testing.T) {
	for _, suffix := range []string{"/", "/."} {
		t.Run(suffix, func(t *testing.T) {
			dir := t.TempDir()
			t.Setenv("HOME", dir)
			database := filepath.Join(dir, "history.db")
			destination := filepath.Join(dir, "config.toml")
			var out, errOut bytes.Buffer
			code, err := configInitCmd([]string{"--output", destination, "--db", database + suffix}, &out, &errOut)
			if code != 0 || err != nil || errOut.Len() != 0 {
				t.Fatalf("init: code=%d err=%v stdout=%q stderr=%q", code, err, out.String(), errOut.String())
			}
			before, err := loadConfig(destination)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(database, []byte("db"), 0o600); err != nil {
				t.Fatal(err)
			}
			after, err := loadConfig(destination)
			if err != nil {
				t.Fatal(err)
			}
			want, err := filepath.EvalSymlinks(database)
			if err != nil {
				t.Fatal(err)
			}
			if before.DB != want || after.DB != want {
				t.Errorf("db before creation = %q, after = %q, want %q", before.DB, after.DB, want)
			}
		})
	}
}

func TestConfigInitDatabasePathCanCancelComponentsThatBecomeFiles(t *testing.T) {
	for _, tc := range []struct{ path, want string }{
		{"/config.toml/../history.db", "/history.db"},
		{"/history.db/../history.db", "/history.db"},
		{"config.toml/../history.db", "history.db"},
		{"~/history.db/../history.db", "~/history.db"},
	} {
		t.Run(tc.path, func(t *testing.T) {
			dir := t.TempDir()
			t.Setenv("HOME", dir)
			canonicalDir, err := filepath.EvalSymlinks(dir)
			if err != nil {
				t.Fatal(err)
			}
			dbArg, expectedSetting := tc.path, tc.want
			if strings.HasPrefix(dbArg, "/") {
				dbArg, expectedSetting = canonicalDir+dbArg, canonicalDir+expectedSetting
			}
			database := filepath.Join(canonicalDir, "history.db")
			destination := filepath.Join(canonicalDir, "config.toml")
			var out, errOut bytes.Buffer
			code, err := configInitCmd([]string{"--output", destination, "--db", dbArg}, &out, &errOut)
			if code != 0 || err != nil || errOut.Len() != 0 {
				t.Fatalf("init: code=%d err=%v stdout=%q stderr=%q", code, err, out.String(), errOut.String())
			}
			data, err := os.ReadFile(destination)
			if err != nil {
				t.Fatal(err)
			}
			var raw tomlConfig
			if err := toml.Unmarshal(data, &raw); err != nil || raw.DB != expectedSetting {
				t.Errorf("config DB=%q err=%v, want %q", raw.DB, err, expectedSetting)
			}
			before, err := loadConfig(destination)
			if err != nil || before.DB != database {
				t.Errorf("db before creation=%q err=%v, want %q", before.DB, err, database)
			}
			if err := os.WriteFile(database, []byte("db"), 0o600); err != nil {
				t.Fatal(err)
			}
			after, err := loadConfig(destination)
			if err != nil || after.DB != database {
				t.Errorf("db after creation=%q err=%v, want %q", after.DB, err, database)
			}
		})
	}
}

func TestConfigInitResolvesParentAfterSymlink(t *testing.T) {
	dir, real := configParentSymlink(t)
	t.Setenv("HOME", dir)
	t.Chdir(dir)
	canonicalReal, err := filepath.EvalSymlinks(real)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		path string
		leaf string
	}{
		{dir + "/link/../absolute.toml", "absolute.toml"},
		{"link/../relative.toml", "relative.toml"},
		{"~/link/../new/home.toml", "new/home.toml"},
		{dir + "/link/../missing/../normalized.toml", "normalized.toml"},
	} {
		var out, errOut bytes.Buffer
		code, err := configInitCmd([]string{"--output", tc.path, "--db", "history.db"}, &out, &errOut)
		want := filepath.Join(canonicalReal, tc.leaf)
		if code != 0 || err != nil || out.String() != want+"\n" || errOut.Len() != 0 {
			t.Errorf("init %q: code=%d err=%v stdout=%q stderr=%q, want %q", tc.path, code, err, out.String(), errOut.String(), want)
		}
		if c, err := loadConfig(want); err != nil || c.DB != filepath.Join(filepath.Dir(want), "history.db") {
			t.Errorf("loadConfig(%q) = %+v, %v", want, c, err)
		}
		if _, err := os.Lstat(filepath.Join(dir, tc.leaf)); !os.IsNotExist(err) {
			t.Errorf("lexical destination %q should remain absent: %v", tc.leaf, err)
		}
	}
	if _, err := os.Lstat(filepath.Join(real, "missing")); !os.IsNotExist(err) {
		t.Errorf("canceled directory should remain absent: %v", err)
	}
}

func TestConfigInitRefusesDanglingSymlinkAfterParentReference(t *testing.T) {
	dir, real := configParentSymlink(t)
	destination := filepath.Join(real, "profile.toml")
	const target = "missing.toml"
	if err := os.Symlink(target, destination); err != nil {
		t.Fatal(err)
	}
	var out, errOut bytes.Buffer
	code, err := configInitCmd([]string{"--output", dir + "/link/../profile.toml", "--db", "history.db"}, &out, &errOut)
	if code != 2 || err != nil || out.Len() != 0 || !strings.Contains(errOut.String(), "config destination already exists") {
		t.Errorf("init: code=%d err=%v stdout=%q stderr=%q", code, err, out.String(), errOut.String())
	}
	if got, err := os.Readlink(destination); err != nil || got != target {
		t.Errorf("destination link = %q, %v, want %q", got, err, target)
	}
	for _, path := range []string{filepath.Join(real, target), filepath.Join(dir, "profile.toml")} {
		if _, err := os.Lstat(path); !os.IsNotExist(err) {
			t.Errorf("%q should remain absent: %v", path, err)
		}
	}
}

func TestConfigInitRejectsDanglingOutputDirectory(t *testing.T) {
	dir, real := configParentSymlink(t)
	if err := os.Symlink("missing", filepath.Join(real, "dangling")); err != nil {
		t.Fatal(err)
	}
	var out, errOut bytes.Buffer
	code, err := configInitCmd([]string{"--output", dir + "/link/../dangling/profile.toml", "--db", "history.db"}, &out, &errOut)
	if code != 1 || !os.IsNotExist(err) || out.Len() != 0 {
		t.Errorf("init: code=%d err=%v stdout=%q stderr=%q, want missing directory", code, err, out.String(), errOut.String())
	}
	for _, name := range []string{"profile.toml", "missing"} {
		if _, err := os.Lstat(filepath.Join(real, name)); !os.IsNotExist(err) {
			t.Errorf("%q should remain absent: %v", name, err)
		}
	}
}

func TestConfigInitDatabaseCanCancelMissingDirectoryBeforeParentReference(t *testing.T) {
	dir := t.TempDir()
	destination := filepath.Join(dir, "planned", "profile.toml")
	database := dir + "/planned/unplanned/../../history.db"
	var out, errOut bytes.Buffer
	code, err := configInitCmd([]string{"--output", destination, "--db", database}, &out, &errOut)
	if code != 0 || err != nil || errOut.Len() != 0 {
		t.Fatalf("init: code=%d err=%v stdout=%q stderr=%q", code, err, out.String(), errOut.String())
	}
	cfg, err := loadConfig(destination)
	if err != nil {
		t.Fatal(err)
	}
	real, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(real, "history.db"); cfg.DB != want {
		t.Errorf("db = %q, want %q", cfg.DB, want)
	}
	if _, err := os.Lstat(filepath.Join(dir, "planned", "unplanned")); !os.IsNotExist(err) {
		t.Errorf("canceled directory should remain absent: %v", err)
	}
}

func TestConfigInitRejectsDirectoryComponentsWithoutCreatingParents(t *testing.T) {
	for _, tc := range []struct {
		name   string
		suffix string
		absent string
	}{
		{"dot", "new/.", "new"},
		{"dot_dot", "new/..", "new"},
		{"trailing_slash", "profile.toml/", "profile.toml"},
		{"trailing_slash_with_missing_parent", "new/profile.toml/", "new"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir, real := configParentSymlink(t)
			var out, errOut bytes.Buffer
			code, err := configInitCmd([]string{"--output", dir + "/link/../" + tc.suffix, "--db", filepath.Join(dir, "history.db")}, &out, &errOut)
			if code != 2 || err != nil || out.Len() != 0 || errOut.Len() == 0 {
				t.Errorf("init: code=%d err=%v stdout=%q stderr=%q", code, err, out.String(), errOut.String())
			}
			for _, base := range []string{dir, real} {
				path := filepath.Join(base, tc.absent)
				if _, err := os.Lstat(path); !os.IsNotExist(err) {
					t.Errorf("%q should remain absent: %v", path, err)
				}
			}
		})
	}
}

func TestConfigInitDistinctPaths(t *testing.T) {
	for _, db := range []string{"history.db", "../new"} {
		t.Run(db, func(t *testing.T) {
			dir := t.TempDir()
			destination := filepath.Join(dir, "new-config", "profile.toml")
			var out, errOut bytes.Buffer
			code, err := configInitCmd([]string{"--output", destination, "--db", db}, &out, &errOut)
			if code != 0 || err != nil || errOut.Len() != 0 {
				t.Fatalf("init: %d %v %q %q", code, err, out.String(), errOut.String())
			}
			config, err := loadConfig(destination)
			if err != nil {
				t.Fatal(err)
			}
			if out.String() != config.Path+"\n" {
				t.Fatalf("stdout=%q config path=%q", out.String(), config.Path)
			}
			if _, err := os.Lstat(config.DB); !os.IsNotExist(err) {
				t.Fatalf("created DB: %v", err)
			}
			data, err := os.ReadFile(destination)
			if err != nil {
				t.Fatal(err)
			}
			var raw tomlConfig
			if err := toml.Unmarshal(data, &raw); err != nil || raw.DB != db {
				t.Fatalf("config DB=%q err=%v", raw.DB, err)
			}
		})
	}
}

func TestConfigInitRejectsArgumentsAfterLoneDash(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	destination := filepath.Join(t.TempDir(), "profile.toml")
	for _, args := range [][]string{{"-"}, {"-", "--help"}, {"-", "--output", destination}} {
		var out, errOut bytes.Buffer
		code, err := configInitCmd(args, &out, &errOut)
		if code != 2 || err != nil || out.Len() != 0 || !strings.Contains(errOut.String(), `unexpected argument "-"`) {
			t.Fatalf("%v: %d %v %q %q", args, code, err, out.String(), errOut.String())
		}
	}
	for _, path := range []string{filepath.Join(home, ".somniloq"), destination} {
		if _, err := os.Lstat(path); !os.IsNotExist(err) {
			t.Fatalf("created %s: %v", path, err)
		}
	}
}

func TestLoadConfigRejectsEmptyAliasNames(t *testing.T) {
	for name, aliases := range map[string]string{
		"empty old name":  "app = ['']\n",
		"blank old name":  "app = [' ']\n",
		"empty canonical": "'' = ['old']\n",
	} {
		t.Run(name, func(t *testing.T) {
			path := writeConfigFixture(t, t.TempDir(), minimalTOMLConfig+"[projectAliases]\n"+aliases)
			_, err := loadConfig(path)
			if err == nil || !strings.Contains(err.Error(), "projectAliases: empty name") {
				t.Fatalf("expected empty alias error, got %v", err)
			}
		})
	}
}

func TestLoadConfigRejectsCrossGroupAliasBasenames(t *testing.T) {
	for name, aliases := range map[string]string{
		"both canonical":                     "'/Users/test/app' = []\napp = []\n",
		"path canonical basename old":        "'/Users/test/app' = []\nz = ['app']\n",
		"path old basename canonical before": "app = []\nz = ['/Users/test/app']\n",
		"path old basename canonical after":  "a = ['/Users/test/app']\napp = []\n",
		"both old path before":               "a = ['/Users/test/app']\nz = ['app']\n",
		"both old path after":                "a = ['app']\nz = ['/Users/test/app']\n",
	} {
		t.Run(name, func(t *testing.T) {
			path := writeConfigFixture(t, t.TempDir(), minimalTOMLConfig+"[projectAliases]\n"+aliases)
			_, err := loadConfig(path)
			if err == nil || !strings.Contains(err.Error(), "projectAliases:") {
				t.Fatalf("expected alias conflict, got %v", err)
			}
		})
	}
}

func TestLoadedAliasProjectAggregation(t *testing.T) {
	for _, tc := range []struct {
		name    string
		aliases string
		rows    []core.ProjectRow
		want    []projectDisplayRow
	}{
		{
			name:    "same group overlap",
			aliases: "app = ['/Users/test/app', 'app', '/archive/old']\n",
			rows:    []core.ProjectRow{{RepoPath: "/Users/test/app", SessionCount: 2}, {RepoPath: "/other/app", SessionCount: 3}, {RepoPath: "/archive/old", SessionCount: 4}},
			want:    []projectDisplayRow{{Project: "app", SessionCount: 9}},
		},
		{
			name:    "distinct full paths sharing basename",
			aliases: "'/Users/test/app' = []\nother = ['/other/app']\n",
			rows:    []core.ProjectRow{{RepoPath: "/Users/test/app", SessionCount: 2}, {RepoPath: "/other/app", SessionCount: 3}, {RepoPath: "/unaliased/app", SessionCount: 4}},
			want:    []projectDisplayRow{{Project: "/Users/test/app", SessionCount: 2}, {Project: "other", SessionCount: 3}, {Project: "/unaliased/app", SessionCount: 4}},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := writeConfigFixture(t, t.TempDir(), minimalTOMLConfig+"[projectAliases]\n"+tc.aliases)
			cfg, err := loadConfig(path)
			if err != nil {
				t.Fatal(err)
			}
			got := projectDisplayRows(tc.rows, false, cfg)
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("projects = %+v, want %+v", got, tc.want)
			}
		})
	}
}
