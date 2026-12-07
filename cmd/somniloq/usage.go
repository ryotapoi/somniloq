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

// parseFlags parses args with fs (which must use flag.ContinueOnError),
// sending flag output to errOut. On failure the flag package has already
// reported the problem (or --help output) to errOut, so callers must not
// print the returned state again: they return (code, nil) as is.
func parseFlags(fs *flag.FlagSet, errOut io.Writer, args []string) (code int, ok bool) {
	fs.SetOutput(errOut)
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0, false
		}
		return 1, false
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
