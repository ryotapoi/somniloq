package core

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ryotapoi/somniloq/internal/ingest/claudecode"
	"github.com/ryotapoi/somniloq/internal/ingest/codex"
)

func TestOperationLockSharesCanonicalAliases(t *testing.T) {
	real := t.TempDir()
	alias := filepath.Join(t.TempDir(), "alias")
	if err := os.Symlink(real, alias); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	lock, err := LockOperation(filepath.Join(real, "nested", "new.db"))
	must(t, err)
	defer lock.Close()
	if _, err := LockOperation(filepath.Join(alias, "nested", "new.db")); !errors.Is(err, ErrOperationBusy) {
		t.Fatalf("alias lock: %v", err)
	}
}

func TestImportDBRequiresActiveOperationLock(t *testing.T) {
	var unacquired OperationLock
	if _, err := unacquired.OpenImportDB(false); !errors.Is(err, errOperationLockClosed) {
		t.Fatalf("opening without a lock: %v", err)
	}
	var unbound ImportDB
	if _, err := Import(&unbound, ImportOptions{}); !errors.Is(err, errOperationLockClosed) {
		t.Fatalf("importing without a lock: %v", err)
	}

	path := filepath.Join(testTempDir(t), "history.db")
	lock, err := LockOperation(path)
	must(t, err)
	defer lock.Close()
	copied := *lock
	db, err := copied.OpenImportDB(false)
	must(t, err)
	defer db.Close()
	if _, err = Import(db, ImportOptions{}); err != nil {
		t.Fatalf("importing with an active lock: %v", err)
	}
	must(t, lock.Close())
	next, err := LockOperation(path)
	must(t, err)
	defer next.Close()
	if _, err := copied.OpenImportDB(true); !errors.Is(err, errOperationLockClosed) {
		t.Fatalf("opening with a released lock: %v", err)
	}
	if _, err := Import(db, ImportOptions{}); !errors.Is(err, errOperationLockClosed) {
		t.Fatalf("importing with a released lock: %v", err)
	}
}

func TestClaudeFullOperationLockPreservesLaterAppend(t *testing.T) {
	dir, err := CanonicalPath(t.TempDir(), "")
	must(t, err)
	root := filepath.Join(dir, "input")
	project := filepath.Join(root, "project")
	must(t, os.MkdirAll(project, 0700))
	path := filepath.Join(project, "session.jsonl")
	line := func(id, body string) string {
		return `{"type":"user","uuid":"` + id + `","sessionId":"s1","cwd":"/test","timestamp":"2026-01-01T00:00:01Z","message":{"role":"user","content":"` + body + `"}}` + "\n"
	}
	prefix := line("prefix", "original")
	tail := line("tail", "later")
	must(t, os.WriteFile(path, []byte(prefix), 0600))
	destination := filepath.Join(dir, "history.db")
	lock, err := LockOperation(destination)
	must(t, err)
	defer lock.Close()
	db, err := OpenDB(destination)
	must(t, err)
	defer db.Close()
	input := Input{Source: SourceClaudeCode, Root: root}
	id, err := db.EnsureInput(input)
	must(t, err)
	ready, release := make(chan struct{}), make(chan struct{})
	var resume sync.Once
	defer resume.Do(func() { close(release) })
	done := make(chan error, 1)
	go func() {
		result, err := importClaudeSnapshots(importWriter{db: db, importedAt: "2026-01-01T00:00:02Z"}, id, root, claudecode.NewAdapter(func(string) string { close(ready); <-release; return "" }), true)
		if err == nil && (result.FilesImported != 1 || len(result.Errors) > 0) {
			err = fmt.Errorf("full import: %+v", result)
		}
		done <- err
	}()
	select {
	case <-ready:
	case <-time.After(10 * time.Second):
		t.Fatal("full did not read snapshot")
	}
	must(t, os.WriteFile(path, []byte(prefix+tail), 0600))
	if _, err := LockOperation(destination); !errors.Is(err, ErrOperationBusy) {
		t.Fatalf("later import: %v", err)
	}
	resume.Do(func() { close(release) })
	must(t, <-done)
	must(t, lock.Close())
	lock, err = LockOperation(destination)
	must(t, err)
	defer lock.Close()
	result, err := testImport(db, ImportOptions{Inputs: []Input{input}})
	must(t, err)
	if result.FilesImported != 1 || len(result.Errors) > 0 {
		t.Fatalf("later import: %+v", result)
	}
	rows, err := db.db.Query(`SELECT content FROM messages ORDER BY number`)
	must(t, err)
	var bodies []string
	for rows.Next() {
		var body string
		must(t, rows.Scan(&body))
		bodies = append(bodies, body)
	}
	must(t, rows.Err())
	must(t, rows.Close())
	if !reflect.DeepEqual(bodies, []string{"original", "later"}) {
		t.Fatalf("bodies: %v", bodies)
	}
	state, err := db.GetImportState(id, path)
	must(t, err)
	if state == nil || state.FileSize != int64(len(prefix+tail)) || state.LastOffset != int64(len(prefix+tail)) {
		t.Fatalf("cursor: %+v", state)
	}
	var at string
	must(t, db.db.QueryRow(`SELECT imported_at FROM sessions WHERE input_id=?`, id).Scan(&at))
	if at != state.ImportedAt || strings.TrimSpace(at) == "" || at == "2026-01-01T00:00:02Z" {
		t.Fatalf("metadata time %q cursor %+v", at, state)
	}
}

