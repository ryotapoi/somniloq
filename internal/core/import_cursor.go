package core

import (
	"fmt"
	"maps"
	"slices"

	"github.com/ryotapoi/somniloq/internal/ingest"
	"github.com/ryotapoi/somniloq/internal/ingest/cursoragent"
)

type cursorFileAdapter interface {
	ingest.Adapter
	ProcessFile(newTransaction cursoragent.NewImportTransaction, path string, offset int64, importedAt string) (ingest.ProcessResult, error)
}

func (t importTx) LastCursorBodyNumber(sessionID string) (int, error) {
	var number int
	err := t.tx.QueryRow(`SELECT COALESCE(MAX(number), 0) FROM messages
		WHERE input_id=? AND source=? AND identity=? AND membership='body'`,
		t.inputID, SourceCursorAgent, rootIdentity(sessionID)).Scan(&number)
	return number, err
}

func importCursorFiles(db *DB, inputID int64, rootDir string, adapter cursorFileAdapter, importedAt string) (*ImportResult, error) {
	files, scanErrs := adapter.ScanFiles(rootDir)
	transcripts, pathErrs := collectCursorTranscripts(files)
	result := &ImportResult{FilesScanned: len(files), Errors: append(scanErrs, pathErrs...)}
	conflicts, err := transcripts.checkConflicts(db.execer(), inputID, false)
	if err != nil {
		result.FilesFailed = len(files)
		result.Errors = append(result.Errors, err)
		return result, nil
	}
	result.FilesFailed = len(transcripts.blocked)
	result.Errors = append(result.Errors, conflicts...)
	files = slices.DeleteFunc(files, func(path string) bool { return transcripts.blocked[path] })
	importFiles(db, inputID, adapter, files, importedAt, result)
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
