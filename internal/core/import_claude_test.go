package core

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/ryotapoi/somniloq/internal/ingest"
)

func importClaudeTest(t *testing.T, db *DB, roots ...string) *ImportResult {
	t.Helper()
	opts := ImportOptions{}
	for _, root := range roots {
		opts.Inputs = append(opts.Inputs, Input{Source: SourceClaudeCode, Root: root})
	}
	r, err := Import(db, opts)
	must(t, err)
	if len(r.Errors) > 0 {
		t.Fatalf("import: %+v", r)
	}
	return r
}

func claudeREF(root string, parts ...string) string {
	return IdentityREF(InputKey(SourceClaudeCode, root), SourceClaudeCode, ingest.Identity(parts...))
}

func TestClaudeFixtureOriginalsAndRelations(t *testing.T) {
	root, err := filepath.Abs("../ingest/testdata/v0.14.0/claude-code/input-a")
	must(t, err)
	db := testDB(t)
	r := importClaudeTest(t, db, root)
	if r.FilesImported != 5 {
		t.Fatalf("result=%+v", r)
	}
	var expected struct {
		Cases []struct {
			Path       string
			Identity   []string
			Parent     []string
			Utterances []struct {
				Line, Number          int
				Role, Text, Timestamp string
			}
		}
	}
	data, err := os.ReadFile("../ingest/testdata/v0.14.0/expected.json")
	must(t, err)
	must(t, json.Unmarshal(data, &expected))
	for _, c := range expected.Cases {
		if len(c.Path) < len("claude-code/") || c.Path[:len("claude-code/")] != "claude-code/" {
			continue
		}
		session, err := db.LookupSessionREF(claudeREF(root, c.Identity...))
		must(t, err)
		if session == nil {
			t.Fatalf("missing %v", c.Identity)
		}
		if len(c.Parent) > 0 && session.ParentREF != claudeREF(root, c.Parent...) {
			t.Fatalf("parent %v=%q", c.Identity, session.ParentREF)
		}
		if len(c.Parent) == 0 && session.ParentREF != "" {
			t.Fatalf("unexpected parent %v=%q", c.Identity, session.ParentREF)
		}
		if len(c.Identity) == 2 && session.RootREF != claudeREF(root, "cc-root") {
			t.Fatalf("root %v=%q", c.Identity, session.RootREF)
		}
		messages, err := db.GetIdentityMessages(session.InputID, session.Source, session.Identity)
		must(t, err)
		if len(messages) != len(c.Utterances) {
			t.Fatalf("%v messages=%+v", c.Identity, messages)
		}
		for i, want := range c.Utterances {
			got := messages[i]
			if got.Content != want.Text || got.Number != want.Number || got.OriginLine != want.Line || got.Role != want.Role || got.Timestamp != want.Timestamp {
				t.Fatalf("%v message=%+v want=%+v", c.Identity, got, want)
			}
		}
	}
	var before string
	must(t, db.db.QueryRow(`SELECT imported_at FROM sessions WHERE identity='["cc-root","child"]'`).Scan(&before))
	previous := timeNow
	timeNow = func() string { return "2099-01-01T00:00:00Z" }
	defer func() { timeNow = previous }()
	r = importClaudeTest(t, db, root)
	var after string
	must(t, db.db.QueryRow(`SELECT imported_at FROM sessions WHERE identity='["cc-root","child"]'`).Scan(&after))
	if r.FilesSkipped != 5 || before != after {
		t.Fatalf("unchanged=%+v before/after=%s/%s", r, before, after)
	}
}

func writeClaude(t *testing.T, root, relative, data string) {
	t.Helper()
	path := filepath.Join(root, relative)
	must(t, os.MkdirAll(filepath.Dir(path), 0755))
	must(t, os.WriteFile(path, []byte(data), 0644))
}
func claudeBody(agent, text string) string {
	return `{"type":"user","uuid":"same","sessionId":"r","agentId":"` + agent + `","isSidechain":true,"timestamp":"invalid","message":{"role":"user","content":[{"type":"text","text":" ` + text + ` "},{"type":"text","text":"\nend"}]}}` + "\n"
}
func claudeCall(id string) string {
	return `{"type":"assistant","uuid":"call-` + id + `","sessionId":"r","timestamp":"2099-01-01T00:00:00Z","message":{"role":"assistant","content":[{"type":"tool_use","name":"Agent","id":"` + id + `"}]}}` + "\n"
}
func claudeResult(id, agent string) string {
	return `{"type":"user","uuid":"result-` + id + `","sessionId":"r","toolUseResult":{"agentId":"` + agent + `"},"message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"` + id + `"}]}}` + "\n"
}

func TestClaudeImportsProjectNamedSubagents(t *testing.T) {
	root := testTempDir(t)
	db := testDB(t)
	const rootLog = "subagents/r.jsonl"
	const childLog = "subagents/r/subagents/agent-child.jsonl"
	writeClaude(t, root, rootLog, `{"type":"user","uuid":"root","sessionId":"r","message":{"role":"user","content":"root body"}}`+"\n")
	writeClaude(t, root, childLog, `{"type":"user","uuid":"child","sessionId":"r","agentId":"child","message":{"role":"user","content":"child body"}}`+"\n")

	result := importClaudeTest(t, db, root)
	if result.FilesScanned != 2 || result.FilesImported != 2 || result.UnparsedLines != 0 || len(result.UnparsedDiagnostics) != 0 {
		t.Fatalf("import=%+v", result)
	}
	rootREF := claudeREF(root, "r")
	for _, want := range []struct {
		ref, rootREF, path, text string
	}{
		{rootREF, "", rootLog, "root body"},
		{claudeREF(root, "r", "child"), rootREF, childLog, "child body"},
	} {
		session, err := db.LookupSessionREF(want.ref)
		must(t, err)
		if session == nil || session.RootREF != want.rootREF {
			t.Fatalf("%s session=%+v, want root REF %q", want.path, session, want.rootREF)
		}
		messages, err := db.GetIdentityMessages(session.InputID, session.Source, session.Identity)
		must(t, err)
		if len(messages) != 1 || messages[0].Content != want.text || messages[0].OriginPath != want.path {
			t.Fatalf("%s messages=%+v, want %q", want.path, messages, want.text)
		}
	}
}

