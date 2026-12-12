package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/mattn/go-isatty"
	"github.com/ryotapoi/somniloq/internal/core"
)

const configCommand = "config"

const topLevelUsage = `Session log viewer for Claude Code, Codex, and Cursor Agent

Usage:
  somniloq [flags] <command>

Commands:
  import    Import Claude Code, Codex, and Cursor Agent session logs from JSONL files
  show      Show original messages with filters and pagination
  search    List work groups or search original message occurrences
  projects  List projects
  config init Create a TOML configuration

Flags:
`

func main() {
	code, err := runCommand(os.Args[1:], os.Stdin, os.Stdout, os.Stderr, isatty.IsTerminal(os.Stdin.Fd()))
	if err != nil {

		fmt.Fprintf(os.Stderr, "error: %v\n", err)
	}
	os.Exit(code)
}

type missingReadDBError struct{ error }

func (e *missingReadDBError) Unwrap() error { return e.error }

func newRootFlagSet() (*flag.FlagSet, *string, *bool) {
	fs := flag.NewFlagSet("somniloq", flag.ContinueOnError)
	cfgValue := fs.String("config", "default", "TOML configuration name or path")
	version := fs.Bool("version", false, "print version and exit")
	return fs, cfgValue, version
}

func runCommand(args []string, in io.Reader, out, errOut io.Writer, isTTY bool) (code int, cmdErr error) {
	defer func() {
		var schemaError *core.SchemaError
		var missingDB *missingReadDBError
		if errors.As(cmdErr, &schemaError) || errors.As(cmdErr, &missingDB) {
			code = 2
		}
	}()
	fs, cfgValue, version := newRootFlagSet()
	fs.SetOutput(errOut)
	fs.Usage = func() { fmt.Fprint(errOut, topLevelUsage); fs.PrintDefaults() }
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0, nil
		}
		return 2, nil
	}
	if *version {
		if _, err := fmt.Fprintf(out, "somniloq version %s\n", getVersion()); err != nil {
			return 1, err
		}
		return 0, nil
	}
	args = fs.Args()
	if len(args) == 0 {
		fs.Usage()
		return 1, nil
	}
	command, commandArgs := args[0], args[1:]
	if command == configCommand {
		if len(commandArgs) > 0 {
			if run := configSubcommands[commandArgs[0]]; run != nil {
				return run(commandArgs[1:], out, errOut)
			}
		}
		return 2, fmt.Errorf("usage: somniloq config init [NAME] [--output PATH] [--db PATH]")
	}
	configured, known := configuredCommands[command]
	if !known {
		return 1, fmt.Errorf("unknown command: %s", command)
	}
	var err error
	commandArgs, err = extractCommandConfig(command, commandArgs, cfgValue)
	if err != nil {
		return 2, err
	}
	cfg := config{}
	if !isHelpRequest(command, commandArgs) {
		if *cfgValue == "" {
			return 2, fmt.Errorf("missing --config. Run somniloq config init, then use --config default.") //nolint:staticcheck // The CLI displays this error as complete sentences.
		}
		cfg, err = loadConfig(*cfgValue)
		if err != nil {
			var ioErr *ConfigIOError
			if errors.As(err, &ioErr) {
				return 1, err
			}
			return 2, err
		}
	}
	openReadDB := func() (*core.DB, error) {
		db, err := core.OpenDBRead(cfg.DB)
		if errors.Is(err, os.ErrNotExist) {
			return nil, &missingReadDBError{err}
		}
		return db, err
	}
	return configured.run(commandArgs, commandContext{config: cfg, openReadDB: openReadDB, in: in, out: out, errOut: errOut, isTTY: isTTY})
}

