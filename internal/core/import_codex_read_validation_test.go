package core

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/ryotapoi/somniloq/internal/ingest/codex"
)

func TestCodexFullReportsAllReadErrorsFromFirstFailedOwner(t *testing.T) {
	db, root := testDB(t), testTempDir(t)
	id, err := db.EnsureInput(Input{Source: SourceCodex, Root: root})
	must(t, err)
	paths := []string{filepath.Join(root, "a.jsonl"), filepath.Join(root, "b.jsonl"), filepath.Join(root, "c.jsonl")}
	for i, owner := range []string{"first", "first", "later"} {
		meta := fmt.Sprintf(`{"type":"session_meta","payload":{"id":%q}}`+"\n", owner)
		must(t, os.WriteFile(paths[i], []byte(meta), 0600))
	}
	adapter := codex.NewAdapter(func(string) string { return "" })
	index, errs := adapter.BuildImportIndex(paths)
	if len(errs) != 0 {
		t.Fatal(errs)
	}
	for _, path := range paths {
		must(t, os.Remove(path))
	}

	result, err := replaceCodexInput(importWriter{db: db, importedAt: "2099-01-01T00:00:00Z"}, id, root, prepareCodexInput(root, adapter.ForImportPass(), index), &ImportResult{FilesScanned: len(paths)})
	must(t, err)
	if len(result.Errors) != 2 || result.FilesFailed != len(paths) || result.FilesImported != 0 {
		t.Fatalf("result=%+v", result)
	}
	for i, cause := range result.Errors {
		var pathErr *os.PathError
		if !errors.Is(cause, os.ErrNotExist) || !errors.As(cause, &pathErr) || pathErr.Path != paths[i] {
			t.Errorf("error[%d]=%v, want missing file %s", i, cause, paths[i])
		}
	}
}

func TestCodexFullPreservesInputWhenIndexedOwnerDisappears(t *testing.T) {
	for _, tc := range []struct {
		name     string
		data     string
		multiple bool
	}{
		{"empty single rollout", "", false},
		{"unidentified among multiple rollouts", `{"type":"response_item","payload":{"type":"message","role":"user","content":[{"type":"input_text","text":"No owner"}]}}` + "\n", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db := testDB(t)
			root := testTempDir(t)
			names := []string{"child.jsonl", "root.jsonl"}
			if tc.multiple {
				names = append(names, "child-extra.jsonl")
			}
			var paths []string
			for _, name := range names {
				copyCodexFixture(t, root, name)
				paths = append(paths, filepath.Join(root, name))
			}
			runCodexImport(t, db, root, false)
			id, err := db.EnsureInput(Input{Source: SourceCodex, Root: root})
			must(t, err)
			oldMessages := map[string][]MessageRow{}
			oldSessions := map[string]*savedSession{}
			for _, owner := range []string{"child", "root"} {
				oldMessages[owner], err = db.GetMessages(id, SourceCodex, owner)
				must(t, err)
				oldSessions[owner], err = db.GetSession(id, SourceCodex, owner)
				must(t, err)
			}
			oldStates := map[string]*ImportState{}
			for _, path := range paths {
				oldStates[path], err = db.GetImportState(id, path)
				must(t, err)
			}
			adapter := codex.NewAdapter(func(string) string { return "" })
			index, errs := adapter.BuildImportIndex(paths)
			if len(errs) != 0 {
				t.Fatal(errs)
			}
			must(t, os.WriteFile(filepath.Join(root, "child.jsonl"), []byte(tc.data), 0600))
			result, err := replaceCodexInput(importWriter{db: db, importedAt: "2099-01-01T00:00:00Z"}, id, root, prepareCodexInput(root, adapter.ForImportPass(), index), &ImportResult{FilesScanned: len(paths)})
			must(t, err)
			if len(result.Errors) != 1 || result.FilesFailed != len(paths) || result.FilesImported != 0 {
				t.Fatalf("result=%+v", result)
			}
			for owner, before := range oldMessages {
				after, err := db.GetMessages(id, SourceCodex, owner)
				must(t, err)
				if !reflect.DeepEqual(after, before) {
					t.Fatalf("%s body changed: %+v", owner, after)
				}
				session, err := db.GetSession(id, SourceCodex, owner)
				must(t, err)
				if !reflect.DeepEqual(session, oldSessions[owner]) {
					t.Fatalf("%s session changed: %+v", owner, session)
				}
			}
			for path, before := range oldStates {
				after, err := db.GetImportState(id, path)
				must(t, err)
				if !reflect.DeepEqual(after, before) {
					t.Fatalf("%s cursor changed: %+v", path, after)
				}
			}
		})
	}
}

func TestCodexImportIndexKeepsUnidentifiedOwnerHandling(t *testing.T) {
	root := testTempDir(t)
	path := filepath.Join(root, "unidentified.jsonl")
	must(t, os.WriteFile(path, nil, 0600))
	adapter := codex.NewAdapter(func(string) string { return "" })
	index, errs := adapter.BuildImportIndex([]string{path})
	if len(errs) != 0 || len(index) != 1 {
		t.Fatalf("index=%v, errors=%v", index, errs)
	}
	pass := adapter.ForImportPass()
	_, _, errs = pass.BuildGroups(root, index[0], nil)
	if len(errs) != 0 {
		t.Fatalf("unchanged unidentified owner: %v", errs)
	}
	must(t, os.WriteFile(path, []byte(`{"type":"session_meta","payload":{"id":"new-owner"}}`+"\n"), 0600))
	_, _, errs = pass.BuildGroups(root, index[0], nil)
	if len(errs) != 1 {
		t.Fatalf("newly identified owner: %v", errs)
	}
}
