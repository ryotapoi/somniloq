package core

import (
	"bytes"
	"crypto/sha256"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/ryotapoi/somniloq/internal/ingest/cursoragent"
)

func TestImport_CursorAgentSkipsFileAfterReadingConcurrentAppend(t *testing.T) {
	db := testDB(t)
	root := testTempDir(t)
	path := writeCursorFullFixture(t, root, "session", "first")
	input := Input{Source: SourceCursorAgent, Root: root}
	opts := ImportOptions{Inputs: []Input{input}, Source: ImportSource(SourceCursorAgent.CLIName())}
	seed, err := testImport(db, opts)
	must(t, err)
	if seed.FilesImported != 1 || len(seed.Errors) != 0 {
		t.Fatalf("seed import = %+v, want one imported file", seed)
	}
	inputID := testOnlyInput(t, db)
	appendLine := func(line string) {
		t.Helper()
		f, err := os.OpenFile(path, os.O_WRONLY|os.O_APPEND, 0)
		must(t, err)
		_, err = f.WriteString(line + "\n")
		closeErr := f.Close()
		must(t, err)
		must(t, closeErr)
	}
	appendLine(`{"role":"assistant","message":{"content":[{"type":"text","text":"second"}]}}`)
	adapter := pausedImportAdapter{cursorFileAdapter: cursoragent.NewAdapter(), phase: "before", wait: func() {
		appendLine(`{"role":"user","message":{"content":[{"type":"text","text":"third"}]}}`)
	}}
	result, err := importCursorInput(importWriter{db: db, importedAt: "2026-03-28T15:01:00Z"}, inputID, root, adapter, false)
	must(t, err)
	if result.FilesImported != 1 || len(result.Errors) != 0 {
		t.Fatalf("append import = %+v, want one imported file", result)
	}
	var content string
	must(t, db.db.QueryRow("SELECT content FROM messages WHERE input_id = ? AND origin_line = 3", inputID).Scan(&content))
	if content != "third" {
		t.Errorf("third line content = %q, want %q", content, "third")
	}
	info, err := os.Stat(path)
	must(t, err)
	state, err := db.GetImportState(inputID, path)
	must(t, err)
	if state == nil || state.FileSize != info.Size() || state.LastOffset != info.Size() {
		t.Errorf("cursor = %+v, want size and offset %d", state, info.Size())
	}
	next, err := testImport(db, opts)
	must(t, err)
	if next.FilesSkipped != 1 || next.FilesImported != 0 || len(next.Errors) != 0 {
		t.Errorf("unchanged import = %+v, want one skipped file and zero imported", next)
	}
}

func TestImport_CursorAgentResumesAfterTemporaryTruncation(t *testing.T) {
	db := testDB(t)
	root := testTempDir(t)
	path := writeCursorFullFixture(t, root, "session", "first")
	opts := ImportOptions{Inputs: []Input{{Source: SourceCursorAgent, Root: root}}, Source: ImportSource(SourceCursorAgent.CLIName())}
	prefix, err := os.ReadFile(path)
	must(t, err)
	_, err = testImport(db, opts)
	must(t, err)
	inputID := testOnlyInput(t, db)
	contents := string(prefix) + `{"role":"assistant","message":{"content":[{"type":"text","text":"second"}]}}` + "\n"
	must(t, os.WriteFile(path, []byte(contents), 0o600))
	adapter := pausedImportAdapter{cursorFileAdapter: cursoragent.NewAdapter(), phase: "before", wait: func() {
		must(t, os.Truncate(path, int64(len(prefix)-1)))
	}}
	result, err := importCursorInput(importWriter{db: db, importedAt: "2026-03-28T15:01:00Z"}, inputID, root, adapter, false)
	must(t, err)
	if result.FilesImported != 1 || len(result.Errors) != 0 {
		t.Fatalf("import during truncation = %+v, want one imported file without errors", result)
	}
	state, err := db.GetImportState(inputID, path)
	must(t, err)
	if state == nil || state.FileSize != int64(len(prefix)) || state.LastOffset != int64(len(prefix)) {
		t.Fatalf("cursor during truncation = %+v, want size and offset %d", state, len(prefix))
	}

	must(t, os.WriteFile(path, []byte(contents), 0o600))
	result, err = testImport(db, opts)
	must(t, err)
	if result.FilesImported != 1 || len(result.Errors) != 0 {
		t.Fatalf("import after restoration = %+v, want one imported file without errors", result)
	}
	var line, number int
	must(t, db.db.QueryRow("SELECT origin_line, number FROM messages WHERE input_id = ? AND content = 'second'", inputID).Scan(&line, &number))
	if line != 2 || number != 2 {
		t.Errorf("restored message line and number = (%d, %d), want (2, 2)", line, number)
	}
}

