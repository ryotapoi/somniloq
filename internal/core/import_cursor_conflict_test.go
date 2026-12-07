package core

import (
	"os"
	"reflect"
	"strings"
	"testing"
)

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
				r, err := Import(db, opts)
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
			r, err := Import(db, opts)
			must(t, err)
			assertConflict(r)
			if r.FilesImported != 0 || r.FilesFailed != r.FilesScanned {
				t.Fatalf("full import result: %+v", r)
			}
			if after := cursorFullSnapshot(t, db, inputID); !reflect.DeepEqual(before, after) {
				t.Fatal("full import changed the input on conflict")
			}

			opts.Full = false
			r, err = Import(db, opts)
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
				r, err = Import(db, opts)
				must(t, err)
				if r.FilesFailed != 1 || len(r.Errors) != 1 {
					t.Fatalf("differential import missed the saved conflict: %+v", r)
				}
				opts.Full = true
				r, err = Import(db, opts)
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
