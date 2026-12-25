package main

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/ryotapoi/somniloq/internal/core"
)

func newCrossSourceSessionTestDB(t *testing.T) *fixtureDB {
	t.Helper()

	db := newFixtureDB(t)

	for _, source := range []core.Source{core.SourceClaudeCode, core.SourceCodex} {
		if err := db.insertSession(testInputID(t, db,
			source), core.SessionMeta{
			Source:    source,
			SessionID: "same-id",
			CWD:       "/Users/test/proj",
			RepoPath:  "/Users/test/proj",
			StartedAt: "2026-03-28T15:00:00Z",
		}, "2026-03-28T15:00:00Z"); err != nil {
			t.Fatalf("UpsertSession(%s): %v", source, err)
		}
	}

	return db
}

func TestSearchSessionRejectsInvalidAndMissingREF(t *testing.T) {
	for _, ref := range []string{"same-id", fixtureREF(core.SourceCodex, "absent")} {
		db := newCrossSourceSessionTestDB(t)
		var out, errOut bytes.Buffer
		code, err := searchCmd([]string{"--session", ref, "query"}, staticDB(db), config{}, &out, &errOut)
		if code != 2 || err == nil || out.Len() != 0 {
			t.Fatalf("search %q: %d %v %q", ref, code, err, out.String())
		}
	}
}

func TestResolveSessionREFReadFailure(t *testing.T) {
	db, err := staticDB(newCrossSourceSessionTestDB(t))()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var finished *core.Snapshot
	if err := db.ReadSnapshot(func(snapshot *core.Snapshot) error {
		finished = snapshot
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	ref := fixtureREF(core.SourceCodex, "same-id")
	var diagnostics bytes.Buffer
	resolved, code, err := resolveSessionREF(finished, ref, &diagnostics)
	if resolved != nil || code != 1 || !errors.Is(err, sql.ErrTxDone) || diagnostics.Len() != 0 {
		t.Fatalf("read failure: %+v %d %v %q", resolved, code, err, diagnostics.String())
	}
}

func TestSearchSessionCyclicDiagnosticsOnce(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for id, parent := range map[string]string{"A": "B", "B": "A"} {
		data := fmt.Sprintf(`{"type":"session_meta","payload":{"id":%q,"source":{"subagent":{"thread_spawn":{"parent_thread_id":%q}}}}}`+"\n"+`{"type":"response_item","payload":{"type":"message","role":"user","content":[{"type":"input_text","text":"needle"}]}}`+"\n", id, parent)
		if err := os.WriteFile(filepath.Join(root, id+".jsonl"), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	dbPath := filepath.Join(t.TempDir(), "history.db")
	result, err := importTestLogs(dbPath, core.ImportOptions{Inputs: []core.Input{{Source: core.SourceCodex, Root: root}}})
	if err != nil || len(result.Errors) != 0 {
		t.Fatalf("import: %+v %v", result, err)
	}
	a := core.IdentityREF(core.InputKey(core.SourceCodex, root), core.SourceCodex, `["A"]`)
	b := core.IdentityREF(core.InputKey(core.SourceCodex, root), core.SourceCodex, `["B"]`)
	diagnostics := []string{"unconfirmed cyclic parent: " + a, "unconfirmed cyclic parent: " + b}
	sort.Strings(diagnostics)
	var out, errOut bytes.Buffer
	code, err := searchCmd([]string{"--session", a, "--format", "json", "needle"}, readTestDB(dbPath), config{}, &out, &errOut)
	if code != 0 || err != nil || errOut.String() != strings.Join(diagnostics, "\n")+"\n" {
		t.Fatalf("search: %d %v diagnostics %q", code, err, errOut.String())
	}
	var page searchDetailJSON
	if err := json.Unmarshal(out.Bytes(), &page); err != nil {
		t.Fatal(err)
	}
	if page.Total != 1 || len(page.Items) != 1 || page.Items[0].REF != a {
		t.Fatalf("cyclic scope: %+v", page)
	}
}
