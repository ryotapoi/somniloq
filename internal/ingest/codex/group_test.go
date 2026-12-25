package codex

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"slices"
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
	check := func(group Group, data string, texts ...string) {
		t.Helper()
		state := group.States[0]
		if want := fmt.Sprintf("%x", sha256.Sum256([]byte(data))); state.ContentHash != want || state.FileSize != int64(len(data)) || state.LastOffset != int64(len(data)) {
			t.Fatalf("state=%+v want hash=%s size=%d", state, want, len(data))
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
		if failures.Count != 6 || failures.Diagnostics.UnparsedLines != 0 || len(failures.Diagnostics.UnparsedDiagnostics) != 0 {
			t.Fatalf("failures=%+v want only saved diagnostics", failures)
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
	check(changed, before, "first")

	appendToRollout(tail[at:])
	complete := build(unchanged, &changed.States[0])
	check(complete, before+during+tail[at:], "first", "second", "third")
}

func TestCanonicalizePayloadID(t *testing.T) {
	base := ingest.NormalizedMessage{Membership: "body", PayloadID: "same", OriginLine: 1, Role: "assistant", Timestamp: "time", Content: "a\n\nb", Blocks: []string{"a", "b"}}
	for _, tc := range []struct {
		name     string
		edit     func(*ingest.NormalizedMessage)
		conflict bool
	}{
		{"equal", func(*ingest.NormalizedMessage) {}, false},
		{"role", func(m *ingest.NormalizedMessage) { m.Role = "user" }, true},
		{"timestamp", func(m *ingest.NormalizedMessage) { m.Timestamp = "other" }, true},
		{"block boundary", func(m *ingest.NormalizedMessage) { m.Blocks = []string{"a\n\nb"} }, true},
		{"block content", func(m *ingest.NormalizedMessage) { m.Blocks = []string{"a", "c"} }, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			other := base
			other.OriginLine = 2
			tc.edit(&other)
			next := base
			next.PayloadID, next.OriginLine = "next", 3
			group := Group{Messages: []ingest.NormalizedMessage{base, other, next}}
			group.Canonicalize()
			if (group.Err != nil) != tc.conflict {
				t.Fatalf("error=%v, want conflict=%t", group.Err, tc.conflict)
			}
			if tc.conflict {
				return
			}
			if got := group.Messages; len(got) != 2 || got[0].OriginLine != 1 || got[0].Number != 1 || got[1].OriginLine != 3 || got[1].Number != 2 {
				t.Fatalf("messages=%+v, want the first copy and dense numbers", got)
			}
		})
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
			if bodies != len(c.Utterances) || !slices.Equal(contexts, c.ContextLines) || !slices.Equal(unresolved, c.UnresolvedLines) {
				t.Fatalf("bodies=%d context=%v unresolved=%v", bodies, contexts, unresolved)
			}
		})
	}
}

func TestCodexPreservesOwnerMetadataBlocksAndInvalidRawTimestamp(t *testing.T) {
	const data = `{"type":"session_meta","timestamp":"2026-10-01T00:00:00Z","payload":{"id":"child","cwd":"/child","cli_version":"child-version","git":{"branch":"child-branch"}}}
{"type":"session_meta","payload":{"id":"parent","cwd":"/parent","cli_version":"parent-version"}}
{"type":"response_item","timestamp":"bad-time","payload":{"type":"message","role":"assistant","content":[{"type":"output_text","text":" first "},{"type":"input_image","text":"image"},{"type":"output_text","text":""},{"type":"text","text":"\nlast\n"}]}}
{"type":"response_item","payload":{"type":"message","role":"user","content":[{"type":"input_text","text":" \n "}]}}
{"type":"response_item","payload":{"type":"message","role":"user","content":[{"type":"input_text","text":"next"}]}}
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
	if len(g.Messages) != 2 || !reflect.DeepEqual(g.Messages[0].Blocks, []string{" first ", "", "\nlast\n"}) || g.Messages[0].Content != " first \n\n\n\n\nlast\n" || g.Messages[0].Timestamp != "bad-time" || g.Messages[0].Number != 1 || g.Messages[1].Content != "next" || g.Messages[1].Timestamp != "" || g.Messages[1].Number != 2 {
		t.Fatalf("messages %+v", g.Messages)
	}
}