func TestClaudeKeepsConfirmedParentAfterParentLogDeletion(t *testing.T) {
	root := testTempDir(t)
	db := testDB(t)
	const parentLog = "p/r.jsonl"
	const childLog = "p/r/subagents/agent-child.jsonl"
	child := claudeBody("child", "child")
	writeClaude(t, root, parentLog, claudeCall("a")+claudeResult("a", "child"))
	writeClaude(t, root, childLog, child)
	importClaudeTest(t, db, root)
	parentREF, childREF := claudeREF(root, "r"), claudeREF(root, "r", "child")
	assertParent := func(t *testing.T) *SessionRow {
		t.Helper()
		session, err := db.LookupSessionREF(childREF)
		must(t, err)
		if session == nil || session.ParentREF != parentREF {
			t.Fatalf("child=%+v, want parent REF %q", session, parentREF)
		}
		return session
	}
	assertParent(t)
	must(t, os.Remove(filepath.Join(root, parentLog)))
	t.Run("unchanged child", func(t *testing.T) {
		result := importClaudeTest(t, db, root)
		if result.FilesScanned != 1 || result.FilesSkipped != 1 || result.FilesImported != 0 {
			t.Fatalf("import=%+v", result)
		}
		assertParent(t)
	})
	t.Run("appended child", func(t *testing.T) {
		const appended = `{"type":"assistant","uuid":"new","sessionId":"r","agentId":"child","message":{"role":"assistant","content":"new"}}` + "\n"
		writeClaude(t, root, childLog, child+appended)
		result := importClaudeTest(t, db, root)
		if result.FilesScanned != 1 || result.FilesImported != 1 || result.FilesSkipped != 0 {
			t.Fatalf("import=%+v", result)
		}
		session := assertParent(t)
		messages, err := db.GetIdentityMessages(session.InputID, session.Source, session.Identity)
		must(t, err)
		if len(messages) != 2 || messages[0].Content != " child \n\n\nend" || messages[1].Content != "new" {
			t.Fatalf("messages=%+v", messages)
		}
	})
}

func TestClaudeRejectsNewParentCycleThroughSavedEdge(t *testing.T) {
	root := testTempDir(t)
	db := testDB(t)
	const aLog = "p/r/subagents/agent-a.jsonl"
	const bParentLog = "p/r/subagents/agent-b.jsonl"
	const bBodyLog = "q/r/subagents/agent-b.jsonl"
	evidence := func(parent, child string) string {
		return strings.ReplaceAll(claudeCall(parent)+claudeResult(parent, child), `"sessionId":"r"`, `"sessionId":"r","agentId":"`+parent+`"`)
	}
	a := claudeBody("a", "a")
	writeClaude(t, root, aLog, a)
	writeClaude(t, root, bParentLog, evidence("b", "a"))
	writeClaude(t, root, bBodyLog, claudeBody("b", "b"))
	importClaudeTest(t, db, root)
	aREF, bREF := claudeREF(root, "r", "a"), claudeREF(root, "r", "b")
	assertParents := func() {
		t.Helper()
		a, err := db.LookupSessionREF(aREF)
		must(t, err)
		b, err := db.LookupSessionREF(bREF)
		must(t, err)
		if a == nil || a.ParentREF != bREF || b == nil || b.ParentREF != "" {
			t.Fatalf("a=%+v, b=%+v, want a's parent to be b and b to have no parent", a, b)
		}
	}
	assertParents()
	must(t, os.Remove(filepath.Join(root, bParentLog)))
	writeClaude(t, root, aLog, a+evidence("a", "b"))
	for range 2 {
		result := importClaudeTest(t, db, root)
		if len(result.UnparsedDiagnostics) != 1 || result.UnparsedDiagnostics[0].Error() != `["r","b"]: cyclic direct parent; retained unresolved` {
			t.Fatalf("diagnostics=%v", result.UnparsedDiagnostics)
		}
		assertParents()
	}
}

func TestClaudeDuplicateUUIDKeepsFirstBodyAndDenseNumbers(t *testing.T) {
	root := testTempDir(t)
	db := testDB(t)
	const log = "p/r.jsonl"
	record := func(session, uuid, content string) string {
		return fmt.Sprintf("{\"type\":\"user\",\"uuid\":%q,\"sessionId\":%q,\"message\":{\"role\":\"user\",\"content\":%s}}\n", uuid, session, content)
	}
	const first = `[{"type":"text","text":" alpha "},{"type":"text","text":"beta"}]`
	writeClaude(t, root, log, record("r", "same", `"  "`)+
		record("r", "same", first)+
		record("r", "same", first)+
		record("r", "same", `" alpha \n\nbeta"`)+
		record("r", "same", `[{"type":"text","text":"alpha"},{"type":"text","text":"beta"}]`)+
		record("r", "next", `"last"`)+
		record("other", "same", `"independent"`))
	result := importClaudeTest(t, db, root)
	if result.UnparsedLines != 0 || len(result.UnparsedDiagnostics) != 2 {
		t.Fatalf("result=%+v", result)
	}
	for i, line := range []int{4, 5} {
		want := fmt.Sprintf("%s:%d: duplicate UUID %q", filepath.Join(root, log), line, "same")
		if !strings.Contains(result.UnparsedDiagnostics[i].Error(), want) {
			t.Fatalf("diagnostic=%v, want %q", result.UnparsedDiagnostics[i], want)
		}
	}
	for _, tc := range []struct {
		owner, content string
		count, line    int
	}{
		{"r", " alpha \n\nbeta", 2, 2},
		{"other", "independent", 1, 7},
	} {
		session, err := db.LookupSessionREF(claudeREF(root, tc.owner))
		must(t, err)
		if session == nil {
			t.Fatalf("missing owner %q", tc.owner)
		}
		rows, err := db.GetIdentityMessages(session.InputID, session.Source, session.Identity)
		must(t, err)
		if len(rows) != tc.count || rows[0].UUID != "same" || rows[0].Content != tc.content || rows[0].Number != 1 || rows[0].OriginLine != tc.line {
			t.Fatalf("owner %s messages=%+v", tc.owner, rows)
		}
		if tc.owner == "r" && (!reflect.DeepEqual(rows[0].Blocks, []string{" alpha ", "beta"}) || rows[1].UUID != "next" || rows[1].Content != "last" || rows[1].Number != 2) {
			t.Fatalf("original body and next number: %+v", rows)
		}
	}
}

