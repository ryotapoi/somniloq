package core

import (
	"fmt"
	"maps"
	"os"
	"slices"

	"github.com/ryotapoi/somniloq/internal/ingest"
	"github.com/ryotapoi/somniloq/internal/ingest/cursoragent"
)

type cursorFileAdapter interface {
	ScanFiles(rootDir string) (files []string, errs []error)
	ProcessFile(newTransaction cursoragent.NewImportTransaction, path string, offset int64) (ingest.ProcessResult, error)
}

func (t importTx) LastCursorBodyNumber(sessionID string) (int, error) {
	var number int
	err := t.tx.QueryRow(`SELECT COALESCE(MAX(number), 0) FROM messages
		WHERE input_id=? AND source=? AND identity=? AND membership='body'`,
		t.inputID, SourceCursorAgent, rootIdentity(sessionID)).Scan(&number)
	return number, err
}

func importCursorInput(writer importWriter, inputID int64, root string, adapter cursorFileAdapter, full bool) (*ImportResult, error) {
	if full {
		return replaceCursorInput(writer, inputID, root, adapter)
	}
	return importCursorFiles(writer, inputID, root, adapter)
}

func importCursorFiles(writer importWriter, inputID int64, rootDir string, adapter cursorFileAdapter) (*ImportResult, error) {
	files, scanErrs := adapter.ScanFiles(rootDir)
	transcripts, pathErrs := collectCursorTranscripts(files)
	result := &ImportResult{FilesScanned: len(files), Errors: append(scanErrs, pathErrs...)}
	conflicts, err := transcripts.checkConflicts(writer.db.db, inputID, false)
	if err != nil {
		result.FilesFailed = len(files)
		result.Errors = append(result.Errors, err)
		return result, nil
	}
	result.FilesFailed = len(transcripts.blocked)
	result.Errors = append(result.Errors, conflicts...)
	files = slices.DeleteFunc(files, func(path string) bool { return transcripts.blocked[path] })
	importChangedCursorFiles(writer, inputID, adapter, files, result)
	return result, nil
}

func importChangedCursorFiles(writer importWriter, inputID int64, adapter cursorFileAdapter, files []string, result *ImportResult) {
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

type cursorTranscriptPaths struct {
	current []string
	saved   []string
}

func (p cursorTranscriptPaths) conflict(full bool) bool {
	if len(p.current) > 1 {
		return true
	}
	if full && len(p.current) == 0 {
		return false
	}
	if !full && len(p.saved) > 1 {
		return true
	}
	return len(p.current) == 1 && len(p.saved) > 0 && !slices.Contains(p.saved, p.current[0])
}

type cursorTranscripts struct {
	bySession map[string]*cursorTranscriptPaths
	blocked   map[string]bool
}

func (c cursorTranscripts) pathsFor(sessionID string) *cursorTranscriptPaths {
	if c.bySession[sessionID] == nil {
		c.bySession[sessionID] = &cursorTranscriptPaths{}
	}
	return c.bySession[sessionID]
}

func collectCursorTranscripts(files []string) (cursorTranscripts, []error) {
	c := cursorTranscripts{
		bySession: map[string]*cursorTranscriptPaths{},
		blocked:   map[string]bool{},
	}
	var pathErrs []error
	for _, path := range files {
		sessionID, err := cursoragent.SessionIDFromPath(path)
		if err != nil {
			c.blocked[path] = true
			pathErrs = append(pathErrs, err)
			continue
		}
		paths := c.pathsFor(sessionID)
		paths.current = append(paths.current, path)
	}
	return c, pathErrs
}

func (c cursorTranscripts) checkConflicts(e execer, inputID int64, full bool) ([]error, error) {
	rows, err := e.Query(`SELECT DISTINCT session_id, origin_path FROM messages
		WHERE input_id=? AND source=? AND membership='body'
		ORDER BY session_id, origin_path`, inputID, SourceCursorAgent)
	if err != nil {
		return nil, fmt.Errorf("Cursor Agent input %d: read saved transcript paths: %w", inputID, err) //nolint:staticcheck // Preserve the source name as shown in import diagnostics.
	}
	defer rows.Close()
	for rows.Next() {
		var sessionID, path string
		if err := rows.Scan(&sessionID, &path); err != nil {
			return nil, fmt.Errorf("Cursor Agent input %d: read saved transcript path: %w", inputID, err) //nolint:staticcheck // Preserve the source name as shown in import diagnostics.
		}
		paths := c.pathsFor(sessionID)
		paths.saved = append(paths.saved, path)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("Cursor Agent input %d: read saved transcript paths: %w", inputID, err) //nolint:staticcheck // Preserve the source name as shown in import diagnostics.
	}

	var conflicts []error
	for _, sessionID := range slices.Sorted(maps.Keys(c.bySession)) {
		paths := c.bySession[sessionID]
		if paths.conflict(full) {
			conflicts = append(conflicts, fmt.Errorf("Cursor Agent session %q has conflicting transcript paths (current: %q, saved: %q)", sessionID, paths.current, paths.saved)) //nolint:staticcheck // Preserve the source name as shown in import diagnostics.
			for _, path := range paths.current {
				c.blocked[path] = true
			}
		}
	}
	return conflicts, nil
}