func TestClaudeOperationLockPreservesLaterSiblingConflict(t *testing.T) {
	for _, full := range []bool{false, true} {
		t.Run(fmt.Sprintf("full=%t", full), func(t *testing.T) {
			dir, err := CanonicalPath(t.TempDir(), "")
			must(t, err)
			root := filepath.Join(dir, "input")
			chain := func(owner, callID, child string) string {
				data := claudeCall(callID) + claudeResult(callID, child)
				if owner != "" {
					data = strings.ReplaceAll(data, `"sessionId":"r"`, `"sessionId":"r","agentId":"`+owner+`"`)
				}
				return data
			}
			writeClaude(t, root, "p/r.jsonl", chain("", "a", "child"))
			writeClaude(t, root, "p/r/subagents/agent-child.jsonl", claudeBody("child", "child")+chain("child", "g", "grandchild"))
			writeClaude(t, root, "p/r/subagents/agent-grandchild.jsonl", claudeBody("grandchild", "grandchild"))
			destination := filepath.Join(dir, "history.db")
			lock, err := LockOperation(destination)
			must(t, err)
			defer lock.Close()
			db, err := OpenDB(destination)
			must(t, err)
			defer db.Close()
			input := Input{Source: SourceClaudeCode, Root: root}
			importClaudeTest(t, db, root)
			id, err := db.EnsureInput(input)
			must(t, err)
			rootREF := claudeREF(root, "r")
			childREF := claudeREF(root, "r", "child")
			grandREF := claudeREF(root, "r", "grandchild")
			checkRelations := func(conflicted bool) {
				t.Helper()
				r := requireResolution(t, db, rootREF)
				c := requireResolution(t, db, childREF)
				g := requireResolution(t, db, grandREF)
				if c.Self.RootREF != rootREF || c.GroupKey != r.GroupKey || c.Root == nil || c.Root.REF != rootREF || g.Parent == nil || g.Parent.REF != childREF || !reflect.DeepEqual(refs(c.Descendants), []string{childREF, grandREF}) {
					t.Fatalf("group or grandchild changed: child=%+v grandchild=%+v", c, g)
				}
				want := []string{rootREF, childREF, grandREF}
				if conflicted {
					want = []string{rootREF}
					if c.Self.ParentREF != "" || c.Parent != nil || len(r.Members) != 4 {
						t.Fatalf("conflict restored parent or lost grouping: %+v", c)
					}
				} else if c.Self.ParentREF != rootREF || c.Parent == nil || c.Parent.REF != rootREF {
					t.Fatalf("initial parent: %+v", c)
				}
				if !reflect.DeepEqual(refs(r.Descendants), want) {
					t.Fatalf("root descendants: %v want %v", refs(r.Descendants), want)
				}
			}
			checkRelations(false)
			ready, release := make(chan struct{}), make(chan struct{})
			var resume sync.Once
			done := make(chan error, 1)
			finished := false
			defer func() {
				resume.Do(func() { close(release) })
				if !finished {
					select {
					case <-done:
					case <-time.After(10 * time.Second):
						t.Error("snapshot import did not finish during cleanup")
					}
				}
			}()
			go func() {
				// Resolution runs after ScanFiles; the new sibling cannot enter this snapshot.
				result, err := importClaudeSnapshots(importWriter{db: db, importedAt: "2026-01-01T00:00:02Z"}, id, root, claudecode.NewAdapter(func(string) string { close(ready); <-release; return "" }), full)
				if err == nil && (result.FilesScanned != 3 || len(result.Errors) > 0 || len(result.UnparsedDiagnostics) > 0) {
					err = fmt.Errorf("snapshot import: %+v", result)
				}
				done <- err
			}()
			select {
			case <-ready:
			case <-time.After(10 * time.Second):
				t.Fatal("import did not reach snapshot read boundary")
			}
			path := "p/r/subagents/agent-sibling.jsonl"
			writeClaude(t, root, path, claudeBody("sibling", "sibling")+chain("sibling", "b", "child"))
			if later, err := LockOperation(destination); !errors.Is(err, ErrOperationBusy) {
				if later != nil {
					later.Close()
				}
				t.Fatalf("later import lock: %v", err)
			}
			resume.Do(func() { close(release) })
			select {
			case err := <-done:
				finished = true
				must(t, err)
			case <-time.After(10 * time.Second):
				t.Fatal("snapshot import did not finish")
			}
			state, err := db.GetImportState(id, filepath.Join(root, path))
			must(t, err)
			if state != nil {
				t.Fatalf("snapshot imported new sibling outside scan: %+v", state)
			}
			checkRelations(false)
			must(t, lock.Close())
			later, err := LockOperation(destination)
			must(t, err)
			defer later.Close()
			checkConflictDiagnostic := func(result *ImportResult) {
				t.Helper()
				if len(result.UnparsedDiagnostics) != 1 || result.UnparsedDiagnostics[0].Error() != `["r","child"]: conflicting direct parents; retained unresolved` {
					t.Fatalf("conflict diagnostic: %+v", result.UnparsedDiagnostics)
				}
			}
			result := importClaudeTest(t, db, root)
			if result.FilesImported != 1 {
				t.Fatalf("later sibling conflict: %+v", result)
			}
			checkConflictDiagnostic(result)
			checkRelations(true)
			result = importClaudeTest(t, db, root)
			if result.FilesImported != 0 || result.FilesSkipped != 4 {
				t.Fatalf("unchanged conflict: %+v", result)
			}
			checkConflictDiagnostic(result)
			checkRelations(true)
		})
	}
}

