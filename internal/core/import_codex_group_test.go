package core

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/ryotapoi/somniloq/internal/ingest/codex"
)

func copyCodexFixture(t *testing.T, root, name string) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "ingest", "testdata", "v0.14.0", "codex", "input-a", name))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, name), data, 0600); err != nil {
		t.Fatal(err)
	}
}
func runCodexImport(t *testing.T, db *DB, root string, full bool) *ImportResult {
	t.Helper()
	r, err := testImport(db, ImportOptions{Inputs: []Input{{Source: SourceCodex, Root: root}}, Full: full})
	if err != nil || len(r.Errors) > 0 {
		t.Fatalf("import=%+v err=%v", r, err)
	}
	return r
}

func TestCodexBodylessRolloutsWaitForText(t *testing.T) {
	const blank = `{"type":"response_item","payload":{"type":"message","role":"user","content":[{"type":"input_text","text":"  \t\n"}]}}` + "\n"
	const image = `{"type":"response_item","payload":{"type":"message","role":"user","content":[{"type":"input_image","image_url":"data:image/png;base64,AA=="}]}}` + "\n"
	const first = `{"type":"response_item","payload":{"type":"message","role":"assistant","content":[{"type":"output_text","text":"First answer"}]}}` + "\n"
	const followup = `{"type":"response_item","payload":{"type":"message","role":"user","content":[{"type":"input_text","text":"Follow-up question"}]}}` + "\n"
	for _, full := range []bool{false, true} {
		t.Run(fmt.Sprintf("full=%t", full), func(t *testing.T) {
			db, root := testDB(t), testTempDir(t)
			id, err := db.EnsureInput(Input{Source: SourceCodex, Root: root})
			must(t, err)
			write := func(name, owner, records string) string {
				t.Helper()
				path := filepath.Join(root, name+".jsonl")
				meta := fmt.Sprintf(`{"type":"session_meta","payload":{"id":%q}}`+"\n", owner)
				must(t, os.WriteFile(path, []byte(meta+records), 0600))
				return path
			}
			checkCursor := func(path string, want bool) {
				t.Helper()
				state, err := db.GetImportState(id, path)
				must(t, err)
				if (state != nil) != want {
					t.Errorf("%s cursor=%+v, want present=%t", filepath.Base(path), state, want)
				}
			}
			checkMessages := func(owner string, want ...string) {
				t.Helper()
				rows, err := db.GetMessages(id, SourceCodex, owner)
				must(t, err)
				if len(rows) != len(want) {
					t.Fatalf("%s messages=%+v, want %v", owner, rows, want)
				}
				for i, row := range rows {
					if row.Content != want[i] || row.Number != i+1 {
						t.Errorf("%s message=%+v, want message %d with content %q", owner, row, i+1, want[i])
					}
				}
			}
			empty := map[string]string{
				"blank": write("blank", "blank", blank),
				"image": write("image", "image", image),
				"meta":  write("meta", "meta", ""),
			}
			body := write("mixed-a", "mixed", first)
			pending := write("mixed-b", "mixed", image)
			runCodexImport(t, db, root, full)
			for owner, path := range empty {
				session, err := db.GetSession(id, SourceCodex, owner)
				must(t, err)
				if session != nil {
					t.Errorf("%s has an empty conversation: %+v", owner, session)
				}
				checkCursor(path, false)
			}
			checkMessages("mixed", "First answer")
			checkCursor(body, true)
			checkCursor(pending, false)

			f, err := os.OpenFile(pending, os.O_WRONLY|os.O_APPEND, 0600)
			must(t, err)
			_, err = f.WriteString(followup)
			must(t, err)
			must(t, f.Close())
			for range 2 {
				runCodexImport(t, db, root, false)
				checkMessages("mixed", "First answer", "Follow-up question")
				checkCursor(pending, true)
			}
		})
	}
}

func TestCodexImportsSiblingWhileBodylessRolloutHasUnfinishedTail(t *testing.T) {
	const meta = `{"type":"session_meta","payload":{"id":"owner"}}` + "\n"
	const image = `{"type":"response_item","payload":{"type":"message","role":"user","content":[{"type":"input_image","image_url":"data:image/png;base64,AA=="}]}}` + "\n"
	line := func(body string) string {
		return fmt.Sprintf(`{"type":"response_item","payload":{"type":"message","role":"user","content":[{"type":"input_text","text":%q}]}}`+"\n", body)
	}
	db, root := testDB(t), testTempDir(t)
	id, err := db.EnsureInput(Input{Source: SourceCodex, Root: root})
	must(t, err)
	body, pending := filepath.Join(root, "body.jsonl"), filepath.Join(root, "pending.jsonl")
	checkMessages := func(want ...string) {
		t.Helper()
		rows, err := db.GetMessages(id, SourceCodex, "owner")
		must(t, err)
		var texts []string
		for _, row := range rows {
			texts = append(texts, row.Content)
		}
		if !slices.Equal(texts, want) {
			t.Fatalf("messages=%q, want %q", texts, want)
		}
	}
	completed := line("Completed tail")
	unfinished := completed[:len(completed)-6]
	must(t, os.WriteFile(pending, []byte(meta+image+unfinished), 0600))
	for _, records := range [][]string{{"First"}, {"First", "Second"}} {
		var data strings.Builder
		data.WriteString(meta)
		for _, text := range records {
			data.WriteString(line(text))
		}
		must(t, os.WriteFile(body, []byte(data.String()), 0600))
		result := runCodexImport(t, db, root, false)
		if result.UnparsedLines != 1 || len(result.UnparsedDiagnostics) != 1 || !strings.HasPrefix(result.UnparsedDiagnostics[0].Error(), pending+":3: ") {
			t.Fatalf("unfinished tail diagnostics=%+v", result)
		}
		state, err := db.GetImportState(id, pending)
		must(t, err)
		if state != nil {
			t.Fatalf("unfinished rollout cursor=%+v", state)
		}
		checkMessages(records...)
	}
	must(t, os.WriteFile(pending, []byte(meta+image+completed), 0600))
	runCodexImport(t, db, root, false)
	checkMessages("First", "Second", "Completed tail")
	oldCursor, err := db.GetImportState(id, pending)
	must(t, err)
	if oldCursor == nil {
		t.Fatal("completed rollout has no cursor")
	}
	must(t, os.WriteFile(body, []byte(meta+line("First")+line("Second")+line("Third")), 0600))
	must(t, os.WriteFile(pending, []byte(meta+image+unfinished), 0600))
	runCodexImport(t, db, root, false)
	checkMessages("First", "Second", "Third", "Completed tail")
	state, err := db.GetImportState(id, pending)
	must(t, err)
	if !reflect.DeepEqual(state, oldCursor) {
		t.Fatalf("unfinished rollout changed old cursor from %+v to %+v", oldCursor, state)
	}

	must(t, os.WriteFile(body, []byte(meta+line("First")+line("Second")+line("Third")+line("Fourth")), 0600))
	must(t, os.WriteFile(pending, []byte(meta+image+"{broken}\n"+unfinished), 0600))
	result, err := testImport(db, ImportOptions{Inputs: []Input{{Source: SourceCodex, Root: root}}})
	must(t, err)
	if result.FilesFailed != 2 || result.UnparsedLines != 2 || len(result.Errors) != 1 {
		t.Fatalf("malformed rollout result=%+v", result)
	}
	checkMessages("First", "Second", "Third", "Completed tail")
	state, err = db.GetImportState(id, pending)
	must(t, err)
	if !reflect.DeepEqual(state, oldCursor) {
		t.Fatalf("malformed rollout changed cursor from %+v to %+v", oldCursor, state)
	}
}

