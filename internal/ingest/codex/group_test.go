package codex

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/ryotapoi/somniloq/internal/ingest"
)

func buildTestGroups(t *testing.T, adapter Adapter, root string, paths []string, expected map[string]*ingest.ImportState) ([]Group, []error) {
	t.Helper()
	index, errs := adapter.BuildImportIndex(paths)
	if len(errs) != 0 {
		return nil, errs
	}
	pass := adapter.ForImportPass()
	var groups []Group
	for _, owner := range index {
		loaded, _, readErrs := pass.BuildGroups(root, owner, expected)
		groups = append(groups, loaded...)
		errs = append(errs, readErrs...)
	}
	return groups, errs
}

func TestHashBeforeAppendDoesNotBecomeParsedCursor(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "rollout.jsonl")
	before := []byte(`{"type":"session_meta","payload":{"id":"owner","cwd":""}}` + "\n" +
		`{"type":"response_item","payload":{"type":"message","role":"user","content":[{"type":"input_text","text":"first"}]}}` + "\n")
	if err := os.WriteFile(path, before, 0600); err != nil {
		t.Fatal(err)
	}
	previousHash, err := HashFile(path, make([]byte, 32*1024))
	if err != nil {
		t.Fatal(err)
	}
	beforeSum := sha256.Sum256(before)
	if previousHash != hex.EncodeToString(beforeSum[:]) {
		t.Fatal("streamed hash differs from file content")
	}
	appendix := []byte(`{"type":"response_item","payload":{"type":"message","role":"user","content":[{"type":"input_text","text":"second"}]}}` + "\n")
	after := append(before, appendix...)
	if err := os.WriteFile(path, after, 0600); err != nil {
		t.Fatal(err)
	}
	groups, errs := buildTestGroups(t, NewAdapter(func(string) string { return "" }), root, []string{path}, nil)
	if len(errs) != 0 || len(groups) != 1 || len(groups[0].States) != 1 || len(groups[0].Messages) != 2 {
		t.Fatalf("groups=%+v errors=%v", groups, errs)
	}
	state := groups[0].States[0]
	fullHash := sha256.Sum256(after)
	if state.ContentHash != hex.EncodeToString(fullHash[:]) || state.ContentHash == previousHash || state.FileSize != int64(len(after)) || state.LastOffset != state.FileSize {
		t.Fatalf("cursor=%+v preflight hash=%s", state, previousHash)
	}
	if _, err := HashFile(filepath.Join(root, "missing.jsonl"), make([]byte, 32*1024)); err == nil {
		t.Fatal("missing rollout must fail hash preflight")
	}
}

func TestAppendDuringRolloutReadKeepsCursorAndBodyTogether(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "rollout.jsonl")
	message := func(text string) string {
		return fmt.Sprintf(`{"type":"response_item","payload":{"type":"message","role":"user","content":[{"type":"input_text","text":%q}]}}`+"\n", text)
	}
	const meta = `{"type":"session_meta","payload":{"id":"owner"}}` + "\r\n"
	before := meta + strings.Repeat("{\n", 6) + "\n" + message("first")
	tail := message("third")
	at := len(tail) / 2
	during := message("second") + tail[:at]
	if err := os.WriteFile(path, []byte(before), 0600); err != nil {
		t.Fatal(err)
	}

	build := func(adapter Adapter, old *ingest.ImportState) Group {
		t.Helper()
		groups, errs := buildTestGroups(t, adapter, root, []string{path}, map[string]*ingest.ImportState{path: old})
		if len(errs) != 0 || len(groups) != 1 || len(groups[0].States) != 1 || groups[0].Err != nil {
			t.Fatalf("groups=%+v errors=%v", groups, errs)
		}
		return groups[0]
	}
	check := func(group Group, data string, unconsumed int, diagnostics int, texts ...string) {
		t.Helper()
		state := group.States[0]
		if want := fmt.Sprintf("%x", sha256.Sum256([]byte(data))); state.ContentHash != want || state.FileSize != int64(len(data)) || state.LastOffset != int64(len(data)-unconsumed) {
			t.Fatalf("state=%+v want hash=%s size=%d offset=%d", state, want, len(data), len(data)-unconsumed)
		}
		if len(group.Messages) != len(texts) {
			t.Fatalf("messages=%+v want %v", group.Messages, texts)
		}
		for i, text := range texts {
			if group.Messages[i].Content != text {
				t.Fatalf("message %d=%+v want %q", i, group.Messages[i], text)
			}
		}
		failures := group.Reports[0].Failures
		first, ok := failures.First.(*ParseFailure)
		if failures.Count != 6+diagnostics || !ok || first.Line != 2 ||
			failures.Diagnostics.UnparsedLines != diagnostics || len(failures.Diagnostics.UnparsedDiagnostics) != diagnostics {
			t.Fatalf("failures=%+v want %d new diagnostics", failures, diagnostics)
		}
	}
	appendToRollout := func(data string) {
		t.Helper()
		file, err := os.OpenFile(path, os.O_WRONLY|os.O_APPEND, 0600)
		if err != nil {
			t.Fatal(err)
		}
		_, writeErr := file.WriteString(data)
		closeErr := file.Close()
		if writeErr != nil || closeErr != nil {
			t.Fatalf("append=%v close=%v", writeErr, closeErr)
		}
	}

	unchanged := NewAdapter(func(string) string { return "" })
	initial := build(unchanged, nil)
	changed := build(NewAdapter(func(string) string {
		appendToRollout(during)
		return ""
	}), &initial.States[0])
	if len(changed.Messages) == 1 {
		check(changed, before, 0, 0, "first")
	} else {
		check(changed, before+during, at, 1, "first", "second")
	}

	appendToRollout(tail[at:])
	complete := build(unchanged, &changed.States[0])
	check(complete, before+during+tail[at:], 0, 0, "first", "second", "third")
}

