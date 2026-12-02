package core

import (
	"encoding/json"
	"fmt"
	"path/filepath"

	"github.com/ryotapoi/somniloq/internal/ingest"
	"github.com/ryotapoi/somniloq/internal/ingest/codex"
)

// Ordinary Codex imports retain raw parent evidence even when cyclic so the
// relation resolver can diagnose it without discarding valid owner bodies.
// Dedicated migration keeps the strict writer default.
func importCodexGroups(db *DB, inputID int64, root string, adapter codex.Adapter, importedAt string, full bool) (*ImportResult, error) {
	adapter = adapter.ForImportPass()
	files, scanErrs := adapter.ScanFiles(root)
	result := &ImportResult{FilesScanned: len(files), Errors: scanErrs}
	expected := make(map[string]*ImportState, len(files))
	if !full {
		for _, path := range files {
			old, err := db.GetImportState(inputID, path)
			if err != nil {
				result.FilesFailed++
				return result, fmt.Errorf("%s: get state: %w", path, err)
			}
			expected[path] = old
		}
	}
	groups, readErrs := adapter.BuildImportIndex(files)
	result.Errors = append(result.Errors, readErrs...)
	result.FilesFailed += len(readErrs)
	if len(scanErrs) > 0 || len(readErrs) > 0 {
		// An incomplete scan cannot prove a complete canonical owner snapshot.
		result.FilesFailed = len(files)
		return result, nil
	}
	if full {
		return replaceCodexInput(db, inputID, root, adapter, groups, result, importedAt)
	}
	// A saved rollout missing from the scan has no owner in import_state.
	// Retain its saved evidence, but do not claim any owner is
	// unchanged when its previous rollout set cannot be established.
	missingSavedPath, err := codexImportHasMissingSavedPath(db, inputID, expected)
	if err != nil {
		result.FilesFailed = len(files)
		return result, err
	}
	hashBuffer := make([]byte, 32*1024)
	for _, index := range groups {
		paths := codexGroupPaths(index)
		unchanged := !missingSavedPath && len(paths) > 0
		var hashErr error
		for _, path := range paths {
			if expected[path] == nil {
				unchanged = false
				break
			}
		}
		for _, path := range paths {
			if !unchanged {
				break
			}
			var hash string
			hash, hashErr = codex.HashFile(path, hashBuffer)
			if hashErr != nil || hash != expected[path].ContentHash {
				unchanged = false
				break
			}
		}
		if hashErr != nil {
			result.Errors = append(result.Errors, fmt.Errorf("%s: %w", index.Session.SessionID, hashErr))
			result.FilesFailed += len(paths)
			continue
		}
		if unchanged {
			result.FilesSkipped += len(paths)
			continue
		}
		loaded, readErrs := adapter.BuildGroups(root, paths, importedAt, expected)
		if len(readErrs) > 0 || !sameCodexImportIndex(index, loaded) {
			result.Errors = append(result.Errors, readErrs...)
			if len(readErrs) == 0 {
				result.Errors = append(result.Errors, fmt.Errorf("%s: rollout ownership changed during import", index.Session.SessionID))
			}
			result.FilesFailed += len(paths)
			continue
		}
		if codexReplacementParseFailure(loaded) != nil {
			result.Errors = append(result.Errors, fmt.Errorf("%s: cannot replace owner with an unparsed rollout", index.Session.SessionID))
			result.FilesFailed += len(paths)
			for _, g := range loaded {
				for _, report := range g.Reports {
					pr := report.Failures.Diagnostics
					result.UnparsedLines += pr.UnparsedLines
					result.addUnparsedDiagnostics(pr.UnparsedDiagnostics)
				}
			}
			continue
		}
		for _, g := range loaded {
			if g.Err != nil {
				result.Errors = append(result.Errors, g.Err)
				result.FilesFailed += g.Files
				continue
			}
			if !hasCodexSnapshot(g) {
				result.FilesImported += g.Files
				for _, report := range g.Reports {
					pr := report.Failures.Diagnostics
					result.UnparsedLines += pr.UnparsedLines
					result.addUnparsedDiagnostics(pr.UnparsedDiagnostics)
				}
				continue
			}
			unchanged := true
			for _, s := range g.States {
				old := expected[s.JSONLPath]
				if old == nil || old.ContentHash != s.ContentHash {
					unchanged = false
				}
			}
			for _, path := range g.EmptyPaths {
				if expected[path] != nil {
					unchanged = false
				}
			}
			if unchanged && len(g.States) > 0 && len(g.EmptyPaths) > 0 {
				// Bodyless rollouts have no cursor, but can supply the selected
				// owner metadata. Compare that snapshot before skipping its body.
				meta := g.Session
				err := db.db.QueryRow(`SELECT EXISTS(
				 SELECT 1 FROM sessions WHERE input_id=? AND source=? AND session_id=?
				 AND parent_session_id=? AND cwd=? AND COALESCE(repo_path,'')=? AND git_branch=? AND version=?)`,
					inputID, string(ingest.SourceCodex), meta.SessionID, meta.ParentSessionID,
					meta.CWD, meta.RepoPath, meta.GitBranch, meta.Version).Scan(&unchanged)
				if err != nil {
					result.FilesFailed += g.Files
					return result, fmt.Errorf("%s: compare session metadata: %w", meta.SessionID, err)
				}
			}
			if unchanged {
				result.FilesSkipped += g.Files
				continue
			}
			tx, err := db.Begin()
			if err != nil {
				result.FilesFailed += g.Files
				return result, fmt.Errorf("%s: begin: %w", g.Session.SessionID, err)
			}
			t := importTx{tx: tx, inputID: inputID, allowCyclicParents: true}
			retained := false
			if missingSavedPath {
				retained, err = retainMissingCodexRecords(t, root, expected, &g)
			}
			if err == nil {
				err = t.ReplaceSession(ingest.SourceCodex, g.Session.SessionID)
			}
			if err == nil && (len(g.States) > 0 || retained) {
				err = persistCodexGroup(t, g, importedAt)
			}
			for _, s := range g.States {
				if err != nil {
					break
				}
				err = t.UpsertImportState(s)
			}
			for _, path := range g.EmptyPaths {
				if err != nil {
					break
				}
				_, err = tx.Exec("DELETE FROM import_state WHERE input_id=? AND jsonl_path=?", inputID, path)
			}
			if err == nil {
				err = tx.Commit()
			}
			tx.Rollback()
			if err != nil {
				result.Errors = append(result.Errors, fmt.Errorf("%s: %w", g.Session.SessionID, err))
				result.FilesFailed += g.Files
				continue
			}
			result.FilesImported += g.Files
			addCodexMembershipDiagnostics(result, g.Messages)
			for _, report := range g.Reports {
				pr := report.Failures.Diagnostics
				result.UnparsedLines += pr.UnparsedLines
				result.addUnparsedDiagnostics(pr.UnparsedDiagnostics)
			}
		}
	}
	return result, nil
}