func TestImport_CursorAgentAppendUpdatesImportedSinceCandidates(t *testing.T) {
	db := testDB(t)
	root := testTempDir(t)
	wantREF := IdentityREF(InputKey(SourceCursorAgent, root), SourceCursorAgent, rootIdentity("session"))
	path := filepath.Join(root, "project", "agent-transcripts", "session", "session.jsonl")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	initial := []byte(`{"role":"user","message":{"content":[{"type":"text","text":"first"}]}}` + "\n")
	if err := os.WriteFile(path, initial, 0o644); err != nil {
		t.Fatal(err)
	}

	originalTimeNow := timeNow
	t.Cleanup(func() { timeNow = originalTimeNow })
	importTimes := []string{"2026-03-28T15:00:00Z", "2026-03-28T15:00:30Z", "2026-03-28T15:01:00Z", "2026-03-28T15:02:00Z"}
	timeNow = func() string {
		next := importTimes[0]
		importTimes = importTimes[1:]
		return next
	}
	if _, err := testImport(db, ImportOptions{Inputs: []Input{{Source: SourceCursorAgent, Root: root}}, Source: ImportSource(SourceCursorAgent.CLIName())}); err != nil {
		t.Fatalf("initial Import: %v", err)
	}
	if _, err := testImport(db, ImportOptions{Inputs: []Input{{Source: SourceCursorAgent, Root: root}}, Source: ImportSource(SourceCursorAgent.CLIName())}); err != nil {
		t.Fatalf("unchanged Import: %v", err)
	}
	groups, err := db.SearchGroups(SearchCandidates{ImportedSince: "2026-03-28T15:00:01.000Z"}, SessionFilter{}, nil, false, "active")
	if err != nil || len(groups) != 0 {
		t.Fatalf("unchanged imported-since candidates = %+v, %v; want none", groups, err)
	}
	if err := os.WriteFile(path, append(initial, []byte(`{"role":"assistant","message":{"content":[{"type":"text","text":"second"}]}}`+"\n")...), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := testImport(db, ImportOptions{Inputs: []Input{{Source: SourceCursorAgent, Root: root}}, Source: ImportSource(SourceCursorAgent.CLIName())}); err != nil {
		t.Fatalf("append Import: %v", err)
	}

	groups, err = db.SearchGroups(SearchCandidates{ImportedSince: "2026-03-28T15:01:00.000Z"}, SessionFilter{}, nil, false, "active")
	if err != nil || len(groups) != 1 || groups[0].REF != wantREF {
		t.Fatalf("imported-since candidates = %+v, %v; want appended session %s", groups, err, wantREF)
	}
	if err := os.WriteFile(path, initial, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := testImport(db, ImportOptions{Inputs: []Input{{Source: SourceCursorAgent, Root: root}}, Source: ImportSource(SourceCursorAgent.CLIName())}); err != nil {
		t.Fatalf("same-body reprocess Import: %v", err)
	}
	groups, err = db.SearchGroups(SearchCandidates{ImportedSince: "2026-03-28T15:02:00.000Z"}, SessionFilter{}, nil, false, "active")
	if err != nil || len(groups) != 1 || groups[0].REF != wantREF {
		t.Fatalf("same-body reprocess candidates = %+v, %v; want session %s", groups, err, wantREF)
	}
	var messageCount int
	if err := db.db.QueryRow("SELECT COUNT(*) FROM messages WHERE source = ? AND session_id = ?", SourceCursorAgent, "session").Scan(&messageCount); err != nil || messageCount != 2 {
		t.Fatalf("message count after same-body reprocess = %d, %v; want 2", messageCount, err)
	}
}

func TestImport_CursorAgentFixtureAndIncrementalContracts(t *testing.T) {
	db := testDB(t)
	root := testTempDir(t)
	path := filepath.Join(root, "synthetic-project", "agent-transcripts", "session-sample", "session-sample.jsonl")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	fixture, err := os.ReadFile(filepath.Join("..", "ingest", "testdata", "cursor-agent", "cursor-agent.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, fixture, 0o644); err != nil {
		t.Fatal(err)
	}
	type savedMessage struct {
		uuid, source, sessionID, role, content, timestamp string
		parentUUID                                        sql.NullString
		isSidechain                                       bool
		number                                            int
	}
	messageID := func(line int) string {
		sum := sha256.Sum256([]byte(string(SourceCursorAgent) + "\x00" + path + "\x00" + strconv.Itoa(line)))
		return fmt.Sprintf("cursor_agent:%x", sum)
	}
	want := []savedMessage{
		{uuid: messageID(1), source: string(SourceCursorAgent), sessionID: "session-sample", role: "user", content: "Plan a harmless sample.", number: 1},
		{uuid: messageID(2), source: string(SourceCursorAgent), sessionID: "session-sample", role: "assistant", content: "First answer paragraph.\n\nSecond answer paragraph.", number: 2},
		{uuid: messageID(7), source: string(SourceCursorAgent), sessionID: "session-sample", role: "user", content: "Keep <timestamp>, <user_query>, and <cwd> as text.", number: 3},
	}
	assertSaved := func(stage string, expected []savedMessage) {
		t.Helper()
		rows, err := db.db.Query(`SELECT uuid, source, session_id, parent_uuid, role, content, timestamp, is_sidechain, number
			FROM messages ORDER BY rowid`)
		if err != nil {
			t.Fatalf("%s messages query: %v", stage, err)
		}
		var got []savedMessage
		for rows.Next() {
			var message savedMessage
			if err := rows.Scan(&message.uuid, &message.source, &message.sessionID, &message.parentUUID,
				&message.role, &message.content, &message.timestamp, &message.isSidechain, &message.number); err != nil {
				rows.Close()
				t.Fatalf("%s messages scan: %v", stage, err)
			}
			got = append(got, message)
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			t.Fatalf("%s messages rows: %v", stage, err)
		}
		if err := rows.Close(); err != nil {
			t.Fatalf("%s messages close: %v", stage, err)
		}
		if !reflect.DeepEqual(got, expected) {
			t.Errorf("%s messages = %+v, want %+v", stage, got, expected)
		}

		var cwd, repository, branch, title, agent, version, started, ended sql.NullString
		if err := db.db.QueryRow(`SELECT cwd, repo_path, git_branch, custom_title, agent_name, version, started_at, ended_at
			FROM sessions WHERE source = ? AND session_id = ?`, SourceCursorAgent, "session-sample").
			Scan(&cwd, &repository, &branch, &title, &agent, &version, &started, &ended); err != nil {
			t.Fatalf("%s session metadata: %v", stage, err)
		}
		if cwd.String != "" || repository.Valid || branch.String != "" || title.String != "" ||
			agent.String != "" || version.String != "" || started.String != "" || ended.String != "" {
			t.Errorf("%s session metadata = cwd:%+v repository:%+v branch:%+v title:%+v agent:%+v version:%+v started:%+v ended:%+v; want empty metadata and NULL repository",
				stage, cwd, repository, branch, title, agent, version, started, ended)
		}
	}

	result, err := testImport(db, ImportOptions{Inputs: []Input{{Source: SourceCursorAgent, Root: root}}, Source: ImportSource(SourceCursorAgent.CLIName())})
	if err != nil {
		t.Fatalf("Import failed: %v", err)
	}
	if result.FilesImported != 1 || result.UnparsedLines != 3 || len(result.UnparsedDiagnostics) != 3 {
		t.Fatalf("Import result = %+v, want one file and three unparsed lines", result)
	}
	for i, line := range []int{9, 10, 11} {
		if got := result.UnparsedDiagnostics[i].Error(); !strings.HasPrefix(got, path+":"+strconv.Itoa(line)+":") {
			t.Errorf("diagnostic[%d] = %q, want %s:%d prefix", i, got, path, line)
		}
	}
	assertSaved("initial", want)

	again, err := testImport(db, ImportOptions{Inputs: []Input{{Source: SourceCursorAgent, Root: root}}, Source: ImportSource(SourceCursorAgent.CLIName())})
	if err != nil || again.FilesSkipped != 1 {
		t.Fatalf("unchanged re-import = %+v, %v; want one skipped file", again, err)
	}
	assertSaved("unchanged", want)
	appendLine := `{"role":"assistant","message":{"content":[{"type":"text","text":"new reply"}]}}` + "\n"
	if err := os.WriteFile(path, append(fixture, []byte(appendLine)...), 0o644); err != nil {
		t.Fatal(err)
	}
	appended, err := testImport(db, ImportOptions{Inputs: []Input{{Source: SourceCursorAgent, Root: root}}, Source: ImportSource(SourceCursorAgent.CLIName())})
	if err != nil {
		t.Fatalf("incremental Import failed: %v", err)
	}
	if appended.UnparsedLines != 0 || len(appended.UnparsedDiagnostics) != 0 {
		t.Errorf("incremental unparsed lines = %d, diagnostics = %v; want no unparsed lines or diagnostics", appended.UnparsedLines, appended.UnparsedDiagnostics)
	}
	want = append(want, savedMessage{uuid: messageID(12), source: string(SourceCursorAgent), sessionID: "session-sample", role: "assistant", content: "new reply", number: 4})
	assertSaved("append", want)

	full, err := testImport(db, ImportOptions{Inputs: []Input{{Source: SourceCursorAgent, Root: root}}, Source: ImportSource(SourceCursorAgent.CLIName()), Full: true})
	if err != nil {
		t.Fatalf("full Import failed: %v", err)
	}
	if full.FilesImported != 1 || full.UnparsedLines != result.UnparsedLines || len(full.UnparsedDiagnostics) != len(result.UnparsedDiagnostics) {
		t.Fatalf("full Import result = %+v, want one file and three unparsed lines", full)
	}
	for i, diagnostic := range result.UnparsedDiagnostics {
		if got := full.UnparsedDiagnostics[i].Error(); got != diagnostic.Error() {
			t.Errorf("full diagnostic[%d] = %q, want %q", i, got, diagnostic.Error())
		}
	}
	assertSaved("full", want)

	if err := os.WriteFile(path, fixture[:bytes.IndexByte(fixture, '\n')+1], 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := testImport(db, ImportOptions{Inputs: []Input{{Source: SourceCursorAgent, Root: root}}, Source: ImportSource(SourceCursorAgent.CLIName())}); err != nil {
		t.Fatalf("shrunken Import failed: %v", err)
	}
	assertSaved("shrink/reprocess", want)
}

func TestImport_CursorAgentTurnEnded(t *testing.T) {
	const (
		first  = `{"role":"user","message":{"content":[{"type":"text","text":"first"}]}}`
		event  = `{"type":"turn_ended","role":"assistant","message":{"content":[{"type":"text","text":"event"}]}}`
		second = `{"type":"unknown","role":"assistant","message":{"content":[{"type":"text","text":"second"}]}}`
		third  = `{"type":123,"role":"user","message":{"content":[{"type":"text","text":"third"}]}}`
	)
	prefix := strings.Join([]string{first, event, second, ""}, "\n")
	tail := "{\"type\":\"turn_ended\",\"role\":42,\"message\":false}\n" + third + "\n"
	for _, legacy := range []bool{false, true} {
		t.Run(fmt.Sprintf("legacy=%t", legacy), func(t *testing.T) {
			db := testDB(t)
			root := testTempDir(t)
			path := writeCursorFullFixture(t, root, "session", "unused")
			eventOnly := writeCursorFullFixture(t, root, "event-only", "unused")
			must(t, os.WriteFile(eventOnly, []byte(event+"\n"), 0o644))
			seed := prefix
			if legacy {
				// Hide the event type without changing the byte offsets so the
				// seed matches what an older importer stored from this prefix.
				seed = strings.Replace(prefix, `"type":"turn_ended"`, `"xxxx":"turn_ended"`, 1)
			}
			must(t, os.WriteFile(path, []byte(seed), 0o644))
			opts := ImportOptions{Inputs: []Input{{Source: SourceCursorAgent, Root: root}}, Source: ImportSource(SourceCursorAgent.CLIName())}
			runImport := func(wantImported, wantSkipped int) {
				t.Helper()
				result, err := testImport(db, opts)
				must(t, err)
				if result.FilesImported != wantImported || result.FilesSkipped != wantSkipped || len(result.Errors) != 0 || result.UnparsedLines != 0 || len(result.UnparsedDiagnostics) != 0 {
					t.Fatalf("import = %+v, want %d imported, %d skipped, no errors or diagnostics", result, wantImported, wantSkipped)
				}
			}
			type body struct {
				content      string
				number, line int
			}
			assertBody := func(want ...body) {
				t.Helper()
				var sessionCount int
				must(t, db.db.QueryRow(`SELECT COUNT(*) FROM sessions`).Scan(&sessionCount))
				if sessionCount != 1 {
					t.Errorf("session count = %d, want one conversation", sessionCount)
				}
				rows, err := db.db.Query(`SELECT uuid, content, number, origin_line FROM messages ORDER BY origin_line`)
				must(t, err)
				defer rows.Close()
				var got []body
				for rows.Next() {
					var message body
					var uuid string
					must(t, rows.Scan(&uuid, &message.content, &message.number, &message.line))
					sum := sha256.Sum256([]byte(fmt.Sprintf("%s\x00%s\x00%d", SourceCursorAgent, path, message.line)))
					if expected := fmt.Sprintf("cursor_agent:%x", sum); uuid != expected {
						t.Errorf("line %d UUID = %s, want %s", message.line, uuid, expected)
					}
					got = append(got, message)
				}
				must(t, rows.Err())
				if !reflect.DeepEqual(got, want) {
					t.Errorf("body = %+v, want %+v", got, want)
				}
			}
			want := []body{{"first", 1, 1}, {"second", 2, 3}}
			if legacy {
				want = []body{{"first", 1, 1}, {"event", 2, 2}, {"second", 3, 3}}
			}
			runImport(2, 0)
			assertBody(want...)

			must(t, os.WriteFile(path, []byte(prefix+tail), 0o644))
			want = append(want, body{"third", len(want) + 1, 5})
			runImport(2, 0)
			assertBody(want...)
			runImport(1, 1)
			assertBody(want...)

			opts.Full = true
			runImport(2, 0)
			assertBody(body{"first", 1, 1}, body{"second", 2, 3}, body{"third", 3, 5})
		})
	}
}