func TestCodexMetadataFromBodylessRolloutWithUnfinishedTail(t *testing.T) {
	const image = `{"type":"response_item","payload":{"type":"message","role":"user","content":[{"type":"input_image","image_url":"data:image/png;base64,AA=="}]}}` + "\n"
	const text = `{"type":"response_item","payload":{"type":"message","role":"user","content":[{"type":"input_text","text":"Saved message"}]}}` + "\n"
	for _, full := range []bool{false, true} {
		for _, conflict := range []bool{false, true} {
			t.Run(fmt.Sprintf("full=%t/conflict=%t", full, conflict), func(t *testing.T) {
				db, root := testDB(t), testTempDir(t)
				id, err := db.EnsureInput(Input{Source: SourceCodex, Root: root})
				must(t, err)
				meta := func(parent, cwd string) string {
					return fmt.Sprintf(`{"type":"session_meta","payload":{"id":"owner","cwd":%q,"source":{"subagent":{"thread_spawn":{"parent_thread_id":%q}}}}}`+"\n", cwd, parent)
				}
				parent := "parent-a"
				if conflict {
					parent = "parent-b"
				}
				pending := filepath.Join(root, "a.jsonl")
				must(t, os.WriteFile(pending, []byte(meta("parent-a", "/preferred")+image+`{"type":`), 0600))
				must(t, os.WriteFile(filepath.Join(root, "b.jsonl"), []byte(meta(parent, "/later")+text), 0600))
				result, err := testImport(db, ImportOptions{Inputs: []Input{{Source: SourceCodex, Root: root}}, Full: full})
				must(t, err)
				session, err := db.GetSession(id, SourceCodex, "owner")
				must(t, err)
				if conflict {
					if result.FilesFailed != 2 || len(result.Errors) != 1 || session != nil {
						t.Fatalf("conflicting parent result=%+v session=%+v", result, session)
					}
					return
				}
				if len(result.Errors) != 0 || result.UnparsedLines != 1 || session == nil || session.CWD != "/preferred" || session.ParentSessionID != "parent-a" {
					t.Fatalf("preferred metadata result=%+v session=%+v", result, session)
				}
				messages, err := db.GetMessages(id, SourceCodex, "owner")
				must(t, err)
				if len(messages) != 1 {
					t.Fatalf("messages = %+v, want one", messages)
				}
				state, err := db.GetImportState(id, pending)
				must(t, err)
				if state != nil {
					t.Fatalf("unfinished rollout cursor=%+v", state)
				}
			})
		}
	}
}