func codexReplacementParseFailure(groups []codex.Group) error {
	var failure error
	hasReplacement := false
	for _, g := range groups {
		if g.Err != nil {
			continue
		}
		if hasCodexSnapshot(g) {
			hasReplacement = true
			continue
		}
		for _, report := range g.Reports {
			if failure == nil {
				failure = report.Failures.First
			}
		}
	}
	if hasReplacement {
		return failure
	}
	return nil
}

func hasCodexSnapshot(g codex.Group) bool {
	return len(g.States) > 0 || len(g.EmptyPaths) > 0
}

func codexImportHasMissingSavedPath(db *DB, inputID int64, scanned map[string]*ImportState) (bool, error) {
	rows, err := db.db.Query("SELECT jsonl_path FROM import_state WHERE input_id=?", inputID)
	if err != nil {
		return false, fmt.Errorf("list import state: %w", err)
	}
	defer rows.Close()
	missing := false
	for rows.Next() {
		var path string
		if err := rows.Scan(&path); err != nil {
			return false, fmt.Errorf("list import state: %w", err)
		}
		if _, ok := scanned[path]; !ok {
			missing = true
		}
	}
	if err := rows.Err(); err != nil {
		return false, fmt.Errorf("list import state: %w", err)
	}
	return missing, nil
}

