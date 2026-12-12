package core

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/ryotapoi/somniloq/internal/ingest/claudecode"
	"github.com/ryotapoi/somniloq/internal/ingest/codex"
)

func TestImportResolvesRepositoryBeforeWrite(t *testing.T) {
	for _, source := range []Source{SourceClaudeCode, SourceCodex} {
		for _, full := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/full=%t", source, full), func(t *testing.T) {
				dir, root := testTempDir(t), testTempDir(t)
				path := filepath.Join(dir, "history.db")
				db, err := OpenDB(path)
				must(t, err)
				defer db.Close()
				observer, err := OpenDB(path)
				must(t, err)
				defer observer.Close()
				conn, err := observer.db.Conn(context.Background())
				must(t, err)
				defer conn.Close()
				_, err = conn.ExecContext(context.Background(), "PRAGMA busy_timeout=0")
				must(t, err)

				calls := 0
				resolve := func(cwd string) string {
					calls++
					_, err := conn.ExecContext(context.Background(), "BEGIN IMMEDIATE")
					if err != nil {
						t.Errorf("resolver BEGIN IMMEDIATE: %v", err)
						return cwd
					}
					_, err = conn.ExecContext(context.Background(), "ROLLBACK")
					must(t, err)
					t.Log("resolver BEGIN IMMEDIATE succeeded")
					return cwd
				}
				input := Input{Source: source, Root: root}
				id, err := db.EnsureInput(input)
				must(t, err)
				const importedAt = "2026-12-13T00:00:00Z"
				var result *ImportResult
				if source == SourceClaudeCode {
					writeClaude(t, root, "project/session.jsonl", `{"type":"user","uuid":"user","sessionId":"session","cwd":"/repo","message":{"role":"user","content":"question"}}`+"\n")
					result, err = importClaudeSnapshots(importWriter{db: db, importedAt: importedAt}, id, root, claudecode.NewAdapter(resolve), full)
				} else {
					writeClaude(t, root, "rollout.jsonl", `{"type":"session_meta","payload":{"id":"session","cwd":"/repo"}}`+"\n"+
						`{"type":"response_item","payload":{"type":"message","role":"user","content":[{"type":"input_text","text":"question"}]}}`+"\n")
					result, err = importCodexGroups(importWriter{db: db, importedAt: importedAt}, id, root, codex.NewAdapter(resolve), full)
				}
				must(t, err)
				if result.FilesImported != 1 || len(result.Errors) != 0 || calls != 1 {
					t.Fatalf("import=%+v, resolver calls=%d", result, calls)
				}
			})
		}
	}
}

func TestImportUsesSingleTimestamp(t *testing.T) {
	for _, full := range []bool{false, true} {
		t.Run(fmt.Sprintf("full=%t", full), func(t *testing.T) {
			dir := testTempDir(t)
			claudeRoot, codexRoot, cursorRoot := filepath.Join(dir, "claude"), filepath.Join(dir, "codex"), filepath.Join(dir, "cursor")
			for _, id := range []string{"first", "second"} {
				writeClaude(t, claudeRoot, "project/"+id+".jsonl", fmt.Sprintf(`{"type":"user","uuid":%q,"sessionId":%q,"message":{"role":"user","content":"claude"}}`+"\n", id, id))
				writeClaude(t, codexRoot, id+".jsonl", codexRolloutWithBody(id, "codex"))
				writeCursorFullFixture(t, cursorRoot, id, "cursor")
			}

			inputs := []Input{{Source: SourceClaudeCode, Root: claudeRoot}, {Source: SourceCodex, Root: codexRoot}, {Source: SourceCursorAgent, Root: cursorRoot}}
			lock, err := LockOperation(filepath.Join(dir, "history.db"))
			must(t, err)
			defer lock.Close()
			db, err := lock.OpenImportDB(full)
			must(t, err)
			defer db.Close()
			const first = "2026-12-13T00:00:00Z"
			base, err := time.Parse(time.RFC3339, first)
			must(t, err)
			calls := 0
			result, err := db.importWithClock(ImportOptions{Inputs: inputs, Full: full}, func() string {
				next := base.Add(time.Duration(calls) * time.Second)
				calls++
				return next.Format(time.RFC3339)
			})
			must(t, err)
			if result.FilesImported != 6 || len(result.Errors) != 0 || calls != 1 {
				t.Fatalf("import=%+v, clock calls=%d", result, calls)
			}
			for _, table := range []string{"sessions", "import_state"} {
				var count, matching int
				must(t, db.db.db.QueryRow("SELECT COUNT(*), COUNT(CASE WHEN imported_at=? THEN 1 END) FROM "+table, first).Scan(&count, &matching))
				if count != 6 || matching != count {
					t.Errorf("%s: %d of %d rows share %s, want six", table, matching, count, first)
				}
			}
		})
	}
}

