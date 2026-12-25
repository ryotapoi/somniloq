package codex

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAdapter_RejectsEmptySessionIDsAcrossRollouts(t *testing.T) {
	const message = `{"type":"response_item","payload":{"type":"message","role":"user","content":[{"type":"input_text","text":"hello"}]}}` + "\n"
	adapter := NewAdapter(func(string) string { return "/repo" })
	for _, payload := range []string{`{"cwd":"/repo"}`, `{"id":""}`, `{"id":null}`, `{"id":"valid"}`} {
		path := filepath.Join(t.TempDir(), "rollout.jsonl")
		contents := "\n" + `{"type":"session_meta","payload":` + payload + "}\n" + message
		if err := os.WriteFile(path, []byte(contents), 0o600); err != nil {
			t.Fatal(err)
		}
		groups, errs := buildTestGroups(t, adapter, filepath.Dir(path), []string{path}, nil)
		if len(errs) != 0 || len(groups) != 1 || groups[0].Err != nil {
			t.Fatalf("groups=%+v errors=%v", groups, errs)
		}
		g := groups[0]
		if payload == `{"id":"valid"}` {
			if g.Session.SessionID != "valid" || len(g.Messages) != 1 || g.Messages[0].SessionID != "valid" || g.Reports[0].Failures.Count != 0 {
				t.Fatalf("valid group=%+v", g)
			}
			continue
		}
		if len(g.Reports) != 1 || g.Reports[0].Failures.Count != 1 {
			t.Fatalf("payload %s: reports=%+v", payload, g.Reports)
		}
		if got, want := g.Reports[0].Failures.Diagnostics.UnparsedDiagnostics[0].Error(), path+":2: session_meta payload.id is missing or empty"; got != want {
			t.Errorf("diagnostic = %q, want %q", got, want)
		}
		if g.Session.SessionID != "" || len(g.Messages) != 0 {
			t.Fatalf("invalid rollout has owner/messages: %+v", g)
		}
	}
}

func TestAdapter_ReportsMalformedRecordsAndKeepsOwner(t *testing.T) {
	const contents = `{"type":"session_meta","payload":[]}
{"type":"session_meta","payload":{"id":"child","cwd":"/child"}}
{"type":"session_meta","payload":{"id":"parent","cwd":"/parent"}}
{"type":"session_meta","payload":{"id":"parent","source":{"subagent":{"thread_spawn":{"parent_thread_id":123}}}}}
{"type":"session_meta","payload":{"id":""}}
{"type":"session_meta","payload":{"id":"parent","cwd":123}}
{"type":"response_item","payload":[]}
{"type":"response_item","payload":{"type":"message","role":"user","content":[{"type":"input_text","text":"hello"}]}}
`
	path := filepath.Join(t.TempDir(), "rollout.jsonl")
	if err := os.WriteFile(path, []byte(contents), 0o600); err != nil {
		t.Fatal(err)
	}
	groups, errs := buildTestGroups(t, NewAdapter(func(cwd string) string { return cwd }), filepath.Dir(path), []string{path}, nil)
	if len(errs) != 0 || len(groups) != 1 || groups[0].Err != nil || len(groups[0].Reports) != 1 {
		t.Fatalf("groups=%+v errors=%v", groups, errs)
	}
	g := groups[0]
	if g.Session.SessionID != "child" || g.Session.CWD != "/child" || len(g.Messages) != 1 || g.Messages[0].SessionID != "child" || g.Messages[0].Content != "hello" {
		t.Fatalf("group=%+v, want the first valid owner and its message", g)
	}
	diagnostics := g.Reports[0].Failures.Diagnostics.UnparsedDiagnostics
	lines := []int{1, 4, 5, 6, 7}
	if len(diagnostics) != len(lines) {
		t.Fatalf("diagnostics=%v, want lines %v", diagnostics, lines)
	}
	for i, line := range lines {
		if !strings.HasPrefix(diagnostics[i].Error(), fmt.Sprintf("%s:%d: ", path, line)) {
			t.Errorf("diagnostic %d=%v, want line %d", i, diagnostics[i], line)
		}
	}
}