func TestClaudeChangedDuplicateOnlyFileRebuildsOwnerAndAdvancesCursor(t *testing.T) {
	root := testTempDir(t)
	db := testDB(t)
	const first = `{"type":"user","uuid":"same","sessionId":"r","message":{"role":"user","content":"first"}}` + "\n"
	const last = `{"type":"user","uuid":"last","sessionId":"r","message":{"role":"user","content":"last"}}` + "\n"
	writeClaude(t, root, "p/1.jsonl", first)
	writeClaude(t, root, "p/2.jsonl", first)
	writeClaude(t, root, "p/3.jsonl", last)
	initial := importClaudeTest(t, db, root)
	if initial.FilesImported != 3 || len(initial.UnparsedDiagnostics) != 0 {
		t.Fatalf("initial import=%+v", initial)
	}
	session, err := db.LookupSessionREF(claudeREF(root, "r"))
	must(t, err)
	if session == nil {
		t.Fatal("missing owner r")
	}
	// A database from before the fix has a gap from the cross-file duplicate.
	_, err = db.db.Exec(`UPDATE messages SET number=3 WHERE input_id=? AND identity=? AND uuid='last'`, session.InputID, session.Identity)
	must(t, err)

	const changedDuplicate = `{"type":"user","uuid":"same","sessionId":"r","message":{"role":"user","content":"different"}}` + "\n"
	writeClaude(t, root, "p/2.jsonl", changedDuplicate)
	changed := importClaudeTest(t, db, root)
	if changed.FilesImported != 1 || changed.FilesSkipped != 2 || len(changed.UnparsedDiagnostics) != 1 {
		t.Fatalf("changed import=%+v", changed)
	}
	rows, err := db.GetIdentityMessages(session.InputID, session.Source, session.Identity)
	must(t, err)
	if len(rows) != 2 || rows[0].Content != "first" || rows[0].Number != 1 || rows[0].OriginPath != "p/1.jsonl" || rows[1].Content != "last" || rows[1].Number != 2 {
		t.Fatalf("renumbered messages=%+v", rows)
	}
	state, err := db.GetImportState(session.InputID, filepath.Join(root, "p/2.jsonl"))
	must(t, err)
	if state == nil || state.LastOffset != int64(len(changedDuplicate)) {
		t.Fatalf("cursor=%+v", state)
	}
	unchanged := importClaudeTest(t, db, root)
	if unchanged.FilesImported != 0 || unchanged.FilesSkipped != 3 {
		t.Fatalf("unchanged import=%+v", unchanged)
	}
}

func TestClaudeChangedIDPreservesHistoryUntilFull(t *testing.T) {
	root := testTempDir(t)
	dbPath := filepath.Join(testTempDir(t), "history.db")
	db, err := OpenDB(dbPath)
	must(t, err)
	t.Cleanup(func() { db.Close() })
	priorClock := timeNow
	timeNow = func() string { return "2026-01-01T00:00:00Z" }
	defer func() { timeNow = priorClock }()
	writeClaude(t, root, "p/conversation.jsonl", `{"type":"user","uuid":"same","sessionId":"a","cwd":"/old","gitBranch":"old-branch","version":"old-version","timestamp":"2026-01-01T00:00:00Z","message":{"role":"user","content":"old history"}}`+"\n"+
		`{"type":"custom-title","sessionId":"a","customTitle":"Old title"}`+"\n")
	writeClaude(t, root, "q/conversation.jsonl", `{"type":"assistant","uuid":"last","sessionId":"a","message":{"role":"assistant","content":"remaining history"}}`+"\n")
	importClaudeTest(t, db, root)
	oldREF := claudeREF(root, "a")
	oldSession, err := db.LookupSessionREF(oldREF)
	must(t, err)
	if oldSession == nil || oldSession.CWD != "/old" || oldSession.CustomTitle != "Old title" {
		t.Fatalf("initial session=%+v", oldSession)
	}
	oldMessages, err := db.GetIdentityMessages(oldSession.InputID, oldSession.Source, oldSession.Identity)
	must(t, err)
	if len(oldMessages) != 2 || oldMessages[0].Content != "old history" || oldMessages[0].Number != 1 || oldMessages[1].Content != "remaining history" || oldMessages[1].Number != 2 {
		t.Fatalf("initial messages=%+v", oldMessages)
	}
	// Reopen the saved DB before replacing the same physical file's ID.
	must(t, db.Close())
	db, err = OpenDB(dbPath)
	must(t, err)
	timeNow = func() string { return "2026-01-02T00:00:00Z" }
	writeClaude(t, root, "p/conversation.jsonl", `{"type":"user","uuid":"same","sessionId":"b","cwd":"/new","timestamp":"2026-01-02T00:00:00Z","message":{"role":"user","content":"new history"}}`+"\n")
	for pass := 0; pass < 2; pass++ {
		r := importClaudeTest(t, db, root)
		gotSession, err := db.LookupSessionREF(oldREF)
		must(t, err)
		if !reflect.DeepEqual(gotSession, oldSession) {
			t.Fatalf("pass %d changed old session: %+v", pass, gotSession)
		}
		gotMessages, err := db.GetIdentityMessages(oldSession.InputID, oldSession.Source, oldSession.Identity)
		must(t, err)
		if !reflect.DeepEqual(gotMessages, oldMessages) {
			t.Fatalf("pass %d changed old messages: %+v", pass, gotMessages)
		}
		if r.FilesImported != 1-pass || r.FilesSkipped != 1+pass {
			t.Fatalf("pass %d import counts=%+v", pass, r)
		}
		var branch, version, importedAt string
		must(t, db.db.QueryRow(`SELECT git_branch,version,imported_at FROM sessions WHERE input_id=? AND identity=?`, oldSession.InputID, oldSession.Identity).Scan(&branch, &version, &importedAt))
		if branch != "old-branch" || version != "old-version" || importedAt != "2026-01-01T00:00:00Z" {
			t.Fatalf("pass %d changed old metadata: %s/%s/%s", pass, branch, version, importedAt)
		}
	}
	newSession, err := db.LookupSessionREF(claudeREF(root, "b"))
	must(t, err)
	if newSession == nil || newSession.CWD != "/new" {
		t.Fatalf("new session=%+v", newSession)
	}
	newMessages, err := db.GetIdentityMessages(newSession.InputID, newSession.Source, newSession.Identity)
	must(t, err)
	if len(newMessages) != 1 || newMessages[0].Content != "new history" || newMessages[0].OriginPath != "p/conversation.jsonl" {
		t.Fatalf("new messages=%+v", newMessages)
	}
	r, err := Import(db, ImportOptions{Full: true, Inputs: []Input{{Source: SourceClaudeCode, Root: root}}})
	must(t, err)
	if len(r.Errors) > 0 {
		t.Fatalf("full=%+v", r)
	}
	gotOld, err := db.LookupSessionREF(oldREF)
	must(t, err)
	if gotOld == nil {
		t.Fatal("full lost the remaining old session")
	}
	remaining, err := db.GetIdentityMessages(gotOld.InputID, gotOld.Source, gotOld.Identity)
	must(t, err)
	wantLast := oldMessages[1]
	wantLast.Number = 1
	if !reflect.DeepEqual(remaining, []MessageRow{wantLast}) {
		t.Fatalf("full old messages=%+v", remaining)
	}
	gotNew, err := db.LookupSessionREF(newSession.REF)
	must(t, err)
	if !reflect.DeepEqual(gotNew, newSession) {
		t.Fatalf("full changed current session: %+v", gotNew)
	}
	gotMessages, err := db.GetIdentityMessages(newSession.InputID, newSession.Source, newSession.Identity)
	must(t, err)
	if !reflect.DeepEqual(gotMessages, newMessages) {
		t.Fatalf("full changed current messages: %+v", gotMessages)
	}
}