func TestClaudeBodyFailureRollsBackTitleAndAgentName(t *testing.T) {
	for _, full := range []bool{false, true} {
		t.Run(fmt.Sprintf("full=%t", full), func(t *testing.T) {
			db, root := testDB(t), testTempDir(t)
			write := func(version string) {
				t.Helper()
				writeClaude(t, root, "project/a.jsonl", fmt.Sprintf(
					`{"type":"user","uuid":"a","sessionId":"a","message":{"role":"user","content":%q}}`+"\n"+
						`{"type":"custom-title","sessionId":"a","customTitle":%q}`+"\n"+
						`{"type":"agent-name","sessionId":"a","agentName":%q}`+"\n",
					version+" body", version+" title", version+" name"))
				writeClaude(t, root, "project/b.jsonl", fmt.Sprintf(`{"type":"user","uuid":"b","sessionId":"b","message":{"role":"user","content":%q}}`+"\n", version+" second body"))
			}
			input := Input{Source: SourceClaudeCode, Root: root}
			id, err := db.EnsureInput(input)
			must(t, err)
			opts := ImportOptions{Inputs: []Input{input}, Full: full}
			write("old")
			result, err := testImport(db, opts)
			must(t, err)
			if result.FilesImported != 2 || len(result.Errors) != 0 {
				t.Fatalf("seed import=%+v", result)
			}
			assertSaved := func(version string) {
				t.Helper()
				var title, name, body string
				err := db.db.QueryRow(`SELECT s.custom_title, s.agent_name, m.content
					FROM sessions s JOIN messages m USING (input_id, source, identity)
					WHERE s.input_id=? AND s.session_id='a'`, id).Scan(&title, &name, &body)
				must(t, err)
				if title != version+" title" || name != version+" name" || body != version+" body" {
					t.Fatalf("saved title=%q, name=%q, body=%q, want %q values", title, name, body, version)
				}
			}
			assertSaved("old")
			_, err = db.db.Exec(`CREATE TRIGGER reject_second_body BEFORE INSERT ON messages
				WHEN NEW.content='new second body' BEGIN SELECT RAISE(ABORT,'injected body failure'); END`)
			must(t, err)
			write("new")
			result, err = testImport(db, opts)
			must(t, err)
			if result.FilesFailed != 2 || result.FilesImported != 0 || len(result.Errors) != 1 {
				t.Fatalf("failed import=%+v", result)
			}
			assertSaved("old")
			_, err = db.db.Exec("DROP TRIGGER reject_second_body")
			must(t, err)
			result, err = testImport(db, opts)
			must(t, err)
			if result.FilesImported != 2 || len(result.Errors) != 0 {
				t.Fatalf("successful retry=%+v", result)
			}
			assertSaved("new")
		})
	}
}

func codexRolloutWithBody(id, body string) string {
	return fmt.Sprintf(`{"type":"session_meta","payload":{"id":%q,"cwd":%q}}`+"\n", id, "/"+id) +
		fmt.Sprintf(`{"type":"response_item","payload":{"type":"message","role":"user","content":[{"type":"input_text","text":%q}]}}`+"\n", body)
}

func TestCodexFullReplayKeepsInputAtomic(t *testing.T) {
	for _, change := range []string{"rewrite", "truncate", "append"} {
		t.Run(change, func(t *testing.T) {
			db, root := testDB(t), testTempDir(t)
			second := filepath.Join(root, "b.jsonl")
			writeClaude(t, root, "a.jsonl", codexRolloutWithBody("a", "old a"))
			writeClaude(t, root, "b.jsonl", codexRolloutWithBody("b", "old b"))
			runCodexImport(t, db, root, false)
			id := testOnlyInput(t, db)
			old := cursorFullSnapshot(t, db, id)
			writeClaude(t, root, "a.jsonl", codexRolloutWithBody("a", "new a"))
			prefix := codexRolloutWithBody("b", "new b")
			writeClaude(t, root, "b.jsonl", prefix)
			appendix := `{"type":"response_item","payload":{"type":"message","role":"assistant","content":[{"type":"output_text","text":"later"}]}}` + "\n"
			adapter := codex.NewAdapter(func(cwd string) string {
				if cwd != "/b" {
					return cwd
				}
				switch change {
				case "rewrite":
					must(t, os.WriteFile(second, []byte(codexRolloutWithBody("b", "bad b")), 0600))
				case "truncate":
					must(t, os.Truncate(second, int64(len(prefix)-1)))
				case "append":
					must(t, os.WriteFile(second, []byte(prefix+appendix), 0600))
				}
				return cwd
			})
			result, err := importCodexGroups(importWriter{db: db, importedAt: "2026-12-13T00:00:00Z"}, id, root, adapter, true)
			must(t, err)
			if change != "append" {
				if result.FilesFailed != 2 || result.FilesImported != 0 || len(result.Errors) != 1 {
					t.Fatalf("failed full import=%+v", result)
				}
				if after := cursorFullSnapshot(t, db, id); !reflect.DeepEqual(after, old) {
					t.Fatal("a changed prefix replaced saved sessions, bodies or cursors")
				}
				return
			}
			if result.FilesImported != 2 || len(result.Errors) != 0 {
				t.Fatalf("full import=%+v", result)
			}
			a, err := db.GetMessages(id, SourceCodex, "a")
			must(t, err)
			b, err := db.GetMessages(id, SourceCodex, "b")
			must(t, err)
			state, err := db.GetImportState(id, second)
			must(t, err)
			if len(a) != 1 || a[0].Content != "new a" || len(b) != 1 || b[0].Content != "new b" ||
				state == nil || state.FileSize != int64(len(prefix)) || state.LastOffset != state.FileSize {
				t.Fatalf("full saved a=%+v, b=%+v, cursor=%+v", a, b, state)
			}
			next := runCodexImport(t, db, root, false)
			b, err = db.GetMessages(id, SourceCodex, "b")
			must(t, err)
			if next.FilesImported != 1 || next.FilesSkipped != 1 || len(b) != 2 || b[1].Content != "later" {
				t.Fatalf("delta=%+v, messages=%+v", next, b)
			}
		})
	}
}