// Extract the common option without consuming command-specific values.
func extractCommandConfig(command string, args []string, value *string) ([]string, error) {
	commandFlags := configCommandFlagSet(command)
	result := make([]string, 0, len(args))
	for i := 0; i < len(args); i++ {
		if args[i] == "--" {
			result = append(result, args[i:]...)
			break
		}
		name, hasValue, ok := splitFlagArg(args[i])
		if ok && name == "config" {
			if hasValue {
				_, *value, _ = strings.Cut(args[i], "=")
			} else {
				i++
				if i == len(args) {
					return nil, fmt.Errorf("--config requires a value")
				}
				*value = args[i]
			}
			continue
		}
		result = append(result, args[i])
		if ok && !hasValue {
			if f := commandFlags.Lookup(name); f != nil && flagConsumesValue(f) && i+1 < len(args) {
				i++
				result = append(result, args[i])
			}
		}
	}
	return result, nil
}

func isHelpRequest(command string, args []string) bool {
	fs := configCommandFlagSet(command)
	if fs == nil {
		return false
	}

	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			return false
		}
		name, hasValue, ok := splitFlagArg(arg)
		if !ok {
			if command == "show" {
				continue
			}
			return false
		}
		if name == "h" || name == "help" {
			return true
		}
		f := fs.Lookup(name)
		if f == nil {
			return false
		}
		if flagConsumesValue(f) && !hasValue {
			i++
		}
	}
	return false
}

func splitFlagArg(arg string) (name string, hasValue bool, ok bool) {
	if strings.HasPrefix(arg, "--") {
		name = strings.TrimPrefix(arg, "--")
	} else if strings.HasPrefix(arg, "-") {
		name = strings.TrimPrefix(arg, "-")
	} else {
		return "", false, false
	}
	if name == "" {
		return "", false, false
	}
	name, _, hasValue = strings.Cut(name, "=")
	return name, hasValue, true
}

type commandContext struct {
	config      config
	openReadDB  func() (*core.DB, error)
	in          io.Reader
	out, errOut io.Writer
	isTTY       bool
}

type configuredCommand struct {
	flags func() *flag.FlagSet
	run   func([]string, commandContext) (int, error)
}

var configuredCommands = map[string]configuredCommand{
	"import": {
		flags: func() *flag.FlagSet {
			fs, _ := newImportFlagSet()
			return fs
		},
		run: func(args []string, ctx commandContext) (int, error) {
			return importConfiguredCmd(args, func(full bool) (*core.DB, error) { return openDB(ctx.config.DB, full) }, ctx.config, ctx.in, ctx.out, ctx.errOut, ctx.isTTY)
		},
	},
	"show": {
		flags: func() *flag.FlagSet {
			fs, _ := newShowFlagSet()
			return fs
		},
		run: func(args []string, ctx commandContext) (int, error) {
			return showCmd(args, ctx.openReadDB, ctx.config, ctx.out, ctx.errOut)
		},
	},
	"search": {
		flags: func() *flag.FlagSet {
			fs, _ := newSearchFlagSet()
			return fs
		},
		run: func(args []string, ctx commandContext) (int, error) {
			return searchCmd(args, ctx.openReadDB, ctx.config, ctx.out, ctx.errOut)
		},
	},
	"projects": {
		flags: func() *flag.FlagSet {
			fs, _ := newProjectsFlagSet()
			return fs
		},
		run: func(args []string, ctx commandContext) (int, error) {
			return projectsCmd(args, ctx.openReadDB, ctx.config, ctx.out, ctx.errOut)
		},
	},
}

var configSubcommands = map[string]func([]string, io.Writer, io.Writer) (int, error){
	"init": configInitCmd,
}

func configCommandFlagSet(command string) *flag.FlagSet {
	if entry, ok := configuredCommands[command]; ok {
		if entry.flags != nil {
			return entry.flags()
		}
		return flag.NewFlagSet(command, flag.ContinueOnError)
	}
	return nil
}

func flagConsumesValue(f *flag.Flag) bool {
	boolFlag, ok := f.Value.(interface{ IsBoolFlag() bool })
	return !ok || !boolFlag.IsBoolFlag()
}

func openDB(dbPath string, full bool) (*core.DB, error) {
	if err := os.MkdirAll(filepath.Dir(dbPath), 0o700); err != nil {
		return nil, fmt.Errorf("create db directory: %w", err)
	}
	open := core.OpenDBForImport
	if full {
		open = core.OpenDB
	}
	db, err := open(dbPath)
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}
	return db, nil
}