func TestClaudeArrivalAppendIsolationAndFull(t *testing.T) {
	root := testTempDir(t)
	other := testTempDir(t)
	db := testDB(t)
	child := claudeBody("child", "child")
	writeClaude(t, root, "p/r/subagents/agent-child.jsonl", child)
	importClaudeTest(t, db, root)
	ref := claudeREF(root, "r", "child")
	s, err := db.LookupSessionREF(ref)
	must(t, err)
	if s == nil || s.ParentREF != "" || s.RootREF != "" {
		t.Fatalf("child first=%+v", s)
	}
	writeClaude(t, root, "p/r.jsonl", claudeCall("a"))
	importClaudeTest(t, db, root)
	var parentBefore string
	must(t, db.db.QueryRow(`SELECT imported_at FROM sessions WHERE identity='["r"]'`).Scan(&parentBefore))
	priorClock := timeNow
	timeNow = func() string { return "2099-01-01T00:00:00Z" }
	defer func() { timeNow = priorClock }()
	writeClaude(t, root, "p/r.jsonl", claudeCall("a")+claudeResult("a", "child"))
	importClaudeTest(t, db, root)
	s, err = db.LookupSessionREF(ref)
	must(t, err)
	var parentAfter string
	must(t, db.db.QueryRow(`SELECT imported_at FROM sessions WHERE identity='["r"]'`).Scan(&parentAfter))
	if parentBefore != parentAfter {
		t.Fatalf("non-text append updated unchanged owner time: %s/%s", parentBefore, parentAfter)
	}
	parent, err := db.LookupSessionREF(claudeREF(root, "r"))
	must(t, err)
	if parent.StartedAt != "" || parent.EndedAt != "" {
		t.Fatalf("tool-only time became activity: %+v", parent)
	}
	if s.ParentREF != claudeREF(root, "r") || s.RootREF != claudeREF(root, "r") {
		t.Fatalf("resolved=%+v", s)
	}
	before, err := db.GetIdentityMessages(s.InputID, s.Source, s.Identity)
	must(t, err)
	if len(before) != 1 || before[0].Content != " child \n\n\nend" || before[0].Timestamp != "invalid" || !reflect.DeepEqual(before[0].Blocks, []string{" child ", "\nend"}) {
		t.Fatalf("originals=%+v", before)
	}
	writeClaude(t, root, "p/r/subagents/agent-sibling.jsonl", claudeBody("sibling", "sibling"))
	writeClaude(t, root, "p/other/subagents/agent-child.jsonl", claudeBody("child", "different root"))
	writeClaude(t, other, "p/r/subagents/agent-child.jsonl", claudeBody("child", "other input"))
	importClaudeTest(t, db, root, other)
	for _, tc := range []struct {
		root  string
		parts []string
		text  string
	}{{root, []string{"r", "sibling"}, " sibling \n\n\nend"}, {root, []string{"other", "child"}, " different root \n\n\nend"}, {other, []string{"r", "child"}, " other input \n\n\nend"}} {
		owner, err := db.LookupSessionREF(claudeREF(tc.root, tc.parts...))
		must(t, err)
		if owner == nil {
			t.Fatalf("missing=%v", tc)
		}
		m, err := db.GetIdentityMessages(owner.InputID, owner.Source, owner.Identity)
		must(t, err)
		if len(m) != 1 || m[0].Content != tc.text {
			t.Fatalf("isolation=%+v", m)
		}
	}
	// An unchanged parent file still connects a later-arriving child.
	writeClaude(t, root, "p/r.jsonl", claudeCall("a")+claudeResult("a", "child")+claudeCall("late")+claudeResult("late", "late"))
	importClaudeTest(t, db, root, other)
	writeClaude(t, root, "p/r/subagents/agent-late.jsonl", claudeBody("late", "late"))
	importClaudeTest(t, db, root, other)
	late, err := db.LookupSessionREF(claudeREF(root, "r", "late"))
	must(t, err)
	if late == nil || late.ParentREF != claudeREF(root, "r") {
		t.Fatalf("late child=%+v", late)
	}
	// A second physical parent supplies a competing complete chain.
	conflict := claudeBody("sibling", "sibling")
	call := claudeCall("b")
	result := claudeResult("b", "child")
	// Subagent records carry their own agentId, including tool-only records.
	var records []map[string]any
	for _, line := range []string{call, result} {
		var r map[string]any
		must(t, json.Unmarshal([]byte(line), &r))
		r["agentId"] = "sibling"
		records = append(records, r)
	}
	for _, r := range records {
		b, err := json.Marshal(r)
		must(t, err)
		conflict += string(b) + "\n"
	}
	writeClaude(t, root, "p/r/subagents/agent-sibling.jsonl", conflict)
	r := importClaudeTest(t, db, root, other)
	if len(r.UnparsedDiagnostics) == 0 {
		t.Fatal("missing conflict diagnostic")
	}
	s, err = db.LookupSessionREF(ref)
	must(t, err)
	if s.ParentREF != "" || s.RootREF != claudeREF(root, "r") {
		t.Fatalf("conflict=%+v", s)
	}
	opts := ImportOptions{Full: true, Inputs: []Input{{Source: SourceClaudeCode, Root: root}}}
	r, err = Import(db, opts)
	must(t, err)
	if len(r.Errors) > 0 {
		t.Fatalf("full=%+v", r)
	}
	s, err = db.LookupSessionREF(ref)
	must(t, err)
	after, err := db.GetIdentityMessages(s.InputID, s.Source, s.Identity)
	must(t, err)
	if !reflect.DeepEqual(before, after) {
		t.Fatalf("full originals=%+v vs %+v", before, after)
	}
	preserved, err := db.LookupSessionREF(claudeREF(other, "r", "child"))
	must(t, err)
	if preserved == nil {
		t.Fatal("full deleted other input")
	}
	// Failed replacement leaves text, relation and cursor in the old transaction.
	path := filepath.Join(root, "p/r/subagents/agent-child.jsonl")
	old, err := db.GetImportState(s.InputID, path)
	must(t, err)
	_, err = db.db.Exec(`CREATE TRIGGER fail_claude BEFORE INSERT ON messages BEGIN SELECT RAISE(ABORT,'injected failure'); END`)
	must(t, err)
	writeClaude(t, root, "p/r/subagents/agent-child.jsonl", child+`{"type":"assistant","uuid":"new","sessionId":"r","agentId":"child","message":{"role":"assistant","content":"new"}}`+"\n")
	r, err = Import(db, ImportOptions{Inputs: opts.Inputs})
	must(t, err)
	if len(r.Errors) == 0 {
		t.Fatal("expected failure")
	}
	state, err := db.GetImportState(s.InputID, path)
	must(t, err)
	after, err = db.GetIdentityMessages(s.InputID, s.Source, s.Identity)
	must(t, err)
	if !reflect.DeepEqual(old, state) || !reflect.DeepEqual(before, after) {
		t.Fatalf("partial write state=%+v text=%+v", state, after)
	}
	// A later successful metadata update must not hide an earlier title failure.
	_, err = db.db.Exec(`DROP TRIGGER fail_claude; CREATE TRIGGER fail_title BEFORE UPDATE OF custom_title ON sessions BEGIN SELECT RAISE(ABORT,'injected title failure'); END`)
	must(t, err)
	writeClaude(t, root, "p/r/subagents/agent-child.jsonl", child+`{"type":"custom-title","sessionId":"r","customTitle":"new title"}`+"\n"+`{"type":"agent-name","sessionId":"r","agentName":"new name"}`+"\n")
	r, err = Import(db, ImportOptions{Inputs: opts.Inputs})
	must(t, err)
	if len(r.Errors) == 0 {
		t.Fatal("expected title failure")
	}
	state, err = db.GetImportState(s.InputID, path)
	must(t, err)
	var name string
	must(t, db.db.QueryRow(`SELECT COALESCE(agent_name,'') FROM sessions WHERE input_id=? AND identity=?`, s.InputID, s.Identity).Scan(&name))
	if !reflect.DeepEqual(old, state) || name != "" {
		t.Fatalf("partial metadata write: state=%+v name=%q", state, name)
	}

}