func TestSamePayloadPreservesSignatureFields(t *testing.T) {
	base := ingest.NormalizedMessage{Role: "assistant", Timestamp: "time", Blocks: []string{"a", "b"}}
	for _, tc := range []struct {
		name string
		edit func(*ingest.NormalizedMessage)
		want bool
	}{
		{"equal", func(*ingest.NormalizedMessage) {}, true},
		{"role", func(m *ingest.NormalizedMessage) { m.Role = "user" }, false},
		{"timestamp", func(m *ingest.NormalizedMessage) { m.Timestamp = "other" }, false},
		{"block boundary", func(m *ingest.NormalizedMessage) { m.Blocks = []string{"a\n\nb"} }, false},
		{"block content", func(m *ingest.NormalizedMessage) { m.Blocks = []string{"a", "c"} }, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			other := base
			tc.edit(&other)
			if got := samePayload(base, other); got != tc.want {
				t.Fatalf("samePayload=%t, want %t", got, tc.want)
			}
		})
	}
	if samePayload(ingest.NormalizedMessage{}, ingest.NormalizedMessage{Blocks: []string{}}) {
		t.Fatal("nil and empty blocks have distinct JSON signatures")
	}
}

func TestCodexPayloadDedupKeepsFirstMessageAndNumbers(t *testing.T) {
	const meta = `{"type":"session_meta","payload":{"id":"owner"}}` + "\n"
	line := func(id, text string) string {
		return `{"type":"response_item","timestamp":"time","payload":{"type":"message","role":"assistant","id":"` + id + `","content":[{"type":"output_text","text":"` + text + `"}]}}` + "\n"
	}
	path := filepath.Join(t.TempDir(), "rollout.jsonl")
	data := meta + line("a", "first") + line("a", "first") + line("b", "second") + line("b", "second") + line("c", "third")
	if err := os.WriteFile(path, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	adapter := NewAdapter(func(s string) string { return s })
	groups, errs := buildTestGroups(t, adapter, filepath.Dir(path), []string{path}, nil)
	if len(errs) != 0 || len(groups) != 1 || groups[0].Err != nil {
		t.Fatalf("groups=%+v errors=%v", groups, errs)
	}
	messages := groups[0].Messages
	if len(messages) != 3 {
		t.Fatalf("messages=%+v", messages)
	}
	for i, want := range []string{"first", "second", "third"} {
		if messages[i].Content != want || messages[i].Number != i+1 || messages[i].OriginLine != 2*i+2 {
			t.Fatalf("message %d: %+v", i, messages[i])
		}
	}

}

func TestImportIndexGroupsLateOwners(t *testing.T) {
	root := t.TempDir()
	contents := map[string]string{
		"a.jsonl": "{broken}\n" + `{"type":"session_meta","payload":{}}` + "\n" +
			`{"type":"session_meta","payload":{"id":"shared"}}` + "\n" + `{"type":"session_meta","payload":{"id":"later"}}` + "\n",
		"b.jsonl": `{"type":"session_meta","payload":{"id":"shared"}}`,
		"c.jsonl": "{broken}\n",
		"d.jsonl": "",
	}
	var paths []string
	for name, content := range contents {
		path := filepath.Join(root, name)
		if err := os.WriteFile(path, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
		paths = append(paths, path)
	}
	groups, errs := NewAdapter(func(s string) string { return s }).BuildImportIndex(paths)
	if len(errs) != 0 || len(groups) != 3 || groups[0].ID() != "shared" || len(groups[0].Paths()) != 2 || groups[1].ID() != "" || groups[2].ID() != "" {
		t.Fatalf("groups=%+v errors=%v", groups, errs)
	}
	if groups, errs := NewAdapter(func(s string) string { return s }).BuildImportIndex([]string{root}); len(groups) != 0 || len(errs) != 1 {
		t.Fatalf("indexed unreadable log: groups=%+v errors=%v", groups, errs)
	}
}

type readWithError struct {
	*strings.Reader
	err error
}

func (r readWithError) Read(p []byte) (int, error) {
	n, _ := r.Reader.Read(p)
	return n, r.err
}

func TestImportOwnerReturnsReadErrors(t *testing.T) {
	const meta = `{"type":"session_meta","payload":{"id":"owner"}}`
	readErr := errors.New("rollout read failed")
	readers := map[string]io.Reader{
		"before owner":       iotest.ErrReader(readErr),
		"unterminated owner": readWithError{strings.NewReader(meta), readErr},
		"buffered tail":      readWithError{strings.NewReader(meta + "\n{partial"), readErr},
		"after owner":        io.MultiReader(strings.NewReader(meta+"\n"), iotest.ErrReader(readErr)),
	}
	for name, reader := range readers {
		t.Run(name, func(t *testing.T) {
			if owner, err := importOwner(reader); owner != "" || !errors.Is(err, readErr) {
				t.Fatalf("owner=%q error=%v, want no owner and %v", owner, err, readErr)
			}
		})
	}
}

func TestCodexFixtureOracle(t *testing.T) {
	root := filepath.Join("..", "testdata", "v0.14.0")
	data, err := os.ReadFile(filepath.Join(root, "expected.json"))
	if err != nil {
		t.Fatal(err)
	}
	var oracle struct {
		Cases []struct {
			Path       string
			Identity   []string
			Parent     []string
			Utterances []struct {
				Line      int
				Number    int
				Role      string
				Text      string
				Timestamp *string
			}
			ContextLines    []int `json:"context_lines"`
			UnresolvedLines []int `json:"unresolved_lines"`
		}
	}
	if err := json.Unmarshal(data, &oracle); err != nil {
		t.Fatal(err)
	}
	for _, c := range oracle.Cases {
		if len(c.Path) < 6 || c.Path[:6] != "codex/" || c.Path == "codex/input-a/child-extra.jsonl" {
			continue
		}
		t.Run(c.Path, func(t *testing.T) {
			path := filepath.Join(root, c.Path)
			groups, errs := buildTestGroups(t, NewAdapter(func(cwd string) string { return cwd }), filepath.Dir(path), []string{path}, nil)
			if len(errs) != 0 || len(groups) != 1 || groups[0].Err != nil {
				t.Fatalf("groups=%+v errors=%v", groups, errs)
			}
			g := groups[0]
			if g.Session.SessionID != c.Identity[0] {
				t.Fatalf("owner=%q", g.Session.SessionID)
			}
			parent := ""
			if len(c.Parent) > 0 {
				parent = c.Parent[0]
			}
			if g.Session.ParentSessionID != parent {
				t.Fatalf("parent=%q want %q", g.Session.ParentSessionID, parent)
			}
			var contexts, unresolved []int
			var bodies int
			for _, m := range g.Messages {
				switch m.Membership {
				case "context":
					contexts = append(contexts, m.OriginLine)
				case "unresolved":
					unresolved = append(unresolved, m.OriginLine)
				case "body":
					if bodies >= len(c.Utterances) {
						t.Fatalf("unexpected body %+v", m)
					}
					want := c.Utterances[bodies]
					bodies++
					timestamp := ""
					if want.Timestamp != nil {
						timestamp = *want.Timestamp
					}
					if m.OriginLine != want.Line || m.Number != want.Number || m.Role != want.Role || m.Content != want.Text || m.Timestamp != timestamp {
						t.Fatalf("body=%+v want=%+v", m, want)
					}
				}
			}
			if bodies != len(c.Utterances) || !sameInts(contexts, c.ContextLines) || !sameInts(unresolved, c.UnresolvedLines) {
				t.Fatalf("bodies=%d context=%v unresolved=%v", bodies, contexts, unresolved)
			}
		})
	}
}
func sameInts(a, b []int) bool { return len(a) == len(b) && (len(a) == 0 || reflect.DeepEqual(a, b)) }

func TestCodexPreservesOwnerMetadataBlocksAndInvalidRawTimestamp(t *testing.T) {
	const data = `{"type":"session_meta","timestamp":"2026-10-01T00:00:00Z","payload":{"id":"child","cwd":"/child","cli_version":"child-version","git":{"branch":"child-branch"}}}
{"type":"session_meta","payload":{"id":"parent","cwd":"/parent","cli_version":"parent-version"}}
{"type":"response_item","timestamp":"bad-time","payload":{"type":"message","role":"assistant","content":[{"type":"output_text","text":" first "},{"type":"output_text","text":""},{"type":"text","text":"\nlast\n"}]}}
{"type":"response_item","payload":{"type":"message","role":"user","content":[{"type":"input_text","text":" \n "}]}}
`
	path := filepath.Join(t.TempDir(), "rollout.jsonl")
	if err := os.WriteFile(path, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	groups, errs := buildTestGroups(t, NewAdapter(func(cwd string) string { return cwd }), filepath.Dir(path), []string{path}, nil)
	if len(errs) > 0 || len(groups) != 1 {
		t.Fatalf("%+v %v", groups, errs)
	}
	g := groups[0]
	if g.Session.CWD != "/child" || g.Session.Version != "child-version" || g.Session.GitBranch != "child-branch" {
		t.Fatalf("owner metadata %+v", g.Session)
	}
	if len(g.Messages) != 1 || !reflect.DeepEqual(g.Messages[0].Blocks, []string{" first ", "", "\nlast\n"}) || g.Messages[0].Timestamp != "bad-time" || g.Messages[0].Number != 1 {
		t.Fatalf("messages %+v", g.Messages)
	}
}
