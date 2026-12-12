package main

import (
	"flag"
	"fmt"
	"io"

	"github.com/ryotapoi/somniloq/internal/core"
)

const projectsHelpDetails = `Columns (TSV, in order):
  project: canonical alias name when configured, otherwise repo_path or basename with --short.
  session_count: number of sessions for that project.

JSON fields:
  project, sessionCount

Notes:
  TSV strings reversibly escape backslash/tab/LF/CR as \\, \t, \n, \r and other C0/DEL/C1 controls as \xhh (ESC as \x1b).
  Decode escapes once, left to right; \xhh restores the Unicode code point, including C1.
  Projects are grouped by repo_path in SQL, then alias-equivalent rows are merged for display.
  Existing linked Git worktrees share the main repository's repo_path when imported.
  --since/--until accept RFC3339 instants (for example, 2026-03-28T15:00:00Z or 2026-03-29T00:00:00+09:00); dates and minute datetimes are local.
  --since/--until filter session start time. Date-only filters use local 00:00; dayBoundary does not apply to projects.
  Resolved time bounds must be in UTC years 0000-9999.
  Unknown or invalid stored start times do not match time filters.
  --short only affects projects that do not match projectAliases.
  With --short, unaliased projects with the same basename appear as separate rows with the same name; omit --short to tell them apart by repo_path.

Examples:
  somniloq projects --config default --since 30d --short
  somniloq projects --config default --format json
  somniloq search --config default --project somniloq --since 2026-10-01`

// projectsCmd runs the projects subcommand without calling os.Exit, so it can
// be tested directly.
func projectsCmd(args []string, openDB func() (*core.ReadDB, error), cfg config, out, errOut io.Writer) (int, error) {
	fs, flags := newProjectsFlagSet()
	setUsage(fs, "List projects", "somniloq projects [--config NAME_OR_PATH] [flags]", projectsHelpDetails)
	if code, ok := parseFlags(fs, errOut, args); !ok {
		return code, nil
	}

	if err := validateFormat(*flags.format, "tsv", "json"); err != nil {
		return 1, err
	}

	if fs.NArg() != 0 {
		writeUsageError(errOut, "unexpected arguments")
		fmt.Fprintln(errOut, "usage: somniloq projects [--config NAME_OR_PATH] [--since <time>] [--until <time>] [--short] [--format <fmt>]")
		return 1, nil
	}

	if *flags.since == "" && flagWasProvided(fs, "since") {
		return 2, fmt.Errorf("--since requires a non-empty value")
	}
	if *flags.until == "" && flagWasProvided(fs, "until") {
		return 2, fmt.Errorf("--until requires a non-empty value")
	}

	filter, err := buildSessionFilter(*flags.since, *flags.until, dayBoundary{})
	if err != nil {
		return 1, err
	}

	db, err := openDB()
	if err != nil {
		return 1, err
	}
	defer db.Close()

	var rows []core.ProjectRow
	err = db.ReadSnapshot(func(snapshot *core.Snapshot) error {
		var err error
		rows, err = snapshot.ListProjects(filter)
		return err
	})
	if err != nil {
		return 1, err
	}
	displayRows := projectDisplayRows(rows, *flags.short, cfg)

	if *flags.format == "json" {
		entries := make([]projectJSON, len(displayRows))
		for i, r := range displayRows {
			entries[i] = projectJSON(r)
		}
		if err := writeJSON(out, entries); err != nil {
			return 1, err
		}
		return 0, nil
	}

	for _, r := range displayRows {
		if _, err := fmt.Fprintf(out, "%s\t%d\n", showTSVString(r.Project), r.SessionCount); err != nil {
			return 1, err
		}
	}
	return 0, nil
}

type projectsFlags struct {
	since, until, format *string
	short                *bool
}

func newProjectsFlagSet() (*flag.FlagSet, projectsFlags) {
	fs := flag.NewFlagSet("projects", flag.ContinueOnError)
	return fs, projectsFlags{
		since:  fs.String("since", "", "filter by start time (relative, local date/datetime, or RFC3339 instant)"),
		until:  fs.String("until", "", "filter sessions started before a relative, local date/datetime, or RFC3339 instant"),
		short:  fs.Bool("short", false, "shorten unaliased projects to repo basename"),
		format: fs.String("format", "tsv", "output format (tsv, json)"),
	}
}

type projectDisplayRow struct {
	Project      string
	SessionCount int
}

func projectDisplayRows(rows []core.ProjectRow, short bool, cfg config) []projectDisplayRow {
	result := []projectDisplayRow{}
	indexByKey := map[string]int{}
	for _, row := range rows {
		project := resolveDisplayName(row.RepoPath, short)
		key := "raw:" + row.RepoPath
		if canonical, ok := cfg.canonicalProjectName(row.RepoPath); ok {
			project = canonical
			key = "alias:" + canonical
		}
		if idx, ok := indexByKey[key]; ok {
			result[idx].SessionCount += row.SessionCount
			continue
		}
		indexByKey[key] = len(result)
		result = append(result, projectDisplayRow{Project: project, SessionCount: row.SessionCount})
	}
	return result
}