func TestClaudeIncompleteSnapshotRetainsOwnerAndCursors(t *testing.T) {
	root := testTempDir(t)
	db := testDB(t)
	first := strings.Replace(claudeBody("", "first"), `"uuid":"same"`, `"uuid":"first"`, 1) + claudeCall("child-call") + claudeResult("child-call", "child")
	second := strings.Replace(claudeBody("", "second"), `"uuid":"same"`, `"uuid":"second"`, 1)
	writeClaude(t, root, "p1/r.jsonl", first)
	writeClaude(t, root, "p2/r.jsonl", second)
	writeClaude(t, root, "p1/r/subagents/agent-child.jsonl", claudeBody("child", "child"))
	importClaudeTest(t, db, root)
	inputID, err := db.EnsureInput(Input{Source: SourceClaudeCode, Root: root})
	must(t, err)
	sessions, err := db.ListSessions(SessionFilter{})
	must(t, err)
	messages, err := db.GetMessages(inputID, SourceClaudeCode, "r")
	must(t, err)
	if len(messages) != 2 {
		t.Fatalf("seed originals=%+v", messages)
	}
	child, err := db.LookupSessionREF(claudeREF(root, "r", "child"))
	must(t, err)
	if child == nil || child.ParentREF != claudeREF(root, "r") {
		t.Fatalf("seed relation=%+v", child)
	}
	paths := []string{"p1/r.jsonl", "p2/r.jsonl", "p1/r/subagents/agent-child.jsonl"}
	states := make([]*ImportState, len(paths))
	for i, path := range paths {
		states[i], err = db.GetImportState(inputID, filepath.Join(root, path))
		must(t, err)
	}
	// Keep the failed physical path discoverable while making ReadFile fail.
	failedPath := filepath.Join(root, "p2/r.jsonl")
	must(t, os.Remove(failedPath))
	must(t, os.Symlink(filepath.Join(root, "missing-target"), failedPath))
	appended := `{"type":"assistant","uuid":"new","sessionId":"r","message":{"role":"assistant","content":"new"}}` + "\n"
	writeClaude(t, root, "p1/r.jsonl", first+appended)
	for _, full := range []bool{false, true} {
		r, err := Import(db, ImportOptions{Full: full, Inputs: []Input{{Source: SourceClaudeCode, Root: root}}})
		must(t, err)
		if len(r.Errors) != 1 || r.FilesImported != 0 {
			t.Fatalf("full=%t result=%+v", full, r)
		}
		after, err := db.GetMessages(inputID, SourceClaudeCode, "r")
		must(t, err)
		if !reflect.DeepEqual(messages, after) {
			t.Fatalf("full=%t lost owner originals: %+v", full, after)
		}
		afterSessions, err := db.ListSessions(SessionFilter{})
		must(t, err)
		if !reflect.DeepEqual(sessions, afterSessions) {
			t.Fatalf("full=%t changed owner metadata or relations: %+v", full, afterSessions)
		}
		for i, path := range paths {
			state, err := db.GetImportState(inputID, filepath.Join(root, path))
			must(t, err)
			if !reflect.DeepEqual(states[i], state) {
				t.Fatalf("full=%t changed cursor %s: %+v", full, path, state)
			}
		}
	}
	must(t, os.Remove(failedPath))
	writeClaude(t, root, "p2/r.jsonl", second)
	importClaudeTest(t, db, root)
	after, err := db.GetMessages(inputID, SourceClaudeCode, "r")
	must(t, err)
	if len(after) != 3 || after[0].UUID != "first" || after[0].Number != 1 || after[1].UUID != "new" || after[1].Number != 2 || after[2].UUID != "second" || after[2].Number != 3 {
		t.Fatalf("recovered originals=%+v", after)
	}
	result, err := Import(db, ImportOptions{Full: true, Inputs: []Input{{Source: SourceClaudeCode, Root: root}}})
	must(t, err)
	if len(result.Errors) > 0 {
		t.Fatalf("full=%+v", result)
	}
	fullMessages, err := db.GetMessages(inputID, SourceClaudeCode, "r")
	must(t, err)
	if !reflect.DeepEqual(after, fullMessages) {
		t.Fatalf("delta messages=%+v full messages=%+v", after, fullMessages)
	}
}

