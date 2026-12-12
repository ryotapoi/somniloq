package core

import (
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
)

func TestCursorInvalidSessionIDs(t *testing.T) {
	for _, realFiles := range []bool{false, true} {
		name := "synthetic paths"
		if realFiles {
			name = "filesystem paths"
		}
		t.Run(name, func(t *testing.T) {
			db := testDB(t)
			root := testTempDir(t)
			input := Input{Source: SourceCursorAgent, Root: root}
			inputID, err := db.EnsureInput(input)
			must(t, err)
			opts := ImportOptions{Inputs: []Input{input}}
			validID := "会話\uFFFD"
			validPath := writeCursorFullFixture(t, root, validID, "valid body")
			contents, err := os.ReadFile(validPath)
			must(t, err)
			invalidPaths := []string{}
			for _, id := range []string{"会話\xfe", "会話\xff"} {
				path := filepath.Join(root, "project", "agent-transcripts", id, id+".jsonl")
				invalidPaths = append(invalidPaths, path)
				if realFiles {
					if err := os.Mkdir(filepath.Dir(path), 0o700); err != nil {
						t.Skipf("filesystem could not create the non-UTF-8 directory: %v", err)
					}
					must(t, os.WriteFile(path, contents, 0o600))
				}
			}
			size := int64(len(contents))
			must(t, db.UpsertImportState(inputID, ImportState{
				JSONLPath: invalidPaths[0], Source: SourceCursorAgent,
				FileSize: size, LastOffset: size, ImportedAt: timeNow(),
			}))
			adapter := cursorFullFailureAdapter{
				scan: func(string) ([]string, []error) {
					return append([]string{validPath}, invalidPaths...), nil
				},
				beforeProcess: func(path string) {
					if path != validPath {
						t.Errorf("unexpected path reached processing: %q", path)
					}
				},
			}
			assertInvalidPaths := func(result *ImportResult) {
				t.Helper()
				if len(result.Errors) != len(invalidPaths) || result.FilesSkipped != 0 || result.FilesScanned != 3 {
					t.Fatalf("unexpected import result: %+v", result)
				}
				for _, path := range invalidPaths {
					found := false
					for _, err := range result.Errors {
						found = found || (strings.Contains(err.Error(), strconv.Quote(path)) && strings.Contains(err.Error(), "UTF-8"))
					}
					if !found {
						t.Errorf("missing UTF-8 diagnostic for %q in %v", path, result.Errors)
					}
				}
			}

			var result *ImportResult
			if realFiles {
				result, err = testImport(db, opts)
			} else {
				result, err = importCursorFiles(importWriter{db: db, importedAt: timeNow()}, inputID, root, adapter)
			}
			must(t, err)
			assertInvalidPaths(result)
			if result.FilesImported != 1 || result.FilesFailed != 2 {
				t.Fatalf("differential import result: %+v", result)
			}
			messages, err := db.GetIdentityMessages(inputID, SourceCursorAgent, rootIdentity(validID))
			must(t, err)
			if len(messages) != 1 || messages[0].OriginPath != validPath || messages[0].Content != "valid body" {
				t.Fatalf("saved messages for valid ID %q: %+v", validID, messages)
			}
			before := cursorFullSnapshot(t, db, inputID)
			if len(before["sessions"]) != 1 || len(before["messages"]) != 1 || len(before["import_state"]) != 2 {
				t.Fatalf("differential import saved data from an invalid path: %v", before)
			}

			writeCursorFullFixture(t, root, validID, "full import would replace this body")
			opts.Full = true
			if realFiles {
				result, err = testImport(db, opts)
			} else {
				result, err = replaceCursorInput(importWriter{db: db, importedAt: timeNow()}, inputID, root, adapter)
			}
			must(t, err)
			assertInvalidPaths(result)
			if result.FilesImported != 0 || result.FilesFailed != 3 {
				t.Fatalf("full import result: %+v", result)
			}
			if after := cursorFullSnapshot(t, db, inputID); !reflect.DeepEqual(before, after) {
				t.Fatal("full import changed the input despite invalid session IDs")
			}
		})
	}
}

