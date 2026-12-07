package core

import (
	"cmp"
	"database/sql"
	"encoding/json"
	"errors"
	"path/filepath"
	"reflect"

	"github.com/ryotapoi/somniloq/internal/ingest"
	"github.com/ryotapoi/somniloq/internal/ingest/claudecode"
)

func importClaudeSnapshots(db *DB, inputID int64, root string, adapter claudecode.Adapter, importedAt string, full bool) (returned *ImportResult, returnedErr error) {
	paths, scanErrors := adapter.ScanFiles(root)
	result := &ImportResult{FilesScanned: len(paths), Errors: scanErrors}
	defer func() {
		if returnedErr != nil {
			result.FilesImported = 0
			result.FilesFailed = result.FilesScanned - result.FilesSkipped
			returned = result
		}
	}()
	expected := make(map[string]*ImportState, len(paths))
	if !full {
		for _, path := range paths {
			old, err := db.GetImportState(inputID, path)
			if err != nil {
				return nil, err
			}
			expected[path] = old
		}
	}
	files, parentUpdates, readErrors, diagnostics := adapter.BuildSnapshots(root, paths, importedAt, expected)
	result.Errors = append(result.Errors, readErrors...)
	result.addUnparsedDiagnostics(diagnostics)
	result.FilesFailed = len(readErrors)
	// Owner snapshots are complete only when every physical file was readable.
	// A missing file can belong to the same owner as a successfully read file.
	if len(result.Errors) > 0 {
		result.FilesFailed = len(paths)
		return result, nil
	}
	fileChanged := func(state ImportState) bool {
		old := expected[state.JSONLPath]
		return full || old == nil || old.ContentHash != state.ContentHash
	}
	changed := map[string]bool{}
	owners := map[string]*claudeOwnerSnapshot{}
	for _, f := range files {
		changedFile := fileChanged(f.State)
		for identity := range f.Owners {
			if changedFile {
				changed[identity] = true
			}
			if !full {
				owner := owners[identity]
				if owner == nil {
					owner = &claudeOwnerSnapshot{paths: map[string]bool{}}
					owners[identity] = owner
				}
				owner.paths[f.State.JSONLPath] = true
			}
		}
		if changedFile {
			result.FilesImported++
			pr := f.Diagnostics
			result.UnparsedLines += pr.UnparsedLines
			result.addUnparsedDiagnostics(pr.UnparsedDiagnostics)
		} else {
			result.FilesSkipped++
		}
	}
	reordered := map[string]bool{}
	if !full {
		for i := range files {
			f := &files[i]
			for j := range f.Records {
				r := &f.Records[j]
				owner := owners[r.Session.Identity]
				owner.records = append(owner.records, r)
			}
			// An UPDATE before the first record has no replacement session row to update.
			for identity, title := range f.Titles {
				if owner := owners[identity]; owner != nil && len(owner.records) > 0 {
					owner.title = new(title)
				}
			}
			for identity, name := range f.AgentNames {
				if owner := owners[identity]; owner != nil && len(owner.records) > 0 {
					owner.name = new(name)
				}
			}
		}
		for identity, owner := range owners {
			if !changed[identity] {
				reorder, err := owner.messageOrderChanged(db, inputID, identity, root)
				if err != nil {
					return nil, err
				}
				if !reorder {
					continue
				}
			}
			saved, err := db.GetIdentityMessages(inputID, SourceClaudeCode, identity)
			if err != nil {
				return nil, err
			}
			expectedMessages := owner.retainMissingMessages(saved, root)
			unchanged, err := claudeOwnerUnchanged(db, inputID, identity, owner, expectedMessages, saved)
			if err != nil {
				return nil, err
			}
			if unchanged {
				delete(changed, identity)
				continue
			}
			if !changed[identity] {
				reordered[identity] = true
				changed[identity] = true
			}
		}
		for _, f := range files {
			if fileChanged(f.State) {
				continue
			}
			for identity := range f.Owners {
				if reordered[identity] {
					result.FilesImported++
					result.FilesSkipped--
					break
				}
			}
		}
	}
	tx, err := db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	t := importTx{tx: tx, inputID: inputID}
	if full {
		for _, table := range []string{"messages", "sessions", "import_state"} {
			if _, err = tx.Exec("DELETE FROM "+table+" WHERE input_id=?", inputID); err != nil {
				break
			}
		}
	} else {
		var savedParents map[string]string
		savedParents, err = savedClaudeParents(tx, inputID)
		if err == nil {
			result.addUnparsedDiagnostics(claudecode.RejectNewParentCycles(parentUpdates, savedParents))
			// Replace only changed owners; unchanged original text keeps imported_at.
			for identity := range changed {
				if _, observed := parentUpdates[identity]; !observed && savedParents[identity] != "" {
					parentUpdates[identity] = savedParents[identity]
				}
				if err = deleteClaudeOwnerForReplacement(tx, inputID, identity, owners[identity].retainedUUIDs); err != nil {
					break
				}
			}
		}
	}
	for _, f := range files {
		if err != nil {
			break
		}
		for _, r := range f.Records {
			if !changed[r.Session.Identity] {
				continue
			}
			if err = ingest.PersistMessage(t, &r, importedAt); err != nil {
				break
			}
		}
		if err != nil {
			break
		}
		for identity, title := range f.Titles {
			if changed[identity] {
				_, err = tx.Exec(`UPDATE sessions SET custom_title=? WHERE input_id=? AND identity=?`, title, inputID, identity)
				if err != nil {
					break
				}
			}
		}
		if err != nil {
			break
		}
		for identity, name := range f.AgentNames {
			if changed[identity] {
				_, err = tx.Exec(`UPDATE sessions SET agent_name=? WHERE input_id=? AND identity=?`, name, inputID, identity)
				if err != nil {
					break
				}
			}
		}
		if err != nil {
			break
		}
		if len(f.Owners) > 0 && fileChanged(f.State) {
			err = t.UpsertImportState(f.State)
		} else if len(f.Owners) == 0 && f.Failures.Count == 0 {
			_, err = tx.Exec(`DELETE FROM import_state WHERE input_id=? AND jsonl_path=?`, inputID, f.State.JSONLPath)
		}
	}
	if err == nil {
		for identity, parent := range parentUpdates {
			if _, err = tx.Exec(`UPDATE sessions SET parent_identity=?, imported_at=CASE WHEN parent_identity<>? THEN ? ELSE imported_at END WHERE input_id=? AND identity=?`, parent, parent, importedAt, inputID, identity); err != nil {
				break
			}
		}
	}
	if err == nil {
		err = tx.Commit()
	}
	if err != nil {
		result.Errors = append(result.Errors, err)
		result.FilesFailed = result.FilesScanned
		result.FilesImported = 0
		result.FilesSkipped = 0
	}
	return result, nil
}

