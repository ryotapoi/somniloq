package claudecode

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/ryotapoi/somniloq/internal/ingest"
)

func TestBuildSnapshotsReusesRepositoryPerCWDWithinPass(t *testing.T) {
	root := t.TempDir()
	project := filepath.Join(root, "project")
	if err := os.Mkdir(project, 0755); err != nil {
		t.Fatal(err)
	}
	paths := []string{filepath.Join(project, "a.jsonl"), filepath.Join(project, "b.jsonl")}
	inputs := []struct {
		cwd, branch, role string
	}{
		{"/project/a", "main", "user"},
		{"/project/a", "feature", "assistant"},
		{"/project/b", "other", "user"},
		{"/not-a-repository", "", "user"},
	}
	for _, path := range paths {
		var data []byte
		for i, input := range inputs {
			record, err := json.Marshal(RawRecord{
				Type: input.role, UUID: filepath.Base(path) + string(rune('a'+i)), SessionID: "session",
				CWD: input.cwd, GitBranch: input.branch,
				Message: json.RawMessage(`{"role":"` + input.role + `","content":"text"}`),
			})
			if err != nil {
				t.Fatal(err)
			}
			data = append(data, record...)
			data = append(data, '\n')
		}
		if err := os.WriteFile(path, data, 0644); err != nil {
			t.Fatal(err)
		}
	}
	repositories := map[string]string{"/project/a": "/repo/a", "/project/b": "/repo/b", "/not-a-repository": ""}
	calls := map[string]int{}
	adapter := NewAdapter(func(cwd string) string {
		calls[cwd]++
		return repositories[cwd]
	})
	logs, scanErrors := adapter.ScanFiles(root)
	if len(scanErrors) != 0 || len(logs) != len(paths) {
		t.Fatalf("logs=%v scan errors=%v", logs, scanErrors)
	}
	for pass := 1; pass <= 2; pass++ {
		files, _, readErrors, diagnostics := adapter.BuildSnapshots(logs, "now", nil)
		if len(readErrors) != 0 || len(diagnostics) != 0 || len(files) != len(logs) {
			t.Fatalf("files=%d readErrors=%v diagnostics=%v", len(files), readErrors, diagnostics)
		}
		for _, file := range files {
			if file.Failures.Count != 0 || len(file.Records) != len(inputs) {
				t.Fatalf("records=%d failures=%v", len(file.Records), file.Failures)
			}
			for i, record := range file.Records {
				input := inputs[i]
				if record.Session.RepoPath != repositories[input.cwd] || record.Session.GitBranch != input.branch {
					t.Fatalf("pass=%d cwd=%q repo=%q branch=%q", pass, input.cwd, record.Session.RepoPath, record.Session.GitBranch)
				}
			}
		}
		for cwd := range repositories {
			if calls[cwd] != pass {
				t.Fatalf("pass=%d cwd=%q resolver calls=%d want=%d", pass, cwd, calls[cwd], pass)
			}
		}
		repositories["/project/a"] = "/repo/changed"
	}
}

func TestResolveParents(t *testing.T) {
	for _, tc := range []struct {
		name        string
		candidates  map[string]map[string]bool
		want        map[string]string
		diagnostics int
	}{
		{"one", map[string]map[string]bool{"child": {"root": true}}, map[string]string{"child": "root"}, 0},
		{"conflict", map[string]map[string]bool{"child": {"root": true, "sibling": true}}, map[string]string{"child": ""}, 1},
		{"cycle", map[string]map[string]bool{"a": {"b": true}, "b": {"a": true}, "leaf": {"a": true}}, map[string]string{"a": "", "b": "", "leaf": "a"}, 2},
		{"self", map[string]map[string]bool{"a": {"a": true}}, map[string]string{"a": ""}, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, diagnostics := resolveParents(tc.candidates)
			if !reflect.DeepEqual(got, tc.want) || len(diagnostics) != tc.diagnostics {
				t.Fatalf("parents=%v diagnostics=%v", got, diagnostics)
			}
		})
	}
}