func TestClaudeAppendRetainsMissingFileMessages(t *testing.T) {
	root := testTempDir(t)
	db, err := OpenDB(filepath.Join(testTempDir(t), "history.db"))
	must(t, err)
	t.Cleanup(func() { db.Close() })
	firstTime, appendTime, blankTime := "2026-01-01T00:00:00Z", "2026-01-02T00:00:00Z", "2026-01-03T00:00:00Z"
	priorClock := timeNow
	timeNow = func() string { return firstTime }
	defer func() { timeNow = priorClock }()
	const firstPath, missingPath = "p1/r.jsonl", "p2/r.jsonl"
	const first = `{"type":"user","uuid":"first","sessionId":"r","message":{"role":"user","content":"first message"}}` + "\n"
	const missing = `{"type":"assistant","uuid":"missing","sessionId":"r","timestamp":"2025-12-31T23:00:00Z","message":{"role":"assistant","content":[{"type":"text","text":"deleted log only"},{"type":"text","text":" second block "}]}}` + "\n"
	const appended = `{"type":"user","uuid":"appended","sessionId":"r","message":{"role":"user","content":"appended message"}}` + "\n"
	writeClaude(t, root, firstPath, first)
	writeClaude(t, root, missingPath, missing)
	importClaudeTest(t, db, root)

	session, err := db.LookupSessionREF(claudeREF(root, "r"))
	must(t, err)
	if session == nil {
		t.Fatal("missing imported owner")
	}
	readMessages := func() []MessageRow {
		t.Helper()
		rows, err := db.GetIdentityMessages(session.InputID, session.Source, session.Identity)
		must(t, err)
		return rows
	}
	before := readMessages()
	if len(before) != 2 || before[1].UUID != "missing" || before[1].Number != 2 || before[1].OriginPath != missingPath || before[1].OriginLine != 1 {
		t.Fatalf("seed messages=%+v", before)
	}
	must(t, os.Remove(filepath.Join(root, missingPath)))
	timeNow = func() string { return appendTime }
	writeClaude(t, root, firstPath, first+appended)
	inputs := []Input{{Source: SourceClaudeCode, Root: root}}
	stateBefore, err := db.GetImportState(session.InputID, filepath.Join(root, firstPath))
	must(t, err)
	_, err = db.db.Exec(`CREATE TRIGGER fail_append BEFORE INSERT ON messages WHEN NEW.uuid='appended' BEGIN SELECT RAISE(ABORT,'injected failure'); END`)
	must(t, err)
	failed, err := Import(db, ImportOptions{Inputs: inputs})
	must(t, err)
	stateAfterFailure, err := db.GetImportState(session.InputID, filepath.Join(root, firstPath))
	must(t, err)
	if got := readMessages(); len(failed.Errors) != 1 || !reflect.DeepEqual(got, before) || !reflect.DeepEqual(stateAfterFailure, stateBefore) {
		t.Fatalf("failed replacement=%+v, messages=%+v, state=%+v", failed, got, stateAfterFailure)
	}
	_, err = db.db.Exec(`DROP TRIGGER fail_append`)
	must(t, err)
	importClaudeTest(t, db, root)
	after := readMessages()
	firstRenumbered := before[0]
	firstRenumbered.Number = 3
	if len(after) != 3 || !reflect.DeepEqual(after[0], before[1]) || !reflect.DeepEqual(after[1], firstRenumbered) ||
		after[2].UUID != "appended" || after[2].Content != "appended message" || after[2].Number != 4 || after[2].OriginPath != firstPath || after[2].OriginLine != 2 {
		t.Fatalf("after deletion and append, messages=%+v", after)
	}
	show, err := db.GetSessionMessagesFiltered(*session, MessageFilter{MinNumber: 2, MaxNumber: 2}, nil, 0)
	must(t, err)
	if !reflect.DeepEqual(show, before[1:2]) {
		t.Fatalf("show #2=%+v", show)
	}
	matcher, err := CompilePatterns([]string{"deleted log only"}, true)
	must(t, err)
	scope, err := db.ResolveSession(session.REF)
	must(t, err)
	hits, err := db.SearchOccurrences(scope, SessionFilter{}, matcher, false, SearchCandidates{})
	must(t, err)
	if len(hits) != 1 || hits[0].REF != session.REF || hits[0].MessageNumber != 2 || hits[0].MatchText != "deleted log only" {
		t.Fatalf("search=%+v", hits)
	}

	timeNow = func() string { return blankTime }
	writeClaude(t, root, firstPath, first+appended+"\n")
	importClaudeTest(t, db, root)
	var importedAt string
	must(t, db.db.QueryRow(`SELECT imported_at FROM sessions WHERE input_id=? AND identity=?`, session.InputID, session.Identity).Scan(&importedAt))
	if got := readMessages(); !reflect.DeepEqual(got, after) || importedAt != appendTime {
		t.Fatalf("blank append changed messages or imported_at: %+v, %s", got, importedAt)
	}
	if r := importClaudeTest(t, db, root); r.FilesImported != 0 || r.FilesSkipped != 1 {
		t.Fatalf("blank append cursor was not saved: %+v", r)
	}

	result, err := Import(db, ImportOptions{Full: true, Inputs: inputs})
	must(t, err)
	if len(result.Errors) > 0 {
		t.Fatalf("full=%+v", result)
	}
	last := after[2]
	last.Number = 2
	if got, want := readMessages(), []MessageRow{before[0], last}; !reflect.DeepEqual(got, want) {
		t.Fatalf("full messages=%+v want=%+v", got, want)
	}
}

