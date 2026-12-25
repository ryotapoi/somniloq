package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
)

const dailyMessagesHelpExample = `Selected day's original messages (POSIX sh; requires jq):
  Selects all matching groups; explicit --limit caps the selection.
  members includes the full group, including root-only members; matchedMembers contains candidates.
  Full REFs contain no whitespace/glob characters. sort order becomes show's conversation order.
  The example stops with search's exit status if search fails.
  An empty selection skips show; the same period filters original messages.
sh <<'SH'
json=$(somniloq search --config default --since 2026-10-01 --until 2026-10-01 --format json) || exit
set -- $(printf '%s\n' "$json" | jq -r '.items[].members[]' | sort -u)
if [ "$#" -gt 0 ]; then
  somniloq show --config default "$@" --since 2026-10-01 --until 2026-10-01 --format json
fi
SH`

func setUsage(fs *flag.FlagSet, description, usage, details string) {
	fs.Usage = func() {
		fmt.Fprintf(fs.Output(), "%s\n\nUsage:\n  %s\n\nFlags:\n", description, usage)
		fmt.Fprintln(fs.Output(), "  -config NAME_OR_PATH\n    \tTOML configuration name or path (default: default)")
		fs.PrintDefaults()
		fmt.Fprintf(fs.Output(), "\n%s\n", details)
	}
}

var errEmptyFlagValue = errors.New("requires a non-empty value")

type nonEmptyFlagValue struct {
	flag.Value
	rejected *bool
}

func (v nonEmptyFlagValue) Set(value string) error {
	if value == "" {
		*v.rejected = true
		return errEmptyFlagValue
	}
	return v.Value.Set(value)
}

func parseFlags(fs *flag.FlagSet, errOut io.Writer, args []string, invalidCode int) (code int, ok bool) {
	fs.SetOutput(io.Discard)
	usage := fs.Usage
	originalValues := make(map[*flag.Flag]flag.Value)
	rejectedEmpty := false
	fs.VisitAll(func(f *flag.Flag) {
		if flagConsumesValue(f) {
			originalValues[f] = f.Value
			f.Value = nonEmptyFlagValue{Value: f.Value, rejected: &rejectedEmpty}
		}
	})
	fs.Usage = func() {}
	err := fs.Parse(args)
	for f, value := range originalValues {
		f.Value = value
	}
	fs.SetOutput(errOut)
	fs.Usage = usage
	if err != nil {
		if errors.Is(err, flag.ErrHelp) {
			usage()
			return 0, false
		}
		writeDiagnostic(errOut, "", err.Error())
		usage()
		if rejectedEmpty {
			return 2, false
		}
		return invalidCode, false
	}
	return 0, true
}

func flagWasProvided(fs *flag.FlagSet, name string) bool {
	provided := false
	fs.Visit(func(f *flag.Flag) {
		provided = provided || f.Name == name
	})
	return provided
}

func appendingFlag(fs *flag.FlagSet, values *[]string, name, usage string) {
	fs.Func(name, usage, func(value string) error {
		*values = append(*values, value)
		return nil
	})
}
