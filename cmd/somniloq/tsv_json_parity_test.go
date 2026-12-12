package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/ryotapoi/somniloq/internal/core"
)

func decodeTSVField(t *testing.T, field string) any {
	t.Helper()
	if field == `\N` {
		return nil
	}
	var b strings.Builder
	for i := 0; i < len(field); i++ {
		if field[i] != '\\' {
			b.WriteByte(field[i])
			continue
		}
		i++
		switch field[i] {
		case '\\':
			b.WriteByte('\\')
		case 't':
			b.WriteByte('\t')
		case 'n':
			b.WriteByte('\n')
		case 'r':
			b.WriteByte('\r')
		case 'x':
			code, err := strconv.ParseUint(field[i+1:i+3], 16, 8)
			if err != nil {
				t.Fatalf("bad escape in %q", field)
			}
			b.WriteRune(rune(code))
			i += 2
		default:
			t.Fatalf("bad escape in %q", field)
		}
	}
	return b.String()
}

func TestTSVColumnsMatchJSONFields(t *testing.T) {
	base, err := filepath.Abs("../../internal/ingest/testdata/v0.14.0")
	if err != nil {
		t.Fatal(err)
	}
	spanRoot := t.TempDir()
	span := strings.Join([]string{
		`{"type":"session_meta","timestamp":"2026-10-01T00:00:00Z","payload":{"id":"span","timestamp":"2026-10-01T00:00:00Z","cwd":"/fixtures/span"}}`,
		`{"type":"response_item","timestamp":"2026-10-01T00:01:00Z","payload":{"type":"message","role":"user","content":[{"type":"input_text","text":"early question"}]}}`,
		`{"type":"response_item","timestamp":"2026-10-03T00:00:00Z","payload":{"type":"message","role":"assistant","content":[{"type":"output_text","text":"late answer"}]}}`,
	}, "\n") + "\n"
	if err := os.WriteFile(filepath.Join(spanRoot, "rollout-span.jsonl"), []byte(span), 0o600); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "history.db")
	db, err := core.OpenDB(path)
	if err != nil {
		t.Fatal(err)
	}
	r, err := importTestLogs(path, core.ImportOptions{Inputs: []core.Input{
		{Source: core.SourceCodex, Root: filepath.Join(base, "codex/input-a")},
		{Source: core.SourceClaudeCode, Root: filepath.Join(base, "claude-code/input-a")},
		{Source: core.SourceCursorAgent, Root: filepath.Join(base, "cursor-agent/input-a")},
		{Source: core.SourceCodex, Root: spanRoot},
	}})
	if err != nil || len(r.Errors) > 0 {
		t.Fatalf("import %v %+v", err, r)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	open := func() (*core.DB, error) { return core.OpenDBRead(path) }
	run := func(command func([]string, func() (*core.DB, error), config, *bytes.Buffer, *bytes.Buffer) (int, error), args ...string) []byte {
		t.Helper()
		var out, errOut bytes.Buffer
		if code, err := command(args, open, config{}, &out, &errOut); code != 0 || err != nil {
			t.Fatalf("%v: code=%d err=%v stderr=%s", args, code, err, errOut.String())
		}
		return out.Bytes()
	}
	search := func(args []string, open func() (*core.DB, error), cfg config, out, errOut *bytes.Buffer) (int, error) {
		return searchCmd(args, open, cfg, out, errOut)
	}
	show := func(args []string, open func() (*core.DB, error), cfg config, out, errOut *bytes.Buffer) (int, error) {
		return showCmd(args, open, cfg, out, errOut)
	}

	var groups struct{ Items []core.SearchGroup }
	if err := json.Unmarshal(run(search, "--format", "json"), &groups); err != nil {
		t.Fatal(err)
	}
	var members []string
	for _, group := range groups.Items {
		members = append(members, group.Members...)
	}
	cases := map[string]struct {
		command func([]string, func() (*core.DB, error), config, *bytes.Buffer, *bytes.Buffer) (int, error)
		args    []string
	}{
		"search list":   {search, nil},
		"search detail": {search, []string{"--session", groups.Items[0].REF, "-e", "[a-z]+"}},
		"show":          {show, members},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			var page struct{ Items []map[string]any }
			if err := json.Unmarshal(run(tc.command, append([]string{"--format", "json"}, tc.args...)...), &page); err != nil {
				t.Fatal(err)
			}
			lines := strings.Split(strings.TrimSuffix(string(run(tc.command, append([]string{"--format", "tsv"}, tc.args...)...)), "\n"), "\n")
			header := strings.Split(lines[1], "\t")
			rows := lines[2:]
			if len(rows) != len(page.Items) || len(rows) < 2 {
				t.Fatalf("tsv rows=%d json items=%d", len(rows), len(page.Items))
			}
			for i, row := range rows {
				item := page.Items[i]
				fields := strings.Split(row, "\t")
				if len(fields) != len(header) || len(header) != len(item) {
					t.Fatalf("row %d: %d fields, %d header columns, %d json fields", i, len(fields), len(header), len(item))
				}
				for c, column := range header {
					want, ok := item[column]
					if !ok {
						t.Fatalf("header column %q is not a json field", column)
					}
					var got any
					switch want.(type) {
					case []any:
						if err := json.Unmarshal([]byte(fields[c]), &got); err != nil {
							t.Fatalf("row %d %s: %v", i, column, err)
						}
					case float64:
						n, err := strconv.ParseFloat(fields[c], 64)
						if err != nil {
							t.Fatalf("row %d %s: %v", i, column, err)
						}
						got = n
					default:
						got = decodeTSVField(t, fields[c])
					}
					if !reflect.DeepEqual(got, want) {
						t.Errorf("row %d column %s: tsv %#v, json %#v", i, column, got, want)
					}
				}
			}
		})
	}
}