// replaceCodexInput validates and writes one owner at a time inside one
// transaction, keeping full-import conflicts and write failures non-destructive.
func replaceCodexInput(db *DB, inputID int64, root string, adapter codex.Adapter, groups []codex.Group, result *ImportResult, importedAt string) (*ImportResult, error) {
	tx, err := db.Begin()
	if err != nil {
		result.FilesFailed = result.FilesScanned
		return result, err
	}
	defer tx.Rollback()
	for _, table := range []string{"messages", "sessions", "import_state"} {
		if _, err = tx.Exec("DELETE FROM "+table+" WHERE input_id=?", inputID); err != nil {
			result.FilesFailed = result.FilesScanned
			return result, err
		}
	}
	t := importTx{tx: tx, inputID: inputID, allowCyclicParents: true}
	var unparsedLines int
	var unparsedDiagnostics []error
	var membershipDiagnostics []error
	var writeErr error
	for _, index := range groups {
		loaded, readErrs := adapter.BuildGroups(root, codexGroupPaths(index), importedAt, nil)
		if len(readErrs) > 0 || !sameCodexImportIndex(index, loaded) {
			result.Errors = append(result.Errors, readErrs...)
			if len(readErrs) == 0 {
				result.Errors = append(result.Errors, fmt.Errorf("%s: rollout ownership changed during import", index.Session.SessionID))
			}
			continue
		}
		for _, g := range loaded {
			if g.Err != nil {
				result.Errors = append(result.Errors, g.Err)
				continue
			}
			if writeErr == nil {
				for _, report := range g.Reports {
					pr := report.Failures.Diagnostics
					unparsedLines += pr.UnparsedLines
					for _, diagnostic := range pr.UnparsedDiagnostics {
						if len(unparsedDiagnostics) < ingest.MaxUnparsedDiagnostics {
							unparsedDiagnostics = append(unparsedDiagnostics, diagnostic)
						}
					}
				}
			}
			for _, message := range g.Messages {
				if message.Membership == "unresolved" && len(membershipDiagnostics) < ingest.MaxUnparsedDiagnostics {
					membershipDiagnostics = append(membershipDiagnostics, fmt.Errorf("%s:%d: explicit inheritance boundary with missing ordinal; retained unresolved", message.OriginPath, message.OriginLine))
				}
			}
			if len(g.States) == 0 || writeErr != nil || len(result.Errors) > 0 {
				continue
			}
			if writeErr = persistCodexGroup(t, g, importedAt); writeErr != nil {
				continue
			}
			for _, s := range g.States {
				if writeErr = t.UpsertImportState(s); writeErr != nil {
					break
				}
			}
		}
	}
	if writeErr == nil && len(result.Errors) == 0 {
		err = tx.Commit()
	}
	if writeErr != nil || err != nil || len(result.Errors) > 0 {
		if len(result.Errors) == 0 {
			result.UnparsedLines = unparsedLines
			result.addUnparsedDiagnostics(unparsedDiagnostics)
		}
		if writeErr != nil && len(result.Errors) == 0 {
			result.Errors = append(result.Errors, writeErr)
		}
		if err != nil {
			result.Errors = append(result.Errors, err)
		}
		result.FilesFailed = result.FilesScanned
		return result, nil
	}
	result.UnparsedLines = unparsedLines
	result.addUnparsedDiagnostics(unparsedDiagnostics)
	result.addUnparsedDiagnostics(membershipDiagnostics)
	result.FilesImported = result.FilesScanned
	return result, nil
}

func codexGroupPaths(g codex.Group) []string {
	paths := make([]string, len(g.Reports))
	for i, report := range g.Reports {
		paths[i] = report.Path
	}
	return paths
}

func sameCodexImportIndex(index codex.Group, loaded []codex.Group) bool {
	paths := codexGroupPaths(index)
	seen := make(map[string]bool, len(paths))
	for _, g := range loaded {
		if g.Session.SessionID != index.Session.SessionID {
			return false
		}
		for _, report := range g.Reports {
			seen[report.Path] = true
		}
	}
	if len(seen) != len(paths) {
		return false
	}
	for _, path := range paths {
		if !seen[path] {
			return false
		}
	}
	return true
}

