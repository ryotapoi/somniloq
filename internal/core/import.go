package core

import (
	"fmt"
	"os"
	"time"

	"github.com/ryotapoi/somniloq/internal/ingest"
	"github.com/ryotapoi/somniloq/internal/ingest/claudecode"
	"github.com/ryotapoi/somniloq/internal/ingest/codex"
	"github.com/ryotapoi/somniloq/internal/ingest/cursoragent"
)

type ImportResult struct {
	FilesScanned  int
	FilesImported int
	FilesSkipped  int
	FilesFailed   int
	UnparsedLines int
	// UnparsedDiagnostics holds up to five diagnostics across the import run.
	// Each Codex input selects its first diagnostics by ascending path, then line number.
	UnparsedDiagnostics []error
	Errors              []error
}

type ImportOptions struct {
	Full       bool
	Inputs     []Input
	InputPaths []string
	Source     ImportSource
}

type ImportSource string

const ImportSourceAll ImportSource = "all"

type importRunner func(writer importWriter, inputID int64, root string, full bool) (*ImportResult, error)

var importRunners = map[Source]importRunner{
	SourceClaudeCode: func(writer importWriter, inputID int64, root string, full bool) (*ImportResult, error) {
		return importClaudeSnapshots(writer, inputID, root, claudecode.NewAdapter(ResolveRepoPath), full)
	},
	SourceCodex: func(writer importWriter, inputID int64, root string, full bool) (*ImportResult, error) {
		return importCodexGroups(writer, inputID, root, codex.NewAdapter(ResolveRepoPath), full)
	},
	SourceCursorAgent: func(writer importWriter, inputID int64, root string, full bool) (*ImportResult, error) {
		return importCursorInput(writer, inputID, root, cursoragent.NewAdapter(), full)
	},
}

func Import(db *ImportDB, opts ImportOptions) (*ImportResult, error) {
	return db.importWithClock(opts, currentImportTime)
}

func (db *ImportDB) importWithClock(opts ImportOptions, now func() string) (*ImportResult, error) {
	if db == nil || db.lock == nil {
		return nil, errOperationLockClosed
	}
	db.lock.mu.Lock()
	defer db.lock.mu.Unlock()
	if db.lock.file == nil {
		return nil, errOperationLockClosed
	}
	return importDatabase(db.db, opts, now)
}

func currentImportTime() string { return time.Now().UTC().Format(time.RFC3339) }

func importDatabase(db *DB, opts ImportOptions, now func() string) (*ImportResult, error) {
	source := opts.Source
	if source == "" {
		source = ImportSourceAll
	}
	if !source.Valid() {
		return nil, fmt.Errorf("unknown import source: %s", source)
	}
	writer := importWriter{db: db, importedAt: now()}
	type selectedInput struct {
		id   int64
		root string
		run  importRunner
	}
	var selected []selectedInput
	seen := map[string]bool{}
	paths := map[string]bool{}
	for _, path := range opts.InputPaths {
		canonical, err := CanonicalPath(path, "")
		if err != nil {
			return nil, err
		}
		paths[canonical] = true
	}
	for _, input := range opts.Inputs {
		if !validSource(input.Source) || input.Root == "" {
			return nil, fmt.Errorf("invalid input source/root")
		}
		root, err := CanonicalPath(input.Root, "")
		if err != nil {
			return nil, err
		}
		input.Root = root
		if len(paths) > 0 && !paths[root] {
			continue
		}
		if source != ImportSourceAll && string(source) != input.Source.CLIName() {
			continue
		}
		key := InputKey(input.Source, root)
		if seen[key] {
			continue
		}
		seen[key] = true
		run := importRunners[input.Source]
		if run == nil {
			return nil, fmt.Errorf("unknown import source: %s", input.Source.CLIName())
		}
		id, err := db.EnsureInput(input)
		if err != nil {
			return nil, err
		}
		selected = append(selected, selectedInput{id: id, root: root, run: run})
	}
	result := &ImportResult{}
	for _, item := range selected {
		r, err := item.run(writer, item.id, item.root, opts.Full)
		if r != nil {
			result.add(r)
		}
		if err != nil {
			return result, err
		}
	}
	return result, nil
}

// ImportSourceChoices returns the valid --source values in CLI display order.
func ImportSourceChoices() []string {
	choices := []string{string(ImportSourceAll)}
	for _, source := range Sources {
		choices = append(choices, source.CLIName())
	}
	return choices
}

// Valid reports whether s is ImportSourceAll or the CLI name of a source.
func (s ImportSource) Valid() bool {
	_, ok := ParseImportSource(string(s))
	return ok
}

func ParseImportSource(name string) (ImportSource, bool) {
	if name == string(ImportSourceAll) {
		return ImportSourceAll, true
	}
	source, ok := ingest.ParseCLIName(name)
	if !ok || importRunners[source] == nil {
		return "", false
	}
	return ImportSource(source.CLIName()), true
}

