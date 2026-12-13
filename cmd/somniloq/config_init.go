package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/pelletier/go-toml/v2"
	"github.com/ryotapoi/somniloq/internal/core"
)

var defaultConfigInputs = []tomlInput{
	{Name: "Claude", Source: core.SourceClaudeCode.CLIName(), Root: "~/.claude/projects"},
	{Name: "Codex", Source: core.SourceCodex.CLIName(), Root: "~/.codex/sessions"},
	{Name: "Cursor", Source: core.SourceCursorAgent.CLIName(), Root: "~/.cursor/projects"},
}

func newConfigInitFlagSet() (*flag.FlagSet, *string, *string) {
	fs := flag.NewFlagSet("config init", flag.ContinueOnError)
	output := fs.String("output", "", "configuration destination")
	db := fs.String("db", "", "database path")
	return fs, output, db
}

func configInitCmd(args []string, out, errOut io.Writer) (int, error) {
	fs, output, db := newConfigInitFlagSet()
	fs.SetOutput(errOut)
	fs.Usage = func() {
		fmt.Fprintln(errOut, `Create a TOML configuration only when both the config and database paths are absent.

Usage:
  somniloq config init [NAME] [--output PATH] [--db PATH]

NAME defaults to default. Existing files, directories, and symlinks are refused.
The database must not refer to the config file or one of its parent directories.
Only the configuration is created; the database is not opened.

Flags:`)
		fs.PrintDefaults()
	}
	// flag accepts options before positional arguments; init also accepts NAME first.
	var flags, names []string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			names = append(names, args[i+1:]...)
			break
		}
		if strings.HasPrefix(arg, "-") {
			flags = append(flags, arg)
			if arg == "--output" || arg == "-output" || arg == "--db" || arg == "-db" {
				if i+1 < len(args) {
					i++
					flags = append(flags, args[i])
				}
			}
		} else {
			names = append(names, arg)
		}
	}
	if err := fs.Parse(flags); err != nil {
		if err == flag.ErrHelp {
			return 0, nil
		}
		return 2, nil
	}
	// flag stops at a lone "-"; refuse the remainder instead of ignoring it.
	if fs.NArg() > 0 {
		fmt.Fprintf(errOut, "config init: unexpected argument %q\n", fs.Arg(0))
		return 2, nil
	}
	name := "default"
	if len(names) > 1 {
		fmt.Fprintln(errOut, "config init accepts at most one NAME")
		return 2, nil
	}
	if len(names) == 1 {
		name = names[0]
	}
	if !configNamePattern.MatchString(name) {
		fmt.Fprintln(errOut, "invalid config NAME (use letters, digits, underscore, or hyphen)")
		return 2, nil
	}
	destination := *output
	if destination == "" {
		var err error
		destination, err = configLocation(name)
		if err != nil {
			return 1, err
		}
	}
	destination, err := core.AbsolutePath(destination, "")
	if err != nil {
		return 1, err
	}
	// Keep the final component intact so exclusive creation rejects dangling symlinks.
	directory, filename := filepath.Split(destination)
	switch filename {
	case "", ".", "..":
		fmt.Fprintf(errOut, "config destination must end with a filename: %s\n", destination)
		return 2, nil
	}
	parent, err := core.CanonicalPath(directory, "")
	if err != nil {
		return 1, err
	}
	destination = filepath.Join(parent, filename)
	dbPath := *db
	if dbPath == "" {
		dbPath = "~/.somniloq/" + name + ".db"
	}
	absoluteDB, err := core.AbsolutePath(dbPath, parent)
	if err != nil {
		return 1, err
	}
	resolvedDB, err := configDatabaseDestination(absoluteDB)
	if err != nil {
		return 1, fmt.Errorf("resolve database destination: %w", err)
	}
	if strings.HasPrefix(resolvedDB, destination+string(filepath.Separator)) {
		fmt.Fprintf(errOut, "database destination overlaps config path: %s\n", resolvedDB)
		return 2, nil
	}
	for ancestor := destination; ; ancestor = filepath.Dir(ancestor) {
		if resolvedDB == ancestor {
			fmt.Fprintf(errOut, "database destination overlaps config path: %s\n", resolvedDB)
			return 2, nil
		}
		if ancestor == filepath.Dir(ancestor) {
			break
		}
	}
	checkDatabaseDestination := func() (int, error) {
		if _, err := os.Lstat(resolvedDB); err == nil {
			fmt.Fprintf(errOut, "database destination already exists: %s\n", resolvedDB)
			return 2, nil
		} else if !os.IsNotExist(err) {
			return 1, fmt.Errorf("check database destination: %w", err)
		}
		return 0, nil
	}
	if code, err := checkDatabaseDestination(); code != 0 {
		return code, err
	}
	if err := os.MkdirAll(parent, 0o700); err != nil {
		return 1, fmt.Errorf("create config directory: %w", err)
	}
	dbSetting, err := configDatabaseSetting(dbPath, absoluteDB, parent, resolvedDB)
	if err != nil {
		return 1, fmt.Errorf("prepare database setting: %w", err)
	}
	boundary := "00:00"
	data, err := toml.Marshal(tomlConfig{
		DB: dbSetting, DayBoundary: &boundary, ProjectAliases: map[string][]string{},
		Inputs: defaultConfigInputs,
	})
	if err != nil {
		return 1, err
	}
	if code, err := checkDatabaseDestination(); code != 0 {
		return code, err
	}
	configInfo, err := publishNewConfig(destination, resolvedDB, data)
	if os.IsExist(err) {
		fmt.Fprintf(errOut, "config destination already exists: %s\n", destination)
		return 2, nil
	}
	if err != nil {
		return 1, err
	}
	// The filesystem can resolve differently spelled names to the same entry after the link.
	overlap, err := configIsDatabase(configInfo, resolvedDB)
	if overlap || err != nil {
		if removeErr := os.Remove(destination); removeErr != nil {
			return 1, fmt.Errorf("remove rejected config: %w", removeErr)
		}
		if err != nil {
			return 1, err
		}
		fmt.Fprintf(errOut, "database destination overlaps config path: %s\n", resolvedDB)
		return 2, nil
	}
	if _, err := fmt.Fprintln(out, destination); err != nil {
		return 1, err
	}
	return 0, nil
}