func TestCursorTranscriptPathConflicts(t *testing.T) {
	for _, scenario := range []string{"new DB", "both paths present", "only new path present", "legacy mixed paths"} {
		t.Run(scenario, func(t *testing.T) {
			db := testDB(t)
			root := testTempDir(t)
			input := Input{Source: SourceCursorAgent, Root: root}
			inputID, err := db.EnsureInput(input)
			must(t, err)
			opts := ImportOptions{Inputs: []Input{input}}
			oldPath := writeCursorTranscript(t, root, "old", "shared", "old body")
			if scenario != "new DB" {
				r, err := testImport(db, opts)
				must(t, err)
				if r.FilesImported != 1 || len(r.Errors) != 0 {
					t.Fatalf("initial import: %+v", r)
				}
			}
			newPath := writeCursorTranscript(t, root, "new", "shared", "new body")
			switch scenario {
			case "only new path present":
				must(t, os.Remove(oldPath))
			case "legacy mixed paths":
				must(t, db.InsertMessage(inputID, NormalizedMessage{
					UUID: "old-version-uuid", Source: SourceCursorAgent, SessionID: "shared",
					Role: "user", Content: "new body", Number: 1,
					OriginPath: newPath, OriginLine: 1, Membership: "body",
				}))
			}

			before := cursorFullSnapshot(t, db, inputID)
			oldState, err := db.GetImportState(inputID, oldPath)
			must(t, err)
			writeCursorTranscript(t, root, "new", "independent", "other body")
			assertConflict := func(r *ImportResult) {
				t.Helper()
				if len(r.Errors) != 1 || r.FilesSkipped != 0 {
					t.Fatalf("conflict result: %+v", r)
				}
				for _, want := range []string{`"shared"`, oldPath, newPath} {
					if !strings.Contains(r.Errors[0].Error(), want) {
						t.Errorf("diagnostic %q does not identify %q", r.Errors[0], want)
					}
				}
			}
			opts.Full = true
			r, err := testImport(db, opts)
			must(t, err)
			assertConflict(r)
			if r.FilesImported != 0 || r.FilesFailed != r.FilesScanned {
				t.Fatalf("full import result: %+v", r)
			}
			if after := cursorFullSnapshot(t, db, inputID); !reflect.DeepEqual(before, after) {
				t.Fatal("full import changed the input on conflict")
			}

			opts.Full = false
			r, err = testImport(db, opts)
			must(t, err)
			assertConflict(r)
			if r.FilesImported != 1 || r.FilesFailed != r.FilesScanned-1 {
				t.Fatalf("differential import result: %+v", r)
			}
			state, err := db.GetImportState(inputID, newPath)
			must(t, err)
			if state != nil {
				t.Fatal("differential import advanced the conflicting path's cursor")
			}
			state, err = db.GetImportState(inputID, oldPath)
			must(t, err)
			if !reflect.DeepEqual(state, oldState) {
				t.Fatal("differential import changed the saved path's cursor")
			}
			messages, err := db.GetIdentityMessages(inputID, SourceCursorAgent, rootIdentity("shared"))
			must(t, err)
			if len(messages) != len(before["messages"]) {
				t.Fatalf("differential import changed the number of saved messages: %d", len(messages))
			}
			if scenario != "new DB" && scenario != "legacy mixed paths" &&
				(messages[0].Number != 1 || messages[0].Content != "old body" || messages[0].OriginPath != oldPath) {
				t.Fatal("differential import changed the saved message")
			}

			if scenario == "legacy mixed paths" {
				must(t, os.Remove(newPath))
				r, err = testImport(db, opts)
				must(t, err)
				if r.FilesFailed != 1 || len(r.Errors) != 1 {
					t.Fatalf("differential import missed the saved conflict: %+v", r)
				}
				opts.Full = true
				r, err = testImport(db, opts)
				must(t, err)
				if r.FilesImported != 2 || len(r.Errors) != 0 {
					t.Fatalf("full recovery: %+v", r)
				}
				messages, err = db.GetIdentityMessages(inputID, SourceCursorAgent, rootIdentity("shared"))
				must(t, err)
				if len(messages) != 1 || messages[0].Number != 1 || messages[0].Content != "old body" || messages[0].OriginPath != oldPath {
					t.Fatal("full recovery did not restore the selected transcript")
				}
			}
		})
	}
}