func (r *ImportResult) add(other *ImportResult) {
	r.FilesScanned += other.FilesScanned
	r.FilesImported += other.FilesImported
	r.FilesSkipped += other.FilesSkipped
	r.FilesFailed += other.FilesFailed
	r.UnparsedLines += other.UnparsedLines
	r.addUnparsedDiagnostics(other.UnparsedDiagnostics)
	r.Errors = append(r.Errors, other.Errors...)
}

func (r *ImportResult) addUnparsedDiagnostics(diagnostics []error) {
	remaining := ingest.MaxUnparsedDiagnostics - len(r.UnparsedDiagnostics)
	if remaining <= 0 {
		return
	}
	if len(diagnostics) > remaining {
		diagnostics = diagnostics[:remaining]
	}
	r.UnparsedDiagnostics = append(r.UnparsedDiagnostics, diagnostics...)
}

func importFiles(writer importWriter, inputID int64, adapter cursorFileAdapter, files []string, result *ImportResult) {
	for _, path := range files {
		state, err := writer.db.GetImportState(inputID, path)
		if err != nil {
			result.FilesFailed++
			result.Errors = append(result.Errors, fmt.Errorf("%s: get state: %w", path, err))
			continue
		}

		fi, err := os.Stat(path)
		if err != nil {
			result.FilesFailed++
			result.Errors = append(result.Errors, fmt.Errorf("%s: stat: %w", path, err))
			continue
		}

		var offset int64
		if state != nil {
			switch {
			case state.FileSize == fi.Size():
				result.FilesSkipped++
				continue
			case state.FileSize < fi.Size():
				offset = state.LastOffset
			default:
				offset = 0
			}
		}

		newTransaction := func() (cursoragent.ImportTransaction, error) {
			tx, err := writer.begin(inputID)
			if err != nil {
				return nil, err
			}
			current, err := getImportState(tx.tx, inputID, path)
			if err != nil {
				tx.Rollback()
				return nil, err
			}
			if (state == nil) != (current == nil) || (state != nil && current != nil && *state != *current) {
				tx.Rollback()
				return nil, fmt.Errorf("import state changed during import")
			}
			return tx, nil
		}
		pr, perr := adapter.ProcessFile(newTransaction, path, offset)
		if perr != nil {
			result.FilesFailed++
			result.Errors = append(result.Errors, fmt.Errorf("%s: %w", path, perr))
			continue
		}
		result.UnparsedLines += pr.UnparsedLines
		result.addUnparsedDiagnostics(pr.UnparsedDiagnostics)
		result.FilesImported++
	}

}

func importCursorInput(writer importWriter, inputID int64, root string, adapter cursorFileAdapter, full bool) (*ImportResult, error) {
	if full {
		return replaceCursorInput(writer, inputID, root, adapter)
	}
	return importCursorFiles(writer, inputID, root, adapter)
}

// cursorFullTx leaves transaction completion to the input replacement, while
// ProcessJSONL retains its per-file parsing and cursor bookkeeping.
type cursorFullTx struct{ importTx }

func (cursorFullTx) Commit() error   { return nil }
func (cursorFullTx) Rollback() error { return nil }

func replaceCursorInput(writer importWriter, inputID int64, rootDir string, adapter cursorFileAdapter) (*ImportResult, error) {
	files, scanErrs := adapter.ScanFiles(rootDir)
	transcripts, pathErrs := collectCursorTranscripts(files)
	result := &ImportResult{FilesScanned: len(files), Errors: append(scanErrs, pathErrs...)}
	if len(scanErrs) > 0 {
		result.FilesFailed = len(files)
		return result, nil
	}
	tx, err := writer.begin(inputID)
	if err != nil {
		return result, fmt.Errorf("%s: begin: %w", rootDir, err)
	}
	defer tx.Rollback()
	fail := func(err error) (*ImportResult, error) {
		result.FilesFailed = len(files)
		result.Errors = append(result.Errors, err)
		return result, nil
	}
	conflicts, err := transcripts.checkConflicts(tx.tx, inputID, true)
	if err != nil {
		return fail(err)
	}
	result.Errors = append(result.Errors, conflicts...)
	if len(result.Errors) > 0 {
		result.FilesFailed = len(files)
		return result, nil
	}
	if err := deleteInputData(tx.tx, inputID); err != nil {
		return fail(fmt.Errorf("%s: delete: %w", rootDir, err))
	}
	newTransaction := func() (cursoragent.ImportTransaction, error) {
		return cursorFullTx{tx}, nil
	}
	for _, path := range files {
		pr, err := adapter.ProcessFile(newTransaction, path, 0)
		if err != nil {
			return fail(fmt.Errorf("%s: %w", path, err))
		}
		result.UnparsedLines += pr.UnparsedLines
		result.addUnparsedDiagnostics(pr.UnparsedDiagnostics)
	}
	if err := tx.Commit(); err != nil {
		return fail(fmt.Errorf("%s: commit: %w", rootDir, err))
	}
	result.FilesImported = len(files)
	return result, nil
}
