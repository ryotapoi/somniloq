package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"path/filepath"
	"strconv"
	"strings"
	"unicode"

	"github.com/ryotapoi/somniloq/internal/core"
)

const importHelpDetails = `Output:
  Imported <imported> files (<scanned> scanned, <skipped> skipped, <failed> failed, <unparsed> unparsed lines)

  imported: files processed successfully, including files that required no database writes.
  scanned: JSONL files discovered for the selected source(s).
  skipped: unchanged files skipped by differential import.
  failed: files that were discovered but could not be imported.
  unparsed lines: broken JSON or malformed payload lines. Deliberately ignored record types are not counted.
  On failure after scanning starts, the partial summary is printed.
  Import failure reasons are printed to stderr and the exit code is 1.
  Another import on the same DB is rejected immediately, before DB open or input reads.
  Parse/normalization diagnostics: up to five file:line: error entries are printed to stderr.
  File and parse diagnostics containing control characters or Unicode line or paragraph
  separators are quoted with escapes so each fits on one line.
  Codex records with a boundary but no ordinal are retained as unresolved, without a body number.

Notes:
  Run differential import first to upgrade a v0.14 database. If it contains saved
  history, import copies it to <db>.pre-v0.15.0 before converting the history.
  Default import is differential. Use --full to rebuild only selected inputs, preserving other inputs.
  Differential import retains history from missing Codex rollouts and old Claude conversations
  whose log session ID changed. Successful --full rebuilds from current logs and may remove that history.
  Check that the selected inputs' original logs remain before using --full.
  With --source cursor-agent --full, only selected Cursor Agent inputs are rebuilt.
  Cursor Agent reports conflicting transcript paths for the same session ID in one input,
  including saved paths that have disappeared. Differential import skips processing that
  session and continues with others. A conflicting --full leaves the input unchanged.
  If an older import mixed paths, back up the logs, keep exactly one previously imported
  transcript for that session in the input, then run --full on the input.
  Cursor Agent skips turn_ended records. To remove events saved by an older import and
  rebuild message numbers, check the original logs and use --source cursor-agent --input PATH --full.
  Codex rebuilds each changed owner across present rollouts, retaining saved records from missing
  rollouts in differential mode. Messages are ordered by relative path and physical line.
  Matching payload IDs deduplicate only identical role, text blocks, and raw timestamp; conflicts fail the group.
  Codex inheritance context is stored separately and excluded from show and body search.
  Missing record timestamps remain unknown; session metadata does not supply message time.
  An unparsed final line without a newline is retried if the file grows; completed malformed lines are skipped.
  Claude Code messages need non-empty session and message IDs; Codex session metadata needs a non-empty ID.
  Claude Code and Codex sessions from existing linked Git worktrees are grouped under the main repository.
  Previously stored invalid IDs or worktree paths are not repaired by differential import; --full
  can rebuild them if the original logs remain. Check selected inputs before rebuilding them.
  Scan/file errors are printed to stderr and exit 1. An incomplete Codex scan or initial
  read leaves its saved conversations unchanged; later failures preserve affected conversations.

Examples:
  somniloq import --config default
  somniloq import --config default --source cursor-agent
  somniloq import --config default --full --yes`

type importFlags struct {
	full, yes *bool
	inputs    *stringListFlag
	source    *string
}

func newImportFlagSet() (*flag.FlagSet, importFlags) {
	fs := flag.NewFlagSet("import", flag.ContinueOnError)
	f := importFlags{
		full:   fs.Bool("full", false, "rebuild only selected inputs"),
		yes:    fs.Bool("yes", false, "skip confirmation prompt"),
		inputs: new(stringListFlag),
		source: fs.String("source", string(core.ImportSourceAll), "source to import: "+importSourceCommaList()),
	}
	fs.Var(f.inputs, "input", "input root path to import (repeatable; OR, intersected with --source)")
	return fs, f
}

