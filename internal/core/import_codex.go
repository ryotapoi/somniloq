package core

import (
	"cmp"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"slices"

	"github.com/ryotapoi/somniloq/internal/ingest"
	"github.com/ryotapoi/somniloq/internal/ingest/codex"
)

// Ordinary Codex imports retain raw parent evidence even when cyclic so the
// relation resolver can diagnose it without discarding valid owner bodies.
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
	var diagnostics codexImportDiagnostics
	defer diagnostics.publish(result)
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
		if codexReplacementParseFailure(loaded, expected) != nil {
			result.Errors = append(result.Errors, fmt.Errorf("%s: cannot replace owner with an unparsed rollout", index.Session.SessionID))
			result.FilesFailed += len(paths)
			for _, g := range loaded {
				diagnostics.addParseFailures(g.Reports)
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
				diagnostics.addParseFailures(g.Reports)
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
			if unchanged && len(g.States) > 0 && len(g.Reports) > len(g.States) {
				// Bodyless rollouts have no cursor, but can supply the selected
				// owner metadata. Compare that snapshot before skipping its body.
				meta := g.Session
				err := db.db.QueryRow(`SELECT EXISTS(
					 SELECT 1 FROM sessions WHERE input_id=? AND source=? AND identity=?
					 AND parent_session_id=? AND ? IN ('',cwd) AND ? IN ('',COALESCE(repo_path,''))
					 AND ? IN ('',git_branch) AND ? IN ('',version))`,
					inputID, string(ingest.SourceCodex), rootIdentity(meta.SessionID), meta.ParentSessionID,
					meta.CWD, meta.RepoPath, meta.GitBranch, meta.Version).Scan(&unchanged)
				if err != nil {
					result.FilesFailed += g.Files
					return result, fmt.Errorf("%s: compare session metadata: %w", meta.SessionID, err)
				}
			}
			if unchanged {
				result.FilesSkipped += g.Files
				for _, report := range g.Reports {
					if report.AwaitingTail {
						diagnostics.addParseFailures([]codex.FileReport{report})
					}
				}
				continue
			}
			tx, err := db.Begin()
			if err != nil {
				result.FilesFailed += g.Files
				return result, fmt.Errorf("%s: begin: %w", g.Session.SessionID, err)
			}
			t := importTx{tx: tx, inputID: inputID, allowCyclicParents: true}
			retained, err := retainMissingCodexRecords(t, root, &g)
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
			diagnostics.addParseFailures(g.Reports)
			diagnostics.addUnresolved(g.Messages)
		}
	}
	return result, nil
}

func codexReplacementParseFailure(groups []codex.Group, expected map[string]*ImportState) error {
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
			if failure == nil && expected[report.Path] != nil {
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
	if err := deleteInputData(tx, inputID); err != nil {
		result.FilesFailed = result.FilesScanned
		return result, err
	}
	t := importTx{tx: tx, inputID: inputID, allowCyclicParents: true}
	var diagnostics codexImportDiagnostics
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
				diagnostics.addParseFailures(g.Reports)
				diagnostics.addUnresolved(g.Messages)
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
			diagnostics.publishParseFailures(result)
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
	diagnostics.publish(result)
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

type codexImportDiagnostics struct {
	unparsedLines int
	parseFailures codexDiagnostics
	unresolved    codexDiagnostics
}

type codexDiagnostic struct {
	path    string
	line    int
	failure error
}

func compareCodexDiagnostics(a, b codexDiagnostic) int {
	if order := cmp.Compare(a.path, b.path); order != 0 {
		return order
	}
	return cmp.Compare(a.line, b.line)
}

type codexDiagnostics []codexDiagnostic

func (d *codexDiagnostics) add(candidate codexDiagnostic) {
	if len(*d) < ingest.MaxUnparsedDiagnostics {
		*d = append(*d, candidate)
	} else {
		last := len(*d) - 1
		if compareCodexDiagnostics(candidate, (*d)[last]) >= 0 {
			return
		}
		(*d)[last] = candidate
	}
	slices.SortFunc(*d, compareCodexDiagnostics)
}

func (d *codexImportDiagnostics) addParseFailures(reports []codex.FileReport) {
	for _, report := range reports {
		pr := report.Failures.Diagnostics
		d.unparsedLines += pr.UnparsedLines
		for _, diagnostic := range pr.UnparsedDiagnostics {
			failure := diagnostic.(*codex.ParseFailure)
			d.parseFailures.add(codexDiagnostic{path: report.RelativePath, line: failure.Line, failure: failure})
		}
	}
}

func (d *codexImportDiagnostics) addUnresolved(messages []ingest.NormalizedMessage) {
	for _, m := range messages {
		if m.Membership == "unresolved" {
			d.unresolved.add(codexDiagnostic{path: m.OriginPath, line: m.OriginLine})
		}
	}
}

func (d *codexImportDiagnostics) publishParseFailures(result *ImportResult) {
	d.publishSelected(result, d.parseFailures)
}

func (d *codexImportDiagnostics) publish(result *ImportResult) {
	selected := slices.Concat(d.parseFailures, d.unresolved)
	slices.SortFunc(selected, compareCodexDiagnostics)
	d.publishSelected(result, selected)
}

func (d *codexImportDiagnostics) publishSelected(result *ImportResult, selected codexDiagnostics) {
	result.UnparsedLines += d.unparsedLines
	for _, diagnostic := range selected[:min(len(selected), ingest.MaxUnparsedDiagnostics)] {
		err := diagnostic.failure
		if err == nil {
			err = fmt.Errorf("%s:%d: explicit inheritance boundary with missing ordinal; retained unresolved", diagnostic.path, diagnostic.line)
		}
		result.addUnparsedDiagnostics([]error{err})
	}
}

func retainMissingCodexRecords(t importTx, root string, g *codex.Group) (bool, error) {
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
		origin := filepath.Join(root, filepath.FromSlash(m.OriginPath))
		if slices.ContainsFunc(g.Reports, func(report codex.FileReport) bool {
			return report.Path == origin && !report.AwaitingTail
		}) {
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
	if err != nil || (!retained && len(g.States) == 0) {
		return false, err
	}
	var saved ingest.SessionMeta
	err = t.tx.QueryRow(`SELECT parent_session_id, parent_identity, cwd, COALESCE(repo_path,''), git_branch, version
  FROM sessions WHERE input_id=? AND source=? AND identity=?`, t.inputID, string(ingest.SourceCodex), rootIdentity(g.Session.SessionID)).
		Scan(&saved.ParentSessionID, &saved.ParentIdentity, &saved.CWD, &saved.RepoPath, &saved.GitBranch, &saved.Version)
	if errors.Is(err, sql.ErrNoRows) && !retained {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	g.Session.CWD = cmp.Or(g.Session.CWD, saved.CWD)
	g.Session.RepoPath = cmp.Or(g.Session.RepoPath, saved.RepoPath)
	g.Session.GitBranch = cmp.Or(g.Session.GitBranch, saved.GitBranch)
	g.Session.Version = cmp.Or(g.Session.Version, saved.Version)
	if !retained {
		return false, nil
	}
	// Missing rollouts cannot retract known direct-parent evidence.
	if g.Session.ParentSessionID == "" {
		g.Session.ParentSessionID, g.Session.ParentIdentity = saved.ParentSessionID, saved.ParentIdentity
	} else if saved.ParentSessionID != "" && g.Session.ParentSessionID != saved.ParentSessionID {
		return false, fmt.Errorf("%s: conflicting explicit parent references", g.Session.SessionID)
	}

	g.Canonicalize()
	return true, g.Err
}