func TestCodexImportsAppendWithNewMalformedRollout(t *testing.T) {
	const meta = `{"type":"session_meta","payload":{"id":"owner"}}` + "\n"
	line := func(body string) string {
		return fmt.Sprintf(`{"type":"response_item","payload":{"type":"message","role":"user","content":[{"type":"input_text","text":%q}]}}`+"\n", body)
	}
	for _, tc := range []struct{ name, record string }{
		{"terminated invalid JSON", "{\n"},
		{"complete record without newline", `{"type":"response_item","payload":{"type":"message","role":"user","content":{}}}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db, root := testDB(t), testTempDir(t)
			id, err := db.EnsureInput(Input{Source: SourceCodex, Root: root})
			must(t, err)
			body, malformed := filepath.Join(root, "body.jsonl"), filepath.Join(root, "malformed.jsonl")
			must(t, os.WriteFile(body, []byte(meta+line("Saved message")), 0600))
			runCodexImport(t, db, root, false)
			f, err := os.OpenFile(body, os.O_WRONLY|os.O_APPEND, 0600)
			must(t, err)
			_, err = f.WriteString(line("Appended message"))
			must(t, err)
			must(t, f.Close())
			must(t, os.WriteFile(malformed, []byte(meta+tc.record), 0600))

			for range 2 {
				result := runCodexImport(t, db, root, false)
				if result.FilesFailed != 0 || result.UnparsedLines != 1 || len(result.UnparsedDiagnostics) != 1 ||
					!strings.HasPrefix(result.UnparsedDiagnostics[0].Error(), malformed+":2: ") {
					t.Fatalf("malformed rollout result=%+v", result)
				}
				rows, err := db.GetMessages(id, SourceCodex, "owner")
				must(t, err)
				if len(rows) != 2 || rows[0].Content != "Saved message" || rows[1].Content != "Appended message" {
					t.Fatalf("messages=%+v, want saved and appended messages once each", rows)
				}
				state, err := db.GetImportState(id, malformed)
				must(t, err)
				if state != nil {
					t.Fatalf("malformed rollout cursor=%+v", state)
				}
			}
		})
	}
}

func TestCodexImportDiagnosticOrderAndLimit(t *testing.T) {
	root := testTempDir(t)
	first, second, third := filepath.Join(root, "a.jsonl"), filepath.Join(root, "b.jsonl"), filepath.Join(root, "c.jsonl")
	meta := func(owner string) string {
		return fmt.Sprintf(`{"type":"session_meta","payload":{"id":%q,"subagent_history_start_ordinal":3}}`+"\n", owner)
	}
	const unresolved = `{"type":"response_item","payload":{"type":"message","role":"assistant","content":[{"type":"output_text","text":"Unresolved"}]}}` + "\n"
	const body = `{"type":"response_item","ordinal":3,"payload":{"type":"message","role":"assistant","content":[{"type":"output_text","text":"Body"}]}}` + "\n"
	must(t, os.WriteFile(first, []byte(meta("first")+unresolved+"{\n"+strings.Repeat("\n", 6)+"{\n"+body), 0600))
	must(t, os.WriteFile(second, []byte(meta("second")+"{\n"+unresolved+"{\n"+body), 0600))
	must(t, os.WriteFile(third, []byte(meta("first")+unresolved+strings.Repeat("{\n", 3)+body), 0600))
	want := []string{
		"a.jsonl:2: explicit inheritance boundary with missing ordinal; retained unresolved",
		fmt.Sprintf("%s:3: unexpected end of JSON input", first),
		fmt.Sprintf("%s:10: unexpected end of JSON input", first),
		fmt.Sprintf("%s:2: unexpected end of JSON input", second),
		"b.jsonl:3: explicit inheritance boundary with missing ordinal; retained unresolved",
	}
	checkDiagnostics := func(t *testing.T, got []error, want []string) {
		t.Helper()
		if !slices.EqualFunc(got, want, func(diagnostic error, text string) bool { return diagnostic.Error() == text }) {
			t.Fatalf("diagnostics =\n%q\nwant\n%q", got, want)
		}
	}
	for _, full := range []bool{false, true} {
		t.Run(fmt.Sprintf("full=%t", full), func(t *testing.T) {
			db := testDB(t)
			r := runCodexImport(t, db, root, full)
			if r.FilesImported != 3 || r.UnparsedLines != 7 {
				t.Fatalf("import result = %+v", r)
			}
			checkDiagnostics(t, r.UnparsedDiagnostics, want)
			r = runCodexImport(t, db, root, false)
			if r.FilesSkipped != 3 || r.UnparsedLines != 0 {
				t.Fatalf("unchanged import result = %+v", r)
			}
			checkDiagnostics(t, r.UnparsedDiagnostics, nil)
		})
	}
	const laterMessage = `{"type":"response_item","payload":{"type":"message","id":"duplicate","role":"user","content":[{"type":"input_text","text":"%s"}]}}` + "\n"
	later := filepath.Join(root, "d.jsonl")
	must(t, os.WriteFile(later, []byte(`{"type":"session_meta","payload":{"id":"later"}}`+"\n"+
		fmt.Sprintf(laterMessage, "first body")+fmt.Sprintf(laterMessage, "conflicting body")), 0600))
	for _, write := range []struct {
		table     string
		predicate string
	}{
		{"messages", "NEW.session_id='second'"},
		{"import_state", "NEW.jsonl_path LIKE '%b.jsonl'"},
	} {
		t.Run("full write rollback/"+write.table, func(t *testing.T) {
			db := testDB(t)
			_, err := db.db.Exec(fmt.Sprintf(`CREATE TRIGGER fail_second BEFORE INSERT ON %s WHEN %s BEGIN SELECT RAISE(ABORT,'injected write failure'); END`, write.table, write.predicate))
			must(t, err)
			r, err := testImport(db, ImportOptions{Inputs: []Input{{Source: SourceCodex, Root: root}}, Full: true})
			must(t, err)
			if r.FilesImported != 0 || r.FilesFailed != 4 || r.UnparsedLines != 7 || len(r.Errors) != 1 ||
				!strings.Contains(r.Errors[0].Error(), "injected write failure") {
				t.Fatalf("import result = %+v", r)
			}
			checkDiagnostics(t, r.UnparsedDiagnostics, []string{
				fmt.Sprintf("%s:3: unexpected end of JSON input", first),
				fmt.Sprintf("%s:10: unexpected end of JSON input", first),
				fmt.Sprintf("%s:2: unexpected end of JSON input", second),
				fmt.Sprintf("%s:4: unexpected end of JSON input", second),
				fmt.Sprintf("%s:3: unexpected end of JSON input", third),
			})
		})
	}
}

func TestCodexCanonicalGroupRebuildAndConflictRollback(t *testing.T) {
	db := testDB(t)
	root := testTempDir(t)
	for _, name := range []string{"child-extra.jsonl", "child.jsonl"} {
		copyCodexFixture(t, root, name)
	}
	runCodexImport(t, db, root, false)
	id, err := db.EnsureInput(Input{Source: SourceCodex, Root: root})
	if err != nil {
		t.Fatal(err)
	}
	read := func() []MessageRow {
		t.Helper()
		resolved := requireResolution(t, db, relationREF(root, SourceCodex, "child"))
		rows, err := db.GetIdentityMessages(resolved.Self.InputID, resolved.Self.Source, resolved.Self.Identity)
		if err != nil {
			t.Fatal(err)
		}
		return rows
	}
	before := read()
	if len(before) != 3 || before[0].PayloadID != "c1" || before[1].PayloadID != "c3" || before[2].PayloadID != "c2" {
		t.Fatalf("merged=%+v", before)
	}
	var importedAt string
	if err := db.db.QueryRow("SELECT imported_at FROM sessions WHERE session_id='child'").Scan(&importedAt); err != nil {
		t.Fatal(err)
	}
	if r := runCodexImport(t, db, root, false); r.FilesSkipped != 2 {
		t.Fatalf("unchanged=%+v", r)
	}
	var afterTime string
	db.db.QueryRow("SELECT imported_at FROM sessions WHERE session_id='child'").Scan(&afterTime)
	if afterTime != importedAt {
		t.Fatal("unchanged import changed imported_at")
	}
	appendData, err := os.ReadFile(filepath.Join("..", "ingest", "testdata", "v0.14.0", "resume", "forward-rollout-append.txt"))
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, "child-extra.jsonl")
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.Write(appendData)
	f.Close()
	if err != nil {
		t.Fatal(err)
	}
	runCodexImport(t, db, root, false)
	after := read()
	if len(after) != 4 || after[2].PayloadID != "c4" || after[3].PayloadID != "c2" {
		t.Fatalf("forward append=%+v", after)
	}
	for i, m := range after {
		if m.Number != i+1 {
			t.Fatalf("number %+v", m)
		}
	}
	runCodexImport(t, db, root, true)
	if got := read(); !reflect.DeepEqual(got, after) {
		t.Fatalf("full=%+v want=%+v", got, after)
	}
	oldState, err := db.GetImportState(id, path)
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	data = []byte(strings.Replace(string(data), "Child answer", "Other answer", 1))
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	for _, full := range []bool{false, true} {
		r, err := testImport(db, ImportOptions{Inputs: []Input{{Source: SourceCodex, Root: root}}, Full: full})
		if err != nil || r.FilesFailed != 2 || len(r.Errors) != 1 {
			t.Fatalf("conflict=%+v %v", r, err)
		}
		if got := read(); !reflect.DeepEqual(got, after) {
			t.Fatalf("conflict changed body %+v", got)
		}
		state, _ := db.GetImportState(id, path)
		if !reflect.DeepEqual(state, oldState) {
			t.Fatal("conflict advanced state")
		}
	}
}

func TestCodexChildFirstParentLaterInputIsolationAndUnresolved(t *testing.T) {
	db := testDB(t)
	a, b := testTempDir(t), testTempDir(t)
	data, err := os.ReadFile(filepath.Join("..", "ingest", "testdata", "v0.14.0", "codex", "input-b", "root.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(b, "root.jsonl"), data, 0600)
	runCodexImport(t, db, b, false)
	for _, name := range []string{"child.jsonl", "grandchild.jsonl", "missing-ordinal.jsonl", "no-boundary.jsonl"} {
		copyCodexFixture(t, a, name)
	}
	r := runCodexImport(t, db, a, false)
	if len(r.UnparsedDiagnostics) != 1 {
		t.Fatalf("unresolved diagnostics=%+v", r)
	}
	id, _ := db.EnsureInput(Input{Source: SourceCodex, Root: a})
	child, err := db.GetSession(id, SourceCodex, "child")
	if err != nil || child.ParentSessionID != "root" {
		t.Fatalf("child=%+v %v", child, err)
	}
	parent, err := db.GetSession(id, SourceCodex, "root")
	if err != nil || parent != nil {
		t.Fatalf("cross input parent %+v %v", parent, err)
	}
	messages, err := db.GetMessages(id, SourceCodex, "child")
	if err != nil || len(messages) != 2 || messages[0].Content != "Child answer" {
		t.Fatalf("child body=%+v %v", messages, err)
	}
	var unresolved int
	db.db.QueryRow("SELECT COUNT(*) FROM messages WHERE input_id=? AND session_id='unknown-owner' AND membership='unresolved' AND number=0", id).Scan(&unresolved)
	if unresolved != 1 {
		t.Fatal("unresolved original not preserved")
	}
	unknown, _ := db.GetSession(id, SourceCodex, "unknown-owner")
	unknownBody, err := db.GetMessages(id, SourceCodex, "unknown-owner")
	if err != nil || unknown.StartedAt != "" || len(unknownBody) != 0 {
		t.Fatalf("unresolved activity %+v %+v %v", unknown, unknownBody, err)
	}
	copyCodexFixture(t, a, "root.jsonl")
	runCodexImport(t, db, a, false)
	later, _ := db.GetSession(id, SourceCodex, "child")
	got, _ := db.GetMessages(id, SourceCodex, "child")
	if later.REF != child.REF || !reflect.DeepEqual(got, messages) {
		t.Fatal("parent arrival changed child")
	}
	parent, _ = db.GetSession(id, SourceCodex, "root")
	if parent == nil {
		t.Fatal("same input parent missing")
	}
	old, _ := db.GetMessages(id, SourceCodex, "old-child")
	for _, m := range old {
		if m.Timestamp != "" {
			t.Fatal("unknown timestamp filled")
		}
	}
}

func TestCodexGroupStorageFailureRollsBackAllCursors(t *testing.T) {
	db := testDB(t)
	root := testTempDir(t)
	for _, name := range []string{"child-extra.jsonl", "child.jsonl"} {
		copyCodexFixture(t, root, name)
	}
	runCodexImport(t, db, root, false)
	id, _ := db.EnsureInput(Input{Source: SourceCodex, Root: root})
	before, _ := db.GetMessages(id, SourceCodex, "child")
	states := map[string]*ImportState{}
	for _, name := range []string{"child-extra.jsonl", "child.jsonl"} {
		path := filepath.Join(root, name)
		states[path], _ = db.GetImportState(id, path)
	}
	_, err := db.db.Exec(`CREATE TRIGGER fail_group BEFORE INSERT ON messages WHEN NEW.payload_id='c4' BEGIN SELECT RAISE(ABORT,'injected group write failure'); END`)
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join("..", "ingest", "testdata", "v0.14.0", "resume", "forward-rollout-append.txt"))
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, "child-extra.jsonl")
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal(err)
	}
	f.Write(data)
	f.Close()
	for _, full := range []bool{false, true} {
		r, err := testImport(db, ImportOptions{Inputs: []Input{{Source: SourceCodex, Root: root}}, Full: full})
		if err != nil || len(r.Errors) != 1 || r.FilesFailed != 2 {
			t.Fatalf("failure=%+v %v", r, err)
		}
		after, _ := db.GetMessages(id, SourceCodex, "child")
		if !reflect.DeepEqual(after, before) {
			t.Fatalf("body after failure %+v", after)
		}
		for path, old := range states {
			state, _ := db.GetImportState(id, path)
			if !reflect.DeepEqual(state, old) {
				t.Fatalf("cursor changed %s", path)
			}
		}
	}
}

func TestCodexSameSizeEditAndEarlierNewRolloutMatchFreshImport(t *testing.T) {
	db := testDB(t)
	root := testTempDir(t)
	copyCodexFixture(t, root, "child.jsonl")
	runCodexImport(t, db, root, false)
	path := filepath.Join(root, "child.jsonl")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	metadataEdited := strings.Replace(string(data), "/fixtures/project", "/fixtures/projecX", 1)
	if len(metadataEdited) != len(data) {
		t.Fatal("metadata edit must keep size")
	}
	must(t, os.WriteFile(path, []byte(metadataEdited), 0600))
	runCodexImport(t, db, root, false)
	id, _ := db.EnsureInput(Input{Source: SourceCodex, Root: root})
	meta, err := db.GetSession(id, SourceCodex, "child")
	if err != nil || meta.CWD != "/fixtures/projecX" {
		t.Fatalf("same-size metadata edit: %+v %v", meta, err)
	}
	data = []byte(metadataEdited)
	edited := strings.Replace(string(data), "Child follow-up", "Other follow-up", 1)
	if len(edited) != len(data) {
		t.Fatal("test edit must keep size")
	}
	os.WriteFile(path, []byte(edited), 0600)
	runCodexImport(t, db, root, false)
	copyCodexFixture(t, root, "child-extra.jsonl")
	runCodexImport(t, db, root, false)
	got, _ := db.GetMessages(id, SourceCodex, "child")
	if len(got) != 3 || got[2].Content != "Other follow-up" {
		t.Fatalf("edit/new rollout=%+v", got)
	}
	fresh := testDB(t)
	runCodexImport(t, fresh, root, false)
	freshID, _ := fresh.EnsureInput(Input{Source: SourceCodex, Root: root})
	want, _ := fresh.GetMessages(freshID, SourceCodex, "child")
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("incremental=%+v fresh=%+v", got, want)
	}
}

func TestCodexImportKeepsSavedOwnersWhenReadIsIncomplete(t *testing.T) {
	line := func(id, body string) string {
		return `{"type":"session_meta","payload":{"id":"` + id + `","cwd":"/fixture"}}` + "\n" +
			`{"type":"response_item","payload":{"type":"message","role":"user","content":[{"type":"input_text","text":"` + body + `"}]}}` + "\n"
	}
	for _, phase := range []string{"preflight", "later_normal", "later_full"} {
		t.Run(phase, func(t *testing.T) {
			if phase == "preflight" && (runtime.GOOS == "windows" || os.Geteuid() == 0) {
				t.Skip("requires an unreadable regular file via chmod")
			}
			db := testDB(t)
			root := testTempDir(t)
			a, b := filepath.Join(root, "a.jsonl"), filepath.Join(root, "b.jsonl")
			must(t, os.WriteFile(a, []byte(line("a", "old-a")), 0600))
			must(t, os.WriteFile(b, []byte(line("b", "old-b")), 0600))
			runCodexImport(t, db, root, false)
			id, err := db.EnsureInput(Input{Source: SourceCodex, Root: root})
			must(t, err)
			oldState, err := db.GetImportState(id, b)
			must(t, err)
			must(t, os.WriteFile(a, []byte(line("a", "new-a")), 0600))
			if phase == "preflight" {
				must(t, os.Chmod(b, 0o000))
			}
			resolver := func(string) string {
				if phase != "preflight" {
					must(t, os.Remove(b))
				}
				return ""
			}
			r, err := importCodexGroups(importWriter{db: db, importedAt: "2026-01-01T00:00:00Z"}, id, root, codex.NewAdapter(resolver), phase == "later_full")
			must(t, err)
			if len(r.Errors) == 0 || r.FilesFailed == 0 {
				t.Fatalf("result=%+v", r)
			}
			got, err := db.GetMessages(id, SourceCodex, "b")
			must(t, err)
			if len(got) != 1 || got[0].Content != "old-b" {
				t.Fatalf("saved b=%+v", got)
			}
			state, err := db.GetImportState(id, b)
			must(t, err)
			if !reflect.DeepEqual(state, oldState) {
				t.Fatalf("b cursor changed: %+v", state)
			}
			if phase != "later_normal" {
				got, err := db.GetMessages(id, SourceCodex, "a")
				must(t, err)
				if len(got) != 1 || got[0].Content != "old-a" {
					t.Fatalf("saved a=%+v", got)
				}
			}
		})
	}
}

func TestCodexImportSkipsUnchangedGroupBeforeRepositoryResolution(t *testing.T) {
	db := testDB(t)
	root := testTempDir(t)
	for _, id := range []string{"a", "b"} {
		data := `{"type":"session_meta","payload":{"id":"` + id + `","cwd":"/same"}}` + "\n" +
			`{"type":"response_item","payload":{"type":"message","role":"user","content":[{"type":"input_text","text":"body"}]}}` + "\n"
		must(t, os.WriteFile(filepath.Join(root, id+".jsonl"), []byte(data), 0600))
	}
	id, err := db.EnsureInput(Input{Source: SourceCodex, Root: root})
	must(t, err)
	calls := 0
	adapter := codex.NewAdapter(func(string) string { calls++; return "/same" })
	for pass := 1; pass <= 2; pass++ {
		r, err := importCodexGroups(importWriter{db: db, importedAt: "2026-01-01T00:00:00Z"}, id, root, adapter, false)
		must(t, err)
		if len(r.Errors) != 0 || calls != 1 || (pass == 2 && r.FilesSkipped != 2) {
			t.Fatalf("pass=%d result=%+v resolver calls=%d", pass, r, calls)
		}
	}
}

func TestCodexImportDoesNotEarlySkipWhenSavedRolloutIsMissing(t *testing.T) {
	db := testDB(t)
	root := testTempDir(t)
	for _, owner := range []string{"a", "b"} {
		data := `{"type":"session_meta","payload":{"id":"` + owner + `","cwd":"/same"}}` + "\n" +
			`{"type":"response_item","payload":{"type":"message","role":"user","content":[{"type":"input_text","text":"body"}]}}` + "\n"
		must(t, os.WriteFile(filepath.Join(root, owner+".jsonl"), []byte(data), 0600))
	}
	runCodexImport(t, db, root, false)
	id, err := db.EnsureInput(Input{Source: SourceCodex, Root: root})
	must(t, err)
	missing := filepath.Join(root, "b.jsonl")
	oldState, err := db.GetImportState(id, missing)
	must(t, err)
	must(t, os.Remove(missing))
	calls := 0
	result, err := importCodexGroups(importWriter{db: db, importedAt: "later"}, id, root, codex.NewAdapter(func(string) string {
		calls++
		return ""
	}), false)
	must(t, err)
	if len(result.Errors) != 0 || calls != 1 {
		t.Fatalf("result=%+v resolver calls=%d", result, calls)
	}
	state, err := db.GetImportState(id, missing)
	must(t, err)
	if !reflect.DeepEqual(state, oldState) {
		t.Fatalf("removed rollout state changed: %+v", state)
	}
}

func TestCodexRootSourceStringVariantsNormalAndFull(t *testing.T) {
	for _, source := range []string{"cli", "vscode", "exec", "mcp"} {
		t.Run(source, func(t *testing.T) {
			db := testDB(t)
			root := testTempDir(t)
			data := `{"type":"session_meta","timestamp":"2026-10-01T00:00:00Z","payload":{"id":"root","source":"` + source + `","cwd":"/fixtures/project","cli_version":"root-version"}}` + "\n" +
				`{"type":"response_item","payload":{"type":"message","role":"user","content":[{"type":"input_text","text":"Root source variant"}]} }` + "\n"
			path := filepath.Join(root, "root.jsonl")
			if err := os.WriteFile(path, []byte(data), 0600); err != nil {
				t.Fatal(err)
			}
			var ref string
			for _, full := range []bool{false, true} {
				result := runCodexImport(t, db, root, full)
				if result.UnparsedLines != 0 || len(result.UnparsedDiagnostics) != 0 || result.FilesImported != 1 {
					t.Fatalf("full=%v result=%+v", full, result)
				}
				inputID, _ := db.EnsureInput(Input{Source: SourceCodex, Root: root})
				session, err := db.GetSession(inputID, SourceCodex, "root")
				if err != nil || session == nil {
					t.Fatalf("full=%v session=%+v err=%v", full, session, err)
				}
				if session.CWD != "/fixtures/project" || session.ParentREF != "" || session.ParentIdentity != "" {
					t.Fatalf("root metadata %+v", session)
				}
				if ref != "" && ref != session.REF {
					t.Fatal("full changed REF")
				}
				ref = session.REF
				resolved, err := db.LookupSessionREF(ref)
				if err != nil || resolved == nil || resolved.SessionID != "root" {
					t.Fatalf("REF=%+v err=%v", resolved, err)
				}
				messages, err := db.GetMessages(inputID, SourceCodex, "root")
				if err != nil || len(messages) != 1 || messages[0].Content != "Root source variant" || messages[0].Number != 1 || messages[0].Timestamp != "" {
					t.Fatalf("messages=%+v err=%v", messages, err)
				}
			}
		})
	}
}

func TestCodexMetadataOnlyEditRebuildsOwner(t *testing.T) {
	priorClock := timeNow
	timeNow = func() string { return "2026-10-01T00:00:00Z" }
	defer func() { timeNow = priorClock }()
	db := testDB(t)
	root := testTempDir(t)
	meta := `{"type":"session_meta","payload":{"id":"owner","cwd":"/fixtures/project"}}` + "\n"
	write := func(name, body string) {
		t.Helper()
		data := meta
		if body != "" {
			data += `{"type":"response_item","payload":{"type":"message","role":"user","content":[{"type":"input_text","text":"` + body + `"}]}}` + "\n"
		}
		if err := os.WriteFile(filepath.Join(root, name), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	id, err := db.EnsureInput(Input{Source: SourceCodex, Root: root})
	if err != nil {
		t.Fatal(err)
	}
	read := func() []MessageRow {
		t.Helper()
		rows, err := db.GetMessages(id, SourceCodex, "owner")
		if err != nil {
			t.Fatal(err)
		}
		return rows
	}
	write("a.jsonl", "")
	runCodexImport(t, db, root, false)
	if state, err := db.GetImportState(id, filepath.Join(root, "a.jsonl")); err != nil || state != nil {
		t.Fatalf("new prefix advanced cursor: %+v %v", state, err)
	}
	write("a.jsonl", "Old a body")
	write("b.jsonl", "Remaining b body")
	runCodexImport(t, db, root, false)
	if rows := read(); len(rows) != 2 || rows[0].Number != 1 || rows[1].Number != 2 {
		t.Fatalf("initial body=%+v", rows)
	}
	for _, name := range []string{"a.jsonl", "b.jsonl"} {
		write(name, "")
		runCodexImport(t, db, root, false)
		rows := read()
		if name == "a.jsonl" && (len(rows) != 1 || rows[0].Content != "Remaining b body" || rows[0].Number != 1) {
			t.Fatalf("metadata-only edit retained old body: %+v", rows)
		}
		if name == "b.jsonl" && len(rows) != 0 {
			t.Fatalf("all metadata-only retained body: %+v", rows)
		}
		if state, err := db.GetImportState(id, filepath.Join(root, name)); err != nil || state != nil {
			t.Fatalf("metadata-only retained cursor: %+v %v", state, err)
		}
		var before, after string
		if err := db.db.QueryRow("SELECT COALESCE(MAX(imported_at),'') FROM sessions WHERE input_id=?", id).Scan(&before); err != nil {
			t.Fatal(err)
		}
		timeNow = func() string { return "2099-01-01T00:00:00Z" }
		runCodexImport(t, db, root, false)
		if err := db.db.QueryRow("SELECT COALESCE(MAX(imported_at),'') FROM sessions WHERE input_id=?", id).Scan(&after); err != nil {
			t.Fatal(err)
		}
		if after != before || !reflect.DeepEqual(read(), rows) {
			t.Fatal("unchanged metadata-only import changed owner")
		}
		runCodexImport(t, db, root, true)
		if got := read(); !reflect.DeepEqual(got, rows) {
			t.Fatalf("full=%+v normal=%+v", got, rows)
		}
	}
}

func TestCodexNewMetadataOnlyRolloutUpdatesOwner(t *testing.T) {
	priorClock := timeNow
	timeNow = func() string { return "2026-10-01T00:00:00Z" }
	defer func() { timeNow = priorClock }()
	db := testDB(t)
	root := testTempDir(t)
	bodyPath := filepath.Join(root, "b.jsonl")
	must(t, os.WriteFile(bodyPath, []byte(`{"type":"session_meta","payload":{"id":"owner","cwd":"/old","cli_version":"old","git":{"branch":"old"}}}`+"\n"+
		`{"type":"response_item","payload":{"type":"message","id":"body","role":"user","content":[{"type":"input_text","text":"Saved body"}]}}`+"\n"), 0600))
	runCodexImport(t, db, root, false)
	id, err := db.EnsureInput(Input{Source: SourceCodex, Root: root})
	must(t, err)
	beforeSession, err := db.GetSession(id, SourceCodex, "owner")
	must(t, err)
	beforeBody, err := db.GetMessages(id, SourceCodex, "owner")
	must(t, err)
	if len(beforeBody) != 1 || beforeBody[0].Content != "Saved body" || beforeBody[0].Number != 1 {
		t.Fatalf("initial body=%+v", beforeBody)
	}
	metaPath := filepath.Join(root, "a.jsonl")
	must(t, os.WriteFile(metaPath, []byte(`{"type":"session_meta","payload":{"id":"owner","cwd":"/new","cli_version":"new","git":{"branch":"new"}}}`+"\n"), 0600))
	timeNow = func() string { return "2026-10-02T00:00:00Z" }
	if result := runCodexImport(t, db, root, false); result.FilesImported != 2 {
		t.Fatalf("metadata addition=%+v", result)
	}
	afterSession, err := db.GetSession(id, SourceCodex, "owner")
	must(t, err)
	if afterSession == nil || afterSession.CWD != "/new" || afterSession.Identity != beforeSession.Identity || afterSession.REF != beforeSession.REF {
		t.Fatalf("metadata addition session=%+v before=%+v", afterSession, beforeSession)
	}
	var branch, version, importedAt string
	must(t, db.db.QueryRow("SELECT git_branch,version,imported_at FROM sessions WHERE input_id=? AND session_id='owner'", id).Scan(&branch, &version, &importedAt))
	if branch != "new" || version != "new" || importedAt != "2026-10-02T00:00:00Z" {
		t.Fatalf("metadata branch=%q version=%q imported_at=%q", branch, version, importedAt)
	}
	for _, full := range []bool{false, true} {
		timeNow = func() string { return "2099-01-01T00:00:00Z" }
		result := runCodexImport(t, db, root, full)
		if !full && result.FilesSkipped != 2 {
			t.Fatalf("unchanged=%+v", result)
		}
		session, err := db.GetSession(id, SourceCodex, "owner")
		must(t, err)
		if !reflect.DeepEqual(session, afterSession) {
			t.Fatalf("full=%v session=%+v want=%+v", full, session, afterSession)
		}
		body, err := db.GetMessages(id, SourceCodex, "owner")
		must(t, err)
		if !reflect.DeepEqual(body, beforeBody) {
			t.Fatalf("full=%v body=%+v want=%+v", full, body, beforeBody)
		}
		must(t, db.db.QueryRow("SELECT git_branch,version,imported_at FROM sessions WHERE input_id=? AND session_id='owner'", id).Scan(&branch, &version, &importedAt))
		if branch != "new" || version != "new" || (!full && importedAt != "2026-10-02T00:00:00Z") {
			t.Fatalf("full=%v metadata branch=%q version=%q imported_at=%q", full, branch, version, importedAt)
		}
		state, err := db.GetImportState(id, metaPath)
		must(t, err)
		if state != nil {
			t.Fatalf("full=%v metadata-only cursor=%+v", full, state)
		}
	}
}

func TestCodexMissingMetadataOnlyRolloutKeepsSessionMetadataUntilFull(t *testing.T) {
	const first = `{"type":"response_item","payload":{"type":"message","id":"first","role":"user","content":[{"type":"input_text","text":"First message"}]}}` + "\n"
	const second = `{"type":"response_item","payload":{"type":"message","id":"second","role":"assistant","content":[{"type":"output_text","text":"Second message"}]}}` + "\n"
	const emptyMeta = `{"type":"session_meta","payload":{"id":"owner"}}` + "\n"
	const savedMeta = `{"type":"session_meta","payload":{"id":"owner","cwd":"/fixtures/repo/.claude/worktrees/feature","cli_version":"old","git":{"branch":"feature"}}}` + "\n"
	const newMeta = `{"type":"session_meta","payload":{"id":"owner","cli_version":"new"}}` + "\n"

	db, root := testDB(t), testTempDir(t)
	inputID, err := db.EnsureInput(Input{Source: SourceCodex, Root: root})
	must(t, err)
	metaPath := filepath.Join(root, "a.jsonl")
	bodyPath := filepath.Join(root, "b.jsonl")
	must(t, os.WriteFile(metaPath, []byte(savedMeta), 0600))
	must(t, os.WriteFile(bodyPath, []byte(emptyMeta+first), 0600))

	savedFields := [4]string{"/fixtures/repo/.claude/worktrees/feature", "/fixtures/repo", "feature", "old"}
	checkMetadata := func(want [4]string) {
		t.Helper()
		var got [4]string
		must(t, db.db.QueryRow(`SELECT cwd, COALESCE(repo_path,''), git_branch, version
			FROM sessions WHERE input_id=? AND source='codex' AND session_id='owner'`, inputID).
			Scan(&got[0], &got[1], &got[2], &got[3]))
		if got != want {
			t.Fatalf("metadata (cwd, repo, branch, version)=%q, want %q", got, want)
		}
	}
	checkBody := func(want ...string) {
		t.Helper()
		rows, err := db.GetMessages(inputID, SourceCodex, "owner")
		must(t, err)
		if len(rows) != len(want) {
			t.Fatalf("body count=%d, want %d", len(rows), len(want))
		}
		for i, row := range rows {
			if row.Number != i+1 || row.Content != want[i] {
				t.Fatalf("body %d: number=%d content=%q, want %q", i+1, row.Number, row.Content, want[i])
			}
		}
	}
	runCodexImport(t, db, root, false)
	checkMetadata(savedFields)
	checkBody("First message")
	must(t, os.Remove(metaPath))
	f, err := os.OpenFile(bodyPath, os.O_WRONLY|os.O_APPEND, 0600)
	must(t, err)
	_, err = f.WriteString(second)
	must(t, f.Close())
	must(t, err)
	if result := runCodexImport(t, db, root, false); result.FilesImported != 1 {
		t.Fatalf("append import=%+v", result)
	}
	checkMetadata(savedFields)
	checkBody("First message", "Second message")
	if result := runCodexImport(t, db, root, false); result.FilesSkipped != 1 || result.FilesImported != 0 {
		t.Fatalf("unchanged body import=%+v", result)
	}

	must(t, os.WriteFile(metaPath, []byte(newMeta), 0600))
	if result := runCodexImport(t, db, root, false); result.FilesImported != 2 {
		t.Fatalf("new metadata import=%+v", result)
	}
	savedFields[3] = "new"
	checkMetadata(savedFields)
	if result := runCodexImport(t, db, root, false); result.FilesSkipped != 2 || result.FilesImported != 0 {
		t.Fatalf("unchanged partial metadata import=%+v", result)
	}
	runCodexImport(t, db, root, true)
	checkMetadata([4]string{"", "", "", "new"})
	checkBody("First message", "Second message")
}

func TestCodexMissingRolloutHistorySurvivesAppendUntilFull(t *testing.T) {
	for _, missing := range []string{"child-extra.jsonl", "child.jsonl"} {
		t.Run(missing, func(t *testing.T) {
			db := testDB(t)
			root, other := testTempDir(t), testTempDir(t)
			for _, name := range []string{"child-extra.jsonl", "child.jsonl"} {
				copyCodexFixture(t, root, name)
			}
			path := filepath.Join(root, "child.jsonl")
			data, err := os.ReadFile(path)
			must(t, err)
			data = append(data, []byte(`{"type":"response_item","payload":{"type":"message","id":"unknown","role":"user","content":[{"type":"input_text","text":"Unresolved original"}]}}`+"\n")...)
			must(t, os.WriteFile(path, data, 0600))
			copyCodexFixture(t, other, "child.jsonl")
			runCodexImport(t, db, other, false)
			otherID, err := db.EnsureInput(Input{Source: SourceCodex, Root: other})
			must(t, err)
			otherBefore, err := db.GetMessages(otherID, SourceCodex, "child")
			must(t, err)
			runCodexImport(t, db, root, false)
			id, err := db.EnsureInput(Input{Source: SourceCodex, Root: root})
			must(t, err)
			read := func() []MessageRow {
				t.Helper()
				rows, err := db.GetMessages(id, SourceCodex, "child")
				must(t, err)
				return rows
			}
			originals := func() []string {
				t.Helper()
				rows, err := db.db.Query(`SELECT json_array(uuid,identity,parent_uuid,role,content,blocks_json,timestamp,is_sidechain,number,origin_path,origin_line,membership,payload_id)
     FROM messages WHERE input_id=? ORDER BY origin_path,origin_line`, id)
				must(t, err)
				defer rows.Close()
				var result []string
				for rows.Next() {
					var value string
					must(t, rows.Scan(&value))
					result = append(result, value)
				}
				must(t, rows.Err())
				return result
			}
			before, beforeOriginals := read(), originals()
			must(t, os.Remove(filepath.Join(root, missing)))
			runCodexImport(t, db, root, false)
			if !reflect.DeepEqual(originals(), beforeOriginals) {
				t.Fatal("deletion changed saved records")
			}
			remaining := "child.jsonl"
			if missing == remaining {
				remaining = "child-extra.jsonl"
			}
			remainingPath := filepath.Join(root, remaining)
			oldState, err := db.GetImportState(id, remainingPath)
			must(t, err)
			appendData, err := os.ReadFile(filepath.Join("..", "ingest", "testdata", "v0.14.0", "resume", "forward-rollout-append.txt"))
			must(t, err)
			f, err := os.OpenFile(remainingPath, os.O_APPEND|os.O_WRONLY, 0600)
			must(t, err)
			_, err = f.Write(appendData)
			must(t, err)
			must(t, f.Close())
			_, err = db.db.Exec(`CREATE TRIGGER fail_missing BEFORE INSERT ON messages WHEN NEW.payload_id='c4' BEGIN SELECT RAISE(ABORT,'injected write failure'); END`)
			must(t, err)
			result, err := testImport(db, ImportOptions{Inputs: []Input{{Source: SourceCodex, Root: root}}})
			must(t, err)
			if len(result.Errors) != 1 || result.FilesFailed != 1 {
				t.Fatalf("failure=%+v", result)
			}
			if !reflect.DeepEqual(originals(), beforeOriginals) {
				t.Fatal("write failure lost saved records")
			}
			state, err := db.GetImportState(id, remainingPath)
			must(t, err)
			if !reflect.DeepEqual(state, oldState) {
				t.Fatal("write failure advanced cursor")
			}
			_, err = db.db.Exec("DROP TRIGGER fail_missing")
			must(t, err)
			runCodexImport(t, db, root, false)
			after := read()
			want := []string{"c1", "c3", "c2", "c4"}
			if missing == "child.jsonl" {
				want = []string{"c1", "c3", "c4", "c2"}
			}
			if len(after) != len(want) {
				t.Fatalf("merged=%+v", after)
			}
			for i, row := range after {
				if row.PayloadID != want[i] || row.Number != i+1 {
					t.Fatalf("physical order=%+v want=%v", after, want)
				}
				for _, old := range before {
					if old.PayloadID == row.PayloadID {
						row.Number = old.Number
						if !reflect.DeepEqual(row, old) {
							t.Fatalf("saved payload changed: %+v want=%+v", row, old)
						}
					}
				}
			}
			var context, unresolved int
			must(t, db.db.QueryRow(`SELECT COUNT(*) FROM messages WHERE input_id=? AND membership='context' AND number=0`, id).Scan(&context))
			must(t, db.db.QueryRow(`SELECT COUNT(*) FROM messages WHERE input_id=? AND membership='unresolved' AND number=0`, id).Scan(&unresolved))
			if context != 2 || unresolved != 1 {
				t.Fatalf("context=%d unresolved=%d", context, unresolved)
			}
			session, err := db.GetSession(id, SourceCodex, "child")
			must(t, err)
			if session.ParentSessionID != "root" || session.StartedAt != "2026-10-01T00:01:00Z" {
				t.Fatalf("metadata=%+v", session)
			}
			mergedOriginals := originals()
			runCodexImport(t, db, root, false)
			if !reflect.DeepEqual(originals(), mergedOriginals) {
				t.Fatal("rerun changed merged records")
			}
			runCodexImport(t, db, root, true)
			fresh := testDB(t)
			runCodexImport(t, fresh, root, false)
			freshID, err := fresh.EnsureInput(Input{Source: SourceCodex, Root: root})
			must(t, err)
			current, err := fresh.GetMessages(freshID, SourceCodex, "child")
			must(t, err)
			if !reflect.DeepEqual(read(), current) || len(current) != 3 {
				t.Fatalf("full=%+v current=%+v", read(), current)
			}
			otherAfter, err := db.GetMessages(otherID, SourceCodex, "child")
			must(t, err)
			if !reflect.DeepEqual(otherAfter, otherBefore) {
				t.Fatal("full changed another input")
			}
		})
	}
}

func TestCodexMissingRolloutKeepsParentAndBodyActivity(t *testing.T) {
	db := testDB(t)
	root := testTempDir(t)
	meta := `{"type":"session_meta","payload":{"id":"child","cwd":"/fixture","source":{"subagent":{"thread_spawn":{"parent_thread_id":"root"}}}}}` + "\n"
	body := func(id, timestamp string) string {
		return `{"type":"response_item","timestamp":"` + timestamp + `","payload":{"type":"message","id":"` + id + `","role":"user","content":[{"type":"input_text","text":"` + id + `"}]}}` + "\n"
	}
	a, b := filepath.Join(root, "a.jsonl"), filepath.Join(root, "b.jsonl")
	must(t, os.WriteFile(a, []byte(meta+body("old", "2026-10-01T01:00:00Z")), 0600))
	must(t, os.WriteFile(b, []byte(meta+body("current", "2026-10-01T02:00:00Z")), 0600))
	runCodexImport(t, db, root, false)
	must(t, os.Remove(a))
	meta = `{"type":"session_meta","payload":{"id":"child","source":"cli"}}` + "\n"
	must(t, os.WriteFile(b, []byte(meta+body("current", "2026-10-01T02:00:00Z")+body("new", "2026-10-01T03:00:00Z")), 0600))
	runCodexImport(t, db, root, false)
	id, err := db.EnsureInput(Input{Source: SourceCodex, Root: root})
	must(t, err)
	session, err := db.GetSession(id, SourceCodex, "child")
	must(t, err)
	if session.ParentSessionID != "root" || session.CWD != "/fixture" || session.StartedAt != "2026-10-01T01:00:00Z" || session.EndedAt != "2026-10-01T03:00:00Z" {
		t.Fatalf("retained metadata=%+v", session)
	}
}

func TestCodexEscapedOwnerReplacementRetainsMissingRollout(t *testing.T) {
	db := testDB(t)
	root := testTempDir(t)
	const owner = "owner<&\"\\"
	meta, err := json.Marshal(map[string]any{"type": "session_meta", "payload": map[string]any{"id": owner, "cwd": "/saved"}})
	must(t, err)
	write := func(name, content string) {
		t.Helper()
		message, err := json.Marshal(map[string]any{"type": "response_item", "payload": map[string]any{"type": "message", "role": "user", "content": []any{map[string]any{"type": "input_text", "text": content}}}})
		must(t, err)
		must(t, os.WriteFile(filepath.Join(root, name), []byte(string(meta)+"\n"+string(message)+"\n"), 0600))
	}
	write("a.jsonl", "old")
	write("b.jsonl", "retained")
	runCodexImport(t, db, root, false)
	must(t, os.Remove(filepath.Join(root, "b.jsonl")))
	write("a.jsonl", "updated")
	runCodexImport(t, db, root, false)
	id, err := db.EnsureInput(Input{Source: SourceCodex, Root: root})
	must(t, err)
	rows, err := db.GetMessages(id, SourceCodex, owner)
	must(t, err)
	if len(rows) != 2 || rows[0].Content != "updated" || rows[1].Content != "retained" {
		t.Fatalf("replacement lost or retained wrong records: %+v", rows)
	}
	session, err := db.GetSession(id, SourceCodex, owner)
	must(t, err)
	if session == nil || session.CWD != "/saved" {
		t.Fatalf("saved owner metadata: %+v", session)
	}
}