func TestPhysicalParentEvidenceBoundaries(t *testing.T) {
	call := `{"type":"assistant","uuid":"call","sessionId":"r","message":{"role":"assistant","content":[{"type":"tool_use","id":"a","name":"Task"}]}}` + "\n"
	result := `{"type":"user","uuid":"result","sessionId":"r","toolUseResult":{"agentId":"child"},"message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"a"}]}}` + "\n"
	child := `{"type":"user","uuid":"child","sessionId":"r","agentId":"child","message":{"role":"user","content":"prompt with agentId child"}}` + "\n"
	otherCall := strings.ReplaceAll(call, `"sessionId":"r"`, `"sessionId":"other"`)
	otherResult := strings.ReplaceAll(result, `"sessionId":"r"`, `"sessionId":"other"`)
	agentWithText := strings.Replace(call, `[{"type":"tool_use","id":"a","name":"Task"}]`, `[{"type":"text","text":" first "},{"type":"tool_use","id":"a","name":"Agent"},{"type":"text","text":" second "}]`, 1)
	resultWithText := strings.Replace(result, `[{"type":"tool_result","tool_use_id":"a"}]`, `[{"type":"tool_result","tool_use_id":"a"},{"type":"text","text":"result text"}]`, 1)
	invalidResult := strings.Replace(resultWithText, `"text":"result text"}`, `"text":"result text"},{"type":"text","text":42}`, 1)
	for _, tc := range []struct {
		name, root, sibling, parent string
		rootText                    []string
		invalidLine                 int
	}{
		{"Task duplicate evidence", call + result + result, "", "r", nil, 0},
		{"Agent evidence with text", agentWithText + resultWithText, "", "r", []string{" first \n\n second ", "result text"}, 0},
		{"invalid result with partial text and evidence", call + invalidResult, "", "", nil, 2},
		{"different conversation", call + otherResult, "", "", nil, 0},
		{"reused call ID", call + otherResult + otherCall, "", "other", nil, 0},
		{"different physical file", call, result, "", nil, 0},
		{"different call", call + strings.ReplaceAll(result, `"tool_use_id":"a"`, `"tool_use_id":"b"`), "", "", nil, 0},
		{"different agent", call + strings.ReplaceAll(result, `"agentId":"child"`, `"agentId":"other"`), "", "", nil, 0},
		{"text ID only", call + `{"type":"user","uuid":"text","sessionId":"r","message":{"role":"user","content":"agentId child"}}` + "\n", "", "", []string{"agentId child"}, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			path := filepath.Join(root, "p/r.jsonl")
			childPath := filepath.Join(root, "p/r/subagents/agent-child.jsonl")
			if err := os.MkdirAll(filepath.Dir(childPath), 0755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte(tc.root), 0644); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(childPath, []byte(child), 0644); err != nil {
				t.Fatal(err)
			}
			if tc.sibling != "" {
				siblingPath := filepath.Join(root, "p/r/subagents/agent-sibling.jsonl")
				body := strings.ReplaceAll(tc.sibling, `"sessionId":"r"`, `"sessionId":"r","agentId":"sibling"`)
				if err := os.WriteFile(siblingPath, []byte(body), 0644); err != nil {
					t.Fatal(err)
				}
			}
			adapter := NewAdapter(func(cwd string) string { return cwd })
			logs, scanErrors := adapter.ScanFiles(root)
			if len(scanErrors) != 0 {
				t.Fatal(scanErrors)
			}
			files, updates, errors, _ := adapter.BuildSnapshots(logs, "now", nil)
			if len(errors) > 0 {
				t.Fatal(errors)
			}
			found := false
			for _, f := range files {
				var rootText []string
				for _, r := range f.Records {
					if r.Session.Identity == `["r","child"]` {
						found = true
						if r.Message.Content != "prompt with agentId child" {
							t.Fatalf("child content=%q", r.Message.Content)
						}
					}
					if f.State.JSONLPath == path {
						if r.Message.OriginLine == tc.invalidLine {
							t.Fatalf("invalid line appears in records: %+v", r)
						}
						if r.Message.Content != "" {
							rootText = append(rootText, r.Message.Content)
						}
					}
				}
				if f.State.JSONLPath != path {
					continue
				}
				if !slices.Equal(rootText, tc.rootText) {
					t.Fatalf("root text=%q, want %q", rootText, tc.rootText)
				}
				got := f.Diagnostics
				if tc.invalidLine == 0 {
					if got.UnparsedLines != 0 {
						t.Fatalf("unexpected diagnostics: %+v", got)
					}
				} else if got.UnparsedLines != 1 || len(got.UnparsedDiagnostics) != 1 || !strings.HasPrefix(got.UnparsedDiagnostics[0].Error(), fmt.Sprintf("%s:%d: ", path, tc.invalidLine)) {
					t.Fatalf("diagnostics=%+v, want invalid content on line %d", got, tc.invalidLine)
				}
			}
			if !found {
				t.Fatal("missing child")
			}
			parent, observed := updates[`["r","child"]`]
			if tc.parent == "" {
				if observed {
					t.Fatalf("child parent=%q, want no parent update", parent)
				}
			} else if want := ingest.Identity(tc.parent); !observed || parent != want {
				t.Fatalf("child parent=%q observed=%t, want %q", parent, observed, want)
			}
		})
	}
}

func TestBuildSnapshotsCursorDiagnostics(t *testing.T) {
	root := t.TempDir()
	project := filepath.Join(root, "project")
	if err := os.Mkdir(project, 0755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(project, "r.jsonl")
	adapter := NewAdapter(func(cwd string) string { return cwd })
	if err := os.WriteFile(path, []byte("bad\n"), 0644); err != nil {
		t.Fatal(err)
	}
	logs, scanErrors := adapter.ScanFiles(root)
	if len(scanErrors) != 0 {
		t.Fatal(scanErrors)
	}
	files, _, readErrors, _ := adapter.BuildSnapshots(logs, "before", nil)
	if len(readErrors) != 0 || len(files) != 1 {
		t.Fatalf("files=%v errors=%v", files, readErrors)
	}
	old := files[0].State
	for _, tc := range []struct {
		name, data string
		full       bool
		want       int
	}{
		{"unchanged", "bad\n", false, 0},
		{"append", "bad\nworse\n", false, 1},
		{"edited prefix", "BAD\nworse\n", false, 2},
		{"full", "bad\nworse\n", true, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := os.WriteFile(path, []byte(tc.data), 0644); err != nil {
				t.Fatal(err)
			}
			expected := map[string]*ingest.ImportState{path: &old}
			if tc.full {
				expected = nil
			}
			files, _, readErrors, _ := adapter.BuildSnapshots(logs, "after", expected)
			if len(readErrors) != 0 || len(files) != 1 {
				t.Fatalf("files=%v errors=%v", files, readErrors)
			}
			got := files[0].Diagnostics
			if got.UnparsedLines != tc.want || len(got.UnparsedDiagnostics) != tc.want {
				t.Fatalf("diagnostics=%+v want=%d", got, tc.want)
			}
		})
	}
}
