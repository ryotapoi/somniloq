package core

import (
	"fmt"
	"maps"
	"slices"

	"github.com/ryotapoi/somniloq/internal/ingest"
	"github.com/ryotapoi/somniloq/internal/ingest/cursoragent"
)

func importCursorFiles(db *DB, inputID int64, rootDir string, adapter ingest.FileAdapter, importedAt string) (*ImportResult, error) {
	files, scanErrs := adapter.ScanFiles(rootDir)
	result := &ImportResult{FilesScanned: len(files), Errors: scanErrs}
	blocked, conflicts, err := cursorTranscriptConflicts(db.execer(), inputID, files, false)
	if err != nil {
		result.FilesFailed = len(files)
		result.Errors = append(result.Errors, err)
		return result, nil
	}
	result.FilesFailed = len(blocked)
	result.Errors = append(result.Errors, conflicts...)
	files = slices.DeleteFunc(files, func(path string) bool { return blocked[path] })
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

func cursorTranscriptConflicts(e execer, inputID int64, files []string, full bool) (map[string]bool, []error, error) {
	pathsBySession := map[string]*cursorTranscriptPaths{}
	pathsFor := func(sessionID string) *cursorTranscriptPaths {
		if pathsBySession[sessionID] == nil {
			pathsBySession[sessionID] = &cursorTranscriptPaths{}
		}
		return pathsBySession[sessionID]
	}
	for _, path := range files {
		if sessionID, ok := cursoragent.SessionIDFromPath(path); ok {
			paths := pathsFor(sessionID)
			paths.current = append(paths.current, path)
		}
	}
	rows, err := e.Query(`SELECT DISTINCT session_id, origin_path FROM messages
		WHERE input_id=? AND source=? AND membership='body'
		ORDER BY session_id, origin_path`, inputID, SourceCursorAgent)
	if err != nil {
		return nil, nil, fmt.Errorf("Cursor Agent input %d: read saved transcript paths: %w", inputID, err)
	}
	defer rows.Close()
	for rows.Next() {
		var sessionID, path string
		if err := rows.Scan(&sessionID, &path); err != nil {
			return nil, nil, fmt.Errorf("Cursor Agent input %d: read saved transcript path: %w", inputID, err)
		}
		paths := pathsFor(sessionID)
		paths.saved = append(paths.saved, path)
	}
	if err := rows.Err(); err != nil {
		return nil, nil, fmt.Errorf("Cursor Agent input %d: read saved transcript paths: %w", inputID, err)
	}

	blocked := map[string]bool{}
	var conflicts []error
	for _, sessionID := range slices.Sorted(maps.Keys(pathsBySession)) {
		paths := pathsBySession[sessionID]
		if paths.conflict(full) {
			conflicts = append(conflicts, fmt.Errorf("Cursor Agent session %q has conflicting transcript paths (current: %q, saved: %q)", sessionID, paths.current, paths.saved))
			for _, path := range paths.current {
				blocked[path] = true
			}
		}
	}
	return blocked, conflicts, nil
}