func configDatabaseDestination(absolute string) (string, error) {
	separator := string(filepath.Separator)
	// Leave ordinary final components for Lstat, including dangling symlinks.
	directory, filename := filepath.Split(strings.TrimRight(filepath.FromSlash(absolute), separator))
	for filename == "." {
		directory, filename = filepath.Split(strings.TrimRight(directory, separator))
	}
	if filename == "" || filename == ".." {
		return core.CanonicalPath(absolute, "")
	}
	resolved, err := core.CanonicalPath(directory, "")
	if err != nil {
		return "", err
	}
	return filepath.Join(resolved, filename), nil
}

func configDatabaseSetting(path, absolute, parent, resolved string) (string, error) {
	separator := string(filepath.Separator)
	absolute = filepath.FromSlash(absolute) + separator
	parentReference := separator + ".."
	i := strings.LastIndex(absolute, parentReference+separator)
	if i < 0 {
		return path, nil
	}
	// A missing canceled component could become a file when config or DB is created.
	if _, err := os.Stat(absolute[:i+len(parentReference)]); err == nil {
		return path, nil
	} else if !os.IsNotExist(err) {
		return "", err
	}
	if filepath.IsAbs(path) {
		return resolved, nil
	}
	prefix := ""
	if path == "~" || strings.HasPrefix(path, "~/") {
		var err error
		parent, err = core.CanonicalPath("~", "")
		if err != nil {
			return "", err
		}
		prefix = "~/"
	}
	relative, err := filepath.Rel(parent, resolved)
	if err != nil {
		return resolved, nil
	}
	relative = filepath.ToSlash(relative)
	if prefix == "" && (relative == "~" || strings.HasPrefix(relative, "~/")) {
		prefix = "./"
	}
	return prefix + relative, nil
}

func publishNewConfig(destination, database string, data []byte) (os.FileInfo, error) {
	if _, err := os.Lstat(destination); err == nil {
		return nil, os.ErrExist
	} else if !os.IsNotExist(err) {
		return nil, fmt.Errorf("check config destination: %w", err)
	}

	file, err := os.CreateTemp(filepath.Dir(destination), configStagingPattern(destination, database))
	if err != nil {
		return nil, fmt.Errorf("stage config: %w", err)
	}
	defer os.Remove(file.Name())

	_, writeErr := file.Write(data)
	info, statErr := file.Stat()
	closeErr := file.Close()
	switch {
	case writeErr != nil:
		return nil, fmt.Errorf("write config: %w", writeErr)
	case statErr != nil:
		return nil, fmt.Errorf("stat config: %w", statErr)
	case closeErr != nil:
		return nil, fmt.Errorf("close config: %w", closeErr)
	}
	if err := os.Link(file.Name(), destination); err != nil {
		if os.IsExist(err) {
			return nil, err
		}
		return nil, fmt.Errorf("create config: %w", err)
	}
	return info, nil
}

func configStagingPattern(destination, database string) string {
	markers := 1
	for markers == strings.Count(filepath.Base(destination), "~") || markers == strings.Count(filepath.Base(database), "~") {
		markers++
	}
	return ".somniloq-config-" + strings.Repeat("~", markers) + "*"
}