// importConfiguredCmd opens the DB only after argument validation and confirmation.
func importConfiguredCmd(args []string, openDB func(full bool) (*core.DB, error), cfg config, in io.Reader, out, errOut io.Writer, isTTY bool) (int, error) {
	fs, f := newImportFlagSet()
	setUsage(fs, "Import Claude Code, Codex, and Cursor Agent session logs from JSONL files", "somniloq import [--config NAME_OR_PATH] [--source "+importSourcePipeList()+"] [flags]", importHelpDetails)
	if code, ok := parseFlags(fs, errOut, args); !ok {
		if code != 0 {
			code = 2
		}
		return code, nil
	}
	if fs.NArg() != 0 {
		writeUsageError(errOut, "unexpected arguments")
		fmt.Fprintln(errOut, "usage: somniloq import [--config NAME_OR_PATH] [flags]")
		return 2, nil
	}

	source, err := parseImportSource(*f.source)
	if err != nil {
		return 2, err
	}

	for i, path := range *f.inputs {
		if path == "" {
			return 2, fmt.Errorf("--input requires a non-empty path")
		}
		(*f.inputs)[i], err = core.CanonicalPath(path, filepath.Dir(cfg.Path))
		if err != nil {
			return 2, fmt.Errorf("invalid --input: %w", err)
		}
	}

	if *f.full && !*f.yes {
		if !isTTY {
			return 1, errors.New("--full requires confirmation; use --yes to skip in non-interactive mode")
		}
		confirmed, err := confirmFullImport(in, errOut)
		if err != nil {
			return 1, err
		}
		if !confirmed {
			return 0, nil
		}
	}

	lock, err := core.LockOperation(cfg.DB)
	if err != nil {
		return 1, err
	}
	defer lock.Close()

	db, err := openDB(*f.full)
	if err != nil {
		return 1, err
	}
	defer db.Close()

	result, err := core.Import(db, core.ImportOptions{
		Full:       *f.full,
		Inputs:     cfg.Inputs,
		InputPaths: *f.inputs,
		Source:     source,
	})
	if result == nil {
		return 1, err
	}
	importErr := err

	// Keep reporting diagnostics on stderr even when the summary cannot be written.
	_, summaryErr := fmt.Fprintf(out, "Imported %d files (%d scanned, %d skipped, %d failed, %d unparsed lines)\n",
		result.FilesImported, result.FilesScanned, result.FilesSkipped, result.FilesFailed, result.UnparsedLines)

	for _, e := range result.Errors {
		if err := writeImportDiagnostic(errOut, e); err != nil {
			return 1, err
		}
	}
	for _, diagnostic := range result.UnparsedDiagnostics {
		if err := writeImportDiagnostic(errOut, diagnostic); err != nil {
			return 1, err
		}
	}

	if summaryErr != nil {
		return 1, summaryErr
	}
	if importErr != nil {
		return 1, importErr
	}

	// Errors covers failed files and non-fatal scan failures alike.
	if len(result.Errors) > 0 {
		return 1, nil
	}
	return 0, nil
}

func writeImportDiagnostic(out io.Writer, diagnostic error) error {
	message := fmt.Sprint(diagnostic)
	if strings.ContainsFunc(message, func(r rune) bool {
		return unicode.In(r, unicode.Cc, unicode.Zl, unicode.Zp)
	}) {
		message = strconv.Quote(message)
	}
	_, err := fmt.Fprintf(out, "  error: %s\n", message)
	return err
}

func parseImportSource(value string) (core.ImportSource, error) {
	source := core.ImportSource(value)
	if !source.Valid() {
		return "", fmt.Errorf("invalid --source %q (want %s)", value, sentenceList(core.ImportSourceChoices()))
	}
	return source, nil
}

func importSourcePipeList() string {
	return strings.Join(core.ImportSourceChoices(), "|")
}

func importSourceCommaList() string {
	return strings.Join(core.ImportSourceChoices(), ", ")
}

func sourceCLINames() []string {
	names := []string{}
	for _, source := range core.Sources {
		names = append(names, source.CLIName())
	}
	return names
}

func sentenceList(choices []string) string {
	switch len(choices) {
	case 0:
		return ""
	case 1:
		return choices[0]
	case 2:
		return choices[0] + " or " + choices[1]
	default:
		return strings.Join(choices[:len(choices)-1], ", ") + ", or " + choices[len(choices)-1]
	}
}
