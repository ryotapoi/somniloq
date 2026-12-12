package core

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/ryotapoi/somniloq/internal/ingest"
)

func storedRoleContents(t *testing.T, db *DB, ref string) []string {
	t.Helper()
	session, err := db.LookupSessionREF(ref)
	must(t, err)
	if session == nil {
		t.Fatalf("missing session %s", ref)
	}
	messages, err := db.GetIdentityMessages(session.InputID, session.Source, session.Identity)
	must(t, err)
	got := []string{}
	for _, m := range messages {
		got = append(got, m.Role+":"+m.Content)
	}
	return got
}

func TestCodexImportStoresOnlyUserAndAssistantMessages(t *testing.T) {
	root := testTempDir(t)
	dir := filepath.Join(root, "2026", "10", "01")
	must(t, os.MkdirAll(dir, 0o755))
	lines := []string{
		`{"type":"session_meta","timestamp":"2026-10-01T00:00:00Z","payload":{"id":"boundary","timestamp":"2026-10-01T00:00:00Z","cwd":"/fixtures/project"}}`,
		`{"type":"response_item","timestamp":"2026-10-01T00:00:01Z","payload":{"type":"message","role":"developer","content":[{"type":"input_text","text":"developer instructions"}]}}`,
		`{"type":"response_item","timestamp":"2026-10-01T00:00:02Z","payload":{"type":"message","role":"user","content":[{"type":"input_text","text":"question"}]}}`,
		`{"type":"response_item","timestamp":"2026-10-01T00:00:03Z","payload":{"type":"reasoning","role":"assistant","summary":[],"content":[{"type":"text","text":"reasoning text"}]}}`,
		`{"type":"response_item","timestamp":"2026-10-01T00:00:04Z","payload":{"type":"function_call","name":"shell","arguments":"{}","call_id":"call-1"}}`,
		`{"type":"response_item","timestamp":"2026-10-01T00:00:05Z","payload":{"type":"function_call_output","call_id":"call-1","output":"tool output"}}`,
		`{"type":"event_msg","timestamp":"2026-10-01T00:00:06Z","payload":{"type":"agent_message","message":"event text"}}`,
		`{"type":"response_item","timestamp":"2026-10-01T00:00:07Z","payload":{"type":"message","role":"assistant","content":[{"type":"output_text","text":"answer"}]}}`,
	}
	must(t, os.WriteFile(filepath.Join(dir, "rollout-boundary.jsonl"), []byte(strings.Join(lines, "\n")+"\n"), 0o644))
	db := testDB(t)
	r, err := testImport(db, ImportOptions{Inputs: []Input{{Source: SourceCodex, Root: root}}})
	must(t, err)
	if len(r.Errors) > 0 || r.UnparsedLines != 0 {
		t.Fatalf("import: %+v", r)
	}
	got := storedRoleContents(t, db, IdentityREF(InputKey(SourceCodex, root), SourceCodex, ingest.Identity("boundary")))
	if want := []string{"user:question", "assistant:answer"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("stored messages = %q, want %q", got, want)
	}
}

func TestClaudeImportStoresOnlyConversationText(t *testing.T) {
	root := testTempDir(t)
	dir := filepath.Join(root, "project")
	must(t, os.MkdirAll(dir, 0o755))
	lines := []string{
		`{"type":"file-history-snapshot","messageId":"m0","snapshot":{"messageId":"m0","trackedFileBackups":{},"timestamp":"2026-10-01T00:00:00Z"},"isSnapshotUpdate":false}`,
		`{"type":"user","uuid":"u1","sessionId":"boundary","timestamp":"2026-10-01T00:00:01Z","cwd":"/fixtures/project","message":{"role":"user","content":"question"}}`,
		`{"type":"system","subtype":"informational","uuid":"s1","sessionId":"boundary","timestamp":"2026-10-01T00:00:02Z","cwd":"/fixtures/project","content":"system note","level":"info"}`,
		`{"type":"assistant","uuid":"a1","parentUuid":"u1","sessionId":"boundary","timestamp":"2026-10-01T00:00:03Z","cwd":"/fixtures/project","message":{"role":"assistant","content":[{"type":"thinking","thinking":"hidden thinking","signature":"sig"},{"type":"input_text","text":"Codex input"},{"type":"text","text":"answer"},{"type":"output_text","text":"Codex output"}]}}`,
	}
	must(t, os.WriteFile(filepath.Join(dir, "boundary.jsonl"), []byte(strings.Join(lines, "\n")+"\n"), 0o644))
	db := testDB(t)
	r := importClaudeTest(t, db, root)
	if r.UnparsedLines != 0 {
		t.Fatalf("import: %+v", r)
	}
	got := storedRoleContents(t, db, claudeREF(root, "boundary"))
	if want := []string{"user:question", "assistant:answer"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("stored messages = %q, want %q", got, want)
	}
}