func persistCodexGroup(t importTx, g codex.Group, importedAt string) error {
	if err := t.UpsertSession(g.Session, importedAt); err != nil {
		return err
	}
	for _, m := range g.Messages {
		meta := g.Session
		if m.Membership == "body" {
			meta.StartedAt = m.Timestamp
			meta.EndedAt = m.Timestamp
		}
		if err := ingest.PersistMessage(t, &ingest.NormalizedRecord{Session: meta, Message: m}, importedAt); err != nil {
			return err
		}
	}
	return nil
}

func addCodexMembershipDiagnostics(result *ImportResult, messages []ingest.NormalizedMessage) {
	for _, m := range messages {
		if m.Membership == "unresolved" {
			result.addUnparsedDiagnostics([]error{fmt.Errorf("%s:%d: explicit inheritance boundary with missing ordinal; retained unresolved", m.OriginPath, m.OriginLine)})
		}
	}
}

// Merge only origins absent from this input's complete scan. Existing origins
// still use their current canonical snapshot, including edits to empty files.
func retainMissingCodexRecords(t importTx, root string, scanned map[string]*ImportState, g *codex.Group) (bool, error) {
	rows, err := t.tx.Query(`SELECT uuid, identity, parent_uuid, role, content, blocks_json, timestamp,
 is_sidechain, origin_path, origin_line, membership, payload_id
 FROM messages WHERE input_id=? AND source=? AND identity=?`, t.inputID, string(ingest.SourceCodex), rootIdentity(g.Session.SessionID))
	if err != nil {
		return false, err
	}
	retained := false
	for rows.Next() {
		m := ingest.NormalizedMessage{Source: ingest.SourceCodex, SessionID: g.Session.SessionID}
		var blocks string
		if err := rows.Scan(&m.UUID, &m.Identity, &m.ParentUUID, &m.Role, &m.Content, &blocks, &m.Timestamp,
			&m.IsSidechain, &m.OriginPath, &m.OriginLine, &m.Membership, &m.PayloadID); err != nil {
			rows.Close()
			return false, err
		}
		if _, exists := scanned[filepath.Join(root, filepath.FromSlash(m.OriginPath))]; exists {
			continue
		}
		if err := json.Unmarshal([]byte(blocks), &m.Blocks); err != nil {
			rows.Close()
			return false, err
		}
		g.Messages = append(g.Messages, m)
		retained = true
	}
	err = rows.Err()
	rows.Close()
	if err != nil || !retained {
		return false, err
	}
	var saved ingest.SessionMeta
	if err := t.tx.QueryRow(`SELECT parent_session_id, parent_identity, cwd, COALESCE(repo_path,''), git_branch, version
  FROM sessions WHERE input_id=? AND source=? AND identity=?`, t.inputID, string(ingest.SourceCodex), rootIdentity(g.Session.SessionID)).
		Scan(&saved.ParentSessionID, &saved.ParentIdentity, &saved.CWD, &saved.RepoPath, &saved.GitBranch, &saved.Version); err != nil {
		return false, err
	}
	// Missing rollouts cannot retract known direct-parent evidence or metadata.
	if g.Session.ParentSessionID == "" {
		g.Session.ParentSessionID, g.Session.ParentIdentity = saved.ParentSessionID, saved.ParentIdentity
	} else if saved.ParentSessionID != "" && g.Session.ParentSessionID != saved.ParentSessionID {
		return false, fmt.Errorf("%s: conflicting explicit parent references", g.Session.SessionID)
	}
	if g.Session.CWD == "" {
		g.Session.CWD = saved.CWD
	}
	if g.Session.RepoPath == "" {
		g.Session.RepoPath = saved.RepoPath
	}
	if g.Session.GitBranch == "" {
		g.Session.GitBranch = saved.GitBranch
	}
	if g.Session.Version == "" {
		g.Session.Version = saved.Version
	}

	g.Canonicalize()
	return true, g.Err
}