func TestCodexFullOperationLockPreservesLaterRollout(t *testing.T) {
	dir, err := CanonicalPath(t.TempDir(), "")
	must(t, err)
	root := filepath.Join(dir, "input")
	must(t, os.MkdirAll(root, 0700))
	rollout := func(id, body string) string {
		return `{"type":"session_meta","payload":{"id":"` + id + `","cwd":"/test"}}` + "\n" +
			`{"timestamp":"2026-01-01T00:00:01Z","type":"response_item","payload":{"type":"message","role":"user","content":[{"type":"input_text","text":"` + body + `"}]}}` + "\n"
	}
	must(t, os.WriteFile(filepath.Join(root, "rollout-original.jsonl"), []byte(rollout("original", "original")), 0600))
	destination := filepath.Join(dir, "history.db")
	lock, err := LockOperation(destination)
	must(t, err)
	defer lock.Close()
	db, err := OpenDB(destination)
	must(t, err)
	defer db.Close()
	input := Input{Source: SourceCodex, Root: root}
	id, err := db.EnsureInput(input)
	must(t, err)
	ready, release := make(chan struct{}), make(chan struct{})
	var resume sync.Once
	defer resume.Do(func() { close(release) })
	done := make(chan error, 1)
	go func() {
		// Repository resolution occurs during body loading, after the full file list and owner index.
		result, err := importCodexGroups(importWriter{db: db, importedAt: "2026-01-01T00:00:02Z"}, id, root, codex.NewAdapter(func(string) string { close(ready); <-release; return "" }), true)
		if err == nil && (result.FilesScanned != 1 || result.FilesImported != 1 || len(result.Errors) > 0) {
			err = fmt.Errorf("full import: %+v", result)
		}
		done <- err
	}()
	select {
	case <-ready:
	case <-time.After(10 * time.Second):
		t.Fatal("full did not reach body loading after scan")
	}
	path := filepath.Join(root, "rollout-later.jsonl")
	later := rollout("later", "later")
	must(t, os.WriteFile(path, []byte(later), 0600))
	if _, err := LockOperation(destination); !errors.Is(err, ErrOperationBusy) {
		t.Fatalf("later import: %v", err)
	}
	resume.Do(func() { close(release) })
	must(t, <-done)
	state, err := db.GetImportState(id, path)
	must(t, err)
	if state != nil {
		t.Fatalf("full imported rollout outside its scan: %+v", state)
	}
	must(t, lock.Close())
	lock, err = LockOperation(destination)
	must(t, err)
	defer lock.Close()
	result, err := testImport(db, ImportOptions{Inputs: []Input{input}, Source: ImportSource(SourceCodex.CLIName())})
	must(t, err)
	if result.FilesImported != 1 || result.FilesSkipped != 1 || len(result.Errors) > 0 {
		t.Fatalf("later import: %+v", result)
	}
	rows, err := db.db.Query(`SELECT content FROM messages ORDER BY content`)
	must(t, err)
	var bodies []string
	for rows.Next() {
		var body string
		must(t, rows.Scan(&body))
		bodies = append(bodies, body)
	}
	must(t, rows.Err())
	must(t, rows.Close())
	if !reflect.DeepEqual(bodies, []string{"later", "original"}) {
		t.Fatalf("bodies: %v", bodies)
	}
	state, err = db.GetImportState(id, path)
	must(t, err)
	hash, err := codex.HashFile(path, make([]byte, 4096))
	must(t, err)
	if state == nil || state.FileSize != int64(len(later)) || state.LastOffset != int64(len(later)) || state.ContentHash != hash {
		t.Fatalf("cursor: %+v", state)
	}
}