func TestClaudeRestoreSameBytesConvergesWithFullImport(t *testing.T) {
	root := testTempDir(t)
	db := testDB(t)
	priorClock := timeNow
	defer func() { timeNow = priorClock }()
	now := "2026-01-01T00:00:00Z"
	timeNow = func() string { return now }
	inputs := []Input{{Source: SourceClaudeCode, Root: root}}
	const p, q = "p/r.jsonl", "q/r.jsonl"
	const p1 = `{"type":"user","uuid":"p1","sessionId":"r","message":{"role":"user","content":"first"}}` + "\n"
	const p2 = `{"type":"user","uuid":"p2","sessionId":"r","message":{"role":"user","content":"appended"}}` + "\n"
	const q1 = `{"type":"assistant","uuid":"q1","sessionId":"r","message":{"role":"assistant","content":"restored"}}` + "\n"
	readMessages := func(db *DB) []MessageRow {
		t.Helper()
		session, err := db.LookupSessionREF(claudeREF(root, "r"))
		must(t, err)
		if session == nil {
			t.Fatal("missing imported owner")
		}
		rows, err := db.GetIdentityMessages(session.InputID, session.Source, session.Identity)
		must(t, err)
		return rows
	}
	writeClaude(t, root, p, p1)
	writeClaude(t, root, q, q1)
	importClaudeTest(t, db, root)
	must(t, os.Remove(filepath.Join(root, q)))
	if r := importClaudeTest(t, db, root); r.FilesImported != 0 || r.FilesSkipped != 1 {
		t.Fatalf("deletion alone changed import counts: %+v", r)
	}
	writeClaude(t, root, p, p1+p2)
	importClaudeTest(t, db, root)
	if got := readMessages(db); len(got) != 3 || got[0].UUID != "q1" || got[0].Number != 2 || got[0].Content != "restored" {
		t.Fatalf("messages during deletion=%+v", got)
	}

	writeClaude(t, root, q, q1)
	now = "2026-01-02T00:00:00Z"
	if r := importClaudeTest(t, db, root); r.FilesImported == 0 {
		t.Fatalf("restoration was reported as skipped: %+v", r)
	}
	restoredAt := now
	fresh := testDB(t)
	result, err := Import(fresh, ImportOptions{Full: true, Inputs: inputs})
	must(t, err)
	if len(result.Errors) != 0 {
		t.Fatalf("full import=%+v", result)
	}
	want := readMessages(fresh)
	if got := readMessages(db); !reflect.DeepEqual(got, want) {
		t.Fatalf("after restoration messages=%+v; full import=%+v", got, want)
	}
	now = "2026-01-03T00:00:00Z"
	if r := importClaudeTest(t, db, root); r.FilesImported != 0 || r.FilesSkipped != 2 {
		t.Fatalf("stable import=%+v", r)
	}
	if got := readMessages(db); !reflect.DeepEqual(got, want) {
		t.Fatalf("stable messages=%+v; full import=%+v", got, want)
	}
	session, err := db.LookupSessionREF(claudeREF(root, "r"))
	must(t, err)
	var importedAt string
	must(t, db.db.QueryRow(`SELECT imported_at FROM sessions WHERE input_id=? AND identity=?`, session.InputID, session.Identity).Scan(&importedAt))
	if importedAt != restoredAt {
		t.Fatalf("stable session imported_at=%s; restored at %s", importedAt, restoredAt)
	}
}

func TestClaudeRestoreOneFileKeepsOtherMissingMessages(t *testing.T) {
	root := testTempDir(t)
	db := testDB(t)
	const p, q, r = "p/r.jsonl", "q/r.jsonl", "r/r.jsonl"
	const p1 = `{"type":"user","uuid":"p1","sessionId":"r","message":{"role":"user","content":"first"}}` + "\n"
	const p2 = `{"type":"user","uuid":"p2","sessionId":"r","message":{"role":"user","content":"appended"}}` + "\n"
	const q1 = `{"type":"assistant","uuid":"q1","sessionId":"r","message":{"role":"assistant","content":"restored"}}` + "\n"
	const r1 = `{"type":"assistant","uuid":"r1","sessionId":"r","message":{"role":"assistant","content":"still missing"}}` + "\n"
	writeClaude(t, root, p, p1)
	writeClaude(t, root, q, q1)
	writeClaude(t, root, r, r1)
	importClaudeTest(t, db, root)
	must(t, os.Remove(filepath.Join(root, q)))
	must(t, os.Remove(filepath.Join(root, r)))
	writeClaude(t, root, p, p1+p2)
	importClaudeTest(t, db, root)
	writeClaude(t, root, q, q1)
	importClaudeTest(t, db, root)
	session, err := db.LookupSessionREF(claudeREF(root, "r"))
	must(t, err)
	if session == nil {
		t.Fatal("missing imported owner")
	}
	messages, err := db.GetIdentityMessages(session.InputID, session.Source, session.Identity)
	must(t, err)
	if len(messages) != 4 || messages[0].UUID != "r1" || messages[0].Number != 3 || messages[0].Content != "still missing" ||
		messages[1].UUID != "p1" || messages[2].UUID != "p2" || messages[3].UUID != "q1" {
		t.Fatalf("after partial restoration messages=%+v", messages)
	}
	if result := importClaudeTest(t, db, root); result.FilesImported != 0 || result.FilesSkipped != 2 {
		t.Fatalf("stable import with missing log=%+v", result)
	}
}