func savedClaudeParents(tx *writeTx, inputID int64) (map[string]string, error) {
	rows, err := tx.Query(`SELECT identity, parent_identity FROM sessions WHERE input_id=? AND parent_identity<>''`, inputID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	parents := map[string]string{}
	for rows.Next() {
		var identity, parent string
		if err := rows.Scan(&identity, &parent); err != nil {
			return nil, err
		}
		parents[identity] = parent
	}
	return parents, rows.Err()
}

type claudeOwnerSnapshot struct {
	paths         map[string]bool
	records       []*ingest.NormalizedRecord
	title         *string
	name          *string
	retainedUUIDs []string
}

func (owner *claudeOwnerSnapshot) messageOrderChanged(db *DB, inputID int64, identity, root string) (bool, error) {
	type position struct {
		number int
		path   string
		line   int
	}
	rows, err := db.db.Query(`SELECT uuid, number, origin_path, origin_line FROM messages WHERE input_id=? AND source=? AND identity=? AND membership='body'`, inputID, SourceClaudeCode, identity)
	if err != nil {
		return false, err
	}
	defer rows.Close()
	saved := map[string]position{}
	hasMissing := false
	for rows.Next() {
		var uuid string
		var pos position
		if err := rows.Scan(&uuid, &pos.number, &pos.path, &pos.line); err != nil {
			return false, err
		}
		if !owner.hasOrigin(root, pos.path) {
			hasMissing = true
			continue
		}
		saved[uuid] = pos
	}
	if err := rows.Err(); err != nil {
		return false, err
	}
	var previous int
	different := false
	for _, r := range owner.records {
		m := r.Message
		if m.Number == 0 {
			continue
		}
		pos := saved[m.UUID]
		if pos.number != m.Number || pos.path != m.OriginPath || pos.line != m.OriginLine {
			different = true
		}
		// Deletion alone can leave gaps. While logs are still missing, only
		// a mismatch in the relative order of the present messages needs repair.
		if hasMissing && pos.number > 0 {
			if pos.number < previous {
				return true, nil
			}
			previous = pos.number
		}
	}
	return !hasMissing && different, nil
}

func (owner *claudeOwnerSnapshot) hasOrigin(root, origin string) bool {
	return owner.paths[filepath.Join(root, filepath.FromSlash(origin))]
}

func (owner *claudeOwnerSnapshot) retainMissingMessages(saved []MessageRow, root string) []MessageRow {
	messages := make([]MessageRow, 0, len(saved))
	seen := make(map[string]bool, len(saved))
	var nextNumber int
	for _, row := range saved {
		if owner.hasOrigin(root, row.OriginPath) {
			continue
		}
		messages = append(messages, row)
		owner.retainedUUIDs = append(owner.retainedUUIDs, row.UUID)
		seen[row.UUID] = true
		nextNumber = max(nextNumber, row.Number)
	}
	for _, r := range owner.records {
		m := &r.Message
		if m.Number == 0 || seen[m.UUID] {
			continue
		}
		seen[m.UUID] = true
		if len(owner.retainedUUIDs) > 0 {
			nextNumber++
			m.Number = nextNumber
		}
		messages = append(messages, MessageRow{UUID: m.UUID, Role: m.Role, Content: m.Content, Timestamp: m.Timestamp, Blocks: m.Blocks, Number: m.Number, OriginPath: m.OriginPath, OriginLine: m.OriginLine, PayloadID: m.PayloadID})
	}
	return messages
}

func deleteClaudeOwnerForReplacement(tx *writeTx, inputID int64, identity string, retainedUUIDs []string) error {
	if len(retainedUUIDs) == 0 {
		if _, err := tx.Exec(`DELETE FROM messages WHERE input_id=? AND identity=?`, inputID, identity); err != nil {
			return err
		}
	} else {
		retained, err := json.Marshal(retainedUUIDs)
		if err != nil {
			return err
		}
		// Retained messages still reference the session; SQLite checks the
		// replacement session at commit and resets deferral at transaction end.
		if _, err := tx.Exec(`PRAGMA defer_foreign_keys=ON`); err != nil {
			return err
		}
		if _, err := tx.Exec(`DELETE FROM messages WHERE input_id=? AND identity=? AND uuid NOT IN (SELECT value FROM json_each(?))`, inputID, identity, string(retained)); err != nil {
			return err
		}
	}
	_, err := tx.Exec(`DELETE FROM sessions WHERE input_id=? AND identity=?`, inputID, identity)
	return err
}

// Non-text appendages may change a file hash without changing stored owner text
// or metadata. Their cursor and relation evidence still participate in the pass.
func claudeOwnerUnchanged(db *DB, inputID int64, identity string, owner *claudeOwnerSnapshot, expected, saved []MessageRow) (bool, error) {
	if len(owner.records) == 0 || !reflect.DeepEqual(expected, saved) {
		return false, nil
	}
	var sessionID, cwd, repo, branch, version, title, name string
	err := db.db.QueryRow(`SELECT session_id,COALESCE(cwd,''),COALESCE(repo_path,''),COALESCE(git_branch,''),COALESCE(version,''),COALESCE(custom_title,''),COALESCE(agent_name,'') FROM sessions WHERE input_id=? AND identity=?`, inputID, identity).Scan(&sessionID, &cwd, &repo, &branch, &version, &title, &name)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	effectiveCWD, effectiveRepo, effectiveBranch, effectiveVersion := cwd, repo, branch, version
	for _, r := range owner.records {
		meta := r.Session
		if meta.SessionID != sessionID {
			return false, nil
		}
		effectiveCWD = cmp.Or(meta.CWD, effectiveCWD)
		effectiveRepo = cmp.Or(meta.RepoPath, effectiveRepo)
		effectiveBranch = cmp.Or(meta.GitBranch, effectiveBranch)
		effectiveVersion = cmp.Or(meta.Version, effectiveVersion)
	}
	return effectiveCWD == cwd && effectiveRepo == repo && effectiveBranch == branch && effectiveVersion == version &&
		(owner.title == nil || *owner.title == title) && (owner.name == nil || *owner.name == name), nil
}