func TestClaudeBlankAppendPreservesOwnerAndImportTime(t *testing.T) {
	root := testTempDir(t)
	db := testDB(t)
	const firstTime = "2026-10-01T00:00:00Z"
	const secondTime = "2026-10-03T00:00:00Z"
	const thirdTime = "2026-10-04T00:00:00Z"
	priorClock := timeNow
	timeNow = func() string { return firstTime }
	defer func() { timeNow = priorClock }()
	const relative = "p/r.jsonl"
	body := `{"type":"user","uuid":"u","sessionId":"r","gitBranch":"first","version":"1","timestamp":"2026-09-30T10:00:00+09:00","message":{"role":"user","content":[{"type":"text","text":" alpha "},{"type":"text","text":"\nend"}]}}` + "\n" +
		`{"type":"assistant","uuid":"a","sessionId":"r","gitBranch":"second","version":"2","message":{"role":"assistant","content":""}}` + "\n" +
		`{"type":"assistant","uuid":"b","sessionId":"r","message":{"role":"assistant","content":""}}` + "\n"
	writeClaude(t, root, relative, body)
	importClaudeTest(t, db, root)
	session, err := db.LookupSessionREF(claudeREF(root, "r"))
	must(t, err)
	if session == nil {
		t.Fatal("missing imported owner")
	}
	before, err := db.GetIdentityMessages(session.InputID, session.Source, session.Identity)
	must(t, err)
	if len(before) != 1 || before[0].Number != 1 || before[0].Content != " alpha \n\n\nend" || before[0].OriginPath != relative || before[0].OriginLine != 1 || before[0].Timestamp != "2026-09-30T10:00:00+09:00" || !reflect.DeepEqual(before[0].Blocks, []string{" alpha ", "\nend"}) {
		t.Fatalf("initial originals=%+v", before)
	}
	readImportedAt := func() string {
		t.Helper()
		var value string
		must(t, db.db.QueryRow(`SELECT imported_at FROM sessions WHERE input_id=? AND identity=?`, session.InputID, session.Identity).Scan(&value))
		return value
	}
	if got := readImportedAt(); got != firstTime {
		t.Fatalf("initial imported_at=%s", got)
	}
	search := func(boundary string) []SearchGroup {
		t.Helper()
		groups, err := db.SearchGroups(SearchCandidates{ImportedSince: boundary}, SessionFilter{}, nil, false, "active")
		must(t, err)
		return groups
	}
	included := search(firstTime)
	excluded := search("2026-10-02T00:00:00Z")
	if len(included) != 1 || len(excluded) != 0 {
		t.Fatalf("initial search=%+v/%+v", included, excluded)
	}
	oldState, err := db.GetImportState(session.InputID, filepath.Join(root, relative))
	must(t, err)
	if oldState == nil {
		t.Fatal("missing initial import state")
	}
	timeNow = func() string { return secondTime }
	writeClaude(t, root, relative, body+"\n\n")
	result := importClaudeTest(t, db, root)
	after, err := db.GetIdentityMessages(session.InputID, session.Source, session.Identity)
	must(t, err)
	if !reflect.DeepEqual(before, after) {
		t.Fatalf("originals changed: before=%+v after=%+v", before, after)
	}
	if got := readImportedAt(); got != firstTime {
		t.Fatalf("blank append changed imported_at: got %s want %s", got, firstTime)
	}
	if !reflect.DeepEqual(included, search(firstTime)) || !reflect.DeepEqual(excluded, search("2026-10-02T00:00:00Z")) {
		t.Fatal("blank append changed imported-since results")
	}
	state, err := db.GetImportState(session.InputID, filepath.Join(root, relative))
	must(t, err)
	if result.FilesImported != 1 || state == nil || state.ContentHash == oldState.ContentHash || state.FileSize != int64(len(body)+2) || state.LastOffset != state.FileSize {
		t.Fatalf("blank append did not advance state: result=%+v state=%+v", result, state)
	}
	if result = importClaudeTest(t, db, root); result.FilesSkipped != 1 || result.FilesImported != 0 {
		t.Fatalf("processed input not skipped: %+v", result)
	}
	body = strings.Replace(body, `"gitBranch":"second"`, `"gitBranch":"third"`, 1)
	writeClaude(t, root, relative, body)
	importClaudeTest(t, db, root)
	var branch string
	must(t, db.db.QueryRow(`SELECT git_branch FROM sessions WHERE input_id=? AND identity=?`, session.InputID, session.Identity).Scan(&branch))
	after, err = db.GetIdentityMessages(session.InputID, session.Source, session.Identity)
	must(t, err)
	if branch != "third" || readImportedAt() != secondTime || !reflect.DeepEqual(before, after) || len(search("2026-10-02T00:00:00Z")) != 1 {
		t.Fatalf("branch change not imported: branch=%q imported_at=%q messages=%+v", branch, readImportedAt(), after)
	}

	timeNow = func() string { return thirdTime }
	writeClaude(t, root, relative, strings.Replace(body, "alpha", "changed", 1))
	importClaudeTest(t, db, root)
	changed, err := db.GetIdentityMessages(session.InputID, session.Source, session.Identity)
	must(t, err)
	if len(changed) != 1 || !strings.Contains(changed[0].Content, "changed") || readImportedAt() != thirdTime {
		t.Fatalf("changed body not imported: %+v", changed)
	}
}

func TestClaudeComparisonIncludesMetadataOnlySiblingFile(t *testing.T) {
	root := testTempDir(t)
	db := testDB(t)
	const firstTime, secondTime, thirdTime = "2026-10-01T00:00:00Z", "2026-10-03T00:00:00Z", "2026-10-04T00:00:00Z"
	priorClock := timeNow
	timeNow = func() string { return firstTime }
	defer func() { timeNow = priorClock }()
	const body = `{"type":"user","uuid":"u","sessionId":"r","timestamp":"2026-01-01T00:00:00Z","message":{"role":"user","content":"history"}}` + "\n" +
		`{"type":"custom-title","sessionId":"r","customTitle":"earlier title"}` + "\n" +
		`{"type":"agent-name","sessionId":"r","agentName":"earlier name"}` + "\n"
	writeClaude(t, root, "p/r.jsonl", body)
	writeClaude(t, root, "q/metadata.jsonl", `{"type":"custom-title","sessionId":"r","customTitle":"old title"}`+"\n"+
		`{"type":"agent-name","sessionId":"r","agentName":"old name"}`+"\n")
	importClaudeTest(t, db, root)
	session, err := db.LookupSessionREF(claudeREF(root, "r"))
	must(t, err)
	if session == nil {
		t.Fatal("missing owner")
	}
	before, err := db.GetIdentityMessages(session.InputID, session.Source, session.Identity)
	must(t, err)
	type metadata struct{ title, name, importedAt string }
	readMetadata := func() metadata {
		t.Helper()
		var m metadata
		must(t, db.db.QueryRow(`SELECT custom_title,agent_name,imported_at FROM sessions WHERE input_id=? AND identity=?`, session.InputID, session.Identity).Scan(&m.title, &m.name, &m.importedAt))
		return m
	}

	timeNow = func() string { return secondTime }
	writeClaude(t, root, "p/r.jsonl", body+"\n")
	importClaudeTest(t, db, root)
	if got, want := readMetadata(), (metadata{"old title", "old name", firstTime}); got != want {
		t.Fatalf("blank append changed metadata: got %+v want %+v", got, want)
	}
	groups, err := db.SearchGroups(SearchCandidates{ImportedSince: "2026-10-02T00:00:00Z"}, SessionFilter{}, nil, false, "active")
	must(t, err)
	if len(groups) != 0 {
		t.Fatalf("blank append crossed the imported-since boundary: %+v", groups)
	}

	const newTitle = `{"type":"custom-title","sessionId":"r","customTitle":"new title"}` + "\n"
	writeClaude(t, root, "p/r.jsonl", body+"\n\n")
	writeClaude(t, root, "q/metadata.jsonl", newTitle+`{"type":"agent-name","sessionId":"r","agentName":"old name"}`+"\n")
	importClaudeTest(t, db, root)
	if got, want := readMetadata(), (metadata{"new title", "old name", secondTime}); got != want {
		t.Fatalf("title change not imported: got %+v want %+v", got, want)
	}

	timeNow = func() string { return thirdTime }
	writeClaude(t, root, "p/r.jsonl", body+"\n\n\n")
	writeClaude(t, root, "q/metadata.jsonl", newTitle+`{"type":"agent-name","sessionId":"r","agentName":""}`+"\n")
	importClaudeTest(t, db, root)
	after, err := db.GetIdentityMessages(session.InputID, session.Source, session.Identity)
	must(t, err)
	if !reflect.DeepEqual(before, after) {
		t.Fatalf("history changed: before=%+v after=%+v", before, after)
	}
	if got, want := readMetadata(), (metadata{"new title", "", thirdTime}); got != want {
		t.Fatalf("agent name clearing not imported: got %+v want %+v", got, want)
	}
}
