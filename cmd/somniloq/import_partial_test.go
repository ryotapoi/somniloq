package main

import (
	"bytes"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ryotapoi/somniloq/internal/core"
	"modernc.org/sqlite"
)

func TestImportConfiguredCmdEscapesControlCharactersInDiagnostics(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	const conflictMetadata = `{"type":"session_meta","payload":{"id":"owner\n\u001b","source":{"subagent":{"thread_spawn":{"parent_thread_id":%q}}}}}` + "\n"
	const regularMetadata = `{"type":"session_meta","payload":{"id":"%s"}}` + "\n"
	pathWithSeparators := filepath.Join("nested\u2028\u2029", "d.jsonl")
	for path, data := range map[string]string{
		"a.jsonl":          fmt.Sprintf(conflictMetadata, "parent-a") + codexRecoveryBodyLine("A"),
		"b.jsonl":          fmt.Sprintf(conflictMetadata, "parent-b") + codexRecoveryBodyLine("B"),
		"c.jsonl":          fmt.Sprintf(regularMetadata, "ordinary") + "{\n" + codexRecoveryBodyLine("C"),
		pathWithSeparators: fmt.Sprintf(regularMetadata, "nested") + "{\n" + codexRecoveryBodyLine("D"),
	} {
		path = filepath.Join(root, path)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	cfg := config{
		DB:     filepath.Join(t.TempDir(), "history.db"),
		Inputs: []core.Input{{Source: core.SourceCodex, Root: root}},
	}
	var stdout, stderr bytes.Buffer
	code, err := importConfiguredCmd([]string{"--source", "codex"}, func(full bool) (*core.DB, error) {
		return openDB(cfg.DB, full)
	}, cfg, strings.NewReader(""), &stdout, &stderr, false)
	if code != 1 || err != nil {
		t.Fatalf("exit = %d, err = %v, want exit 1 and no error", code, err)
	}
	if want := "Imported 2 files (4 scanned, 0 skipped, 2 failed, 2 unparsed lines)\n"; stdout.String() != want {
		t.Errorf("stdout = %q, want %q", stdout.String(), want)
	}
	wantStderr := `  error: "owner\n\x1b: conflicting explicit parent references"` + "\n" +
		fmt.Sprintf("  error: %s:2: unexpected end of JSON input\n", filepath.Join(root, "c.jsonl")) +
		fmt.Sprintf("  error: %q\n", filepath.Join(root, pathWithSeparators)+":2: unexpected end of JSON input")
	if stderr.String() != wantStderr {
		t.Errorf("stderr = %q, want %q", stderr.String(), wantStderr)
	}
}

func TestImportConfiguredCmdPreservesOwnerUntilRolloutRecovers(t *testing.T) {
	metadata := `{"type":"session_meta","payload":{"id":"owner","cwd":""}}` + "\n"
	a := metadata + codexRecoveryBodyLine("A")
	aWithoutFinalNewline := metadata + "not json\n" + strings.TrimSuffix(codexRecoveryBodyLine("A"), "\n")
	for _, test := range []struct {
		name               string
		originalA          string
		brokenA            string
		malformedRowsB     int
		initialDiagnostics []string
		blockedDiagnostics []string
	}{
		{
			name:               "diagnostic_cap",
			originalA:          a,
			brokenA:            metadata + "not json\n",
			malformedRowsB:     5,
			blockedDiagnostics: []string{"a.jsonl:2:", "b.jsonl:4:", "b.jsonl:5:", "b.jsonl:6:", "b.jsonl:7:"},
		},
		{
			name:               "historical_line",
			originalA:          aWithoutFinalNewline,
			brokenA:            aWithoutFinalNewline + "!\n",
			malformedRowsB:     4,
			initialDiagnostics: []string{"a.jsonl:2:"},
			blockedDiagnostics: []string{"a.jsonl:3:", "b.jsonl:4:", "b.jsonl:5:", "b.jsonl:6:", "b.jsonl:7:"},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			testCodexOwnerRolloutRecovery(t, metadata, test.originalA, test.brokenA, test.malformedRowsB, test.initialDiagnostics, test.blockedDiagnostics)
		})
	}
}

func codexRecoveryBodyLine(text string) string {
	return fmt.Sprintf(`{"type":"response_item","payload":{"type":"message","role":"user","content":[{"type":"input_text","text":%q}]}}`+"\n", text)
}

func testCodexOwnerRolloutRecovery(t *testing.T, metadata, originalA, brokenA string, malformedRowsB int, initialDiagnostics, blockedDiagnostics []string) {
	t.Helper()
	dir := t.TempDir()
	root := filepath.Join(dir, "input")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	cfg := config{DB: filepath.Join(dir, "import.db"), Inputs: []core.Input{{Source: core.SourceCodex, Root: root}}}
	open := func(bool) (*core.DB, error) { return openDB(cfg.DB, false) }
	write := func(name, data string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(root, name), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	runImport := func(wantCode int) (string, string) {
		t.Helper()
		var stdout, stderr bytes.Buffer
		code, err := importConfiguredCmd([]string{"--source", "codex"}, open, cfg, strings.NewReader(""), &stdout, &stderr, false)
		if code != wantCode || err != nil {
			t.Errorf("import exit=%d, err=%v, want exit=%d; stdout=%q, stderr=%q", code, err, wantCode, stdout.String(), stderr.String())
		}
		return stdout.String(), stderr.String()
	}
	assertBody := func(want ...string) {
		t.Helper()
		db, err := open(false)
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		messages, err := db.GetMessages(importedInputID(t, db, core.SourceCodex, root), core.SourceCodex, "owner")
		if err != nil {
			t.Fatal(err)
		}
		var texts []string
		for i, message := range messages {
			texts = append(texts, message.Content)
			if message.Number != i+1 {
				t.Errorf("message %q number=%d, want %d", message.Content, message.Number, i+1)
			}
		}
		if !slices.Equal(texts, want) {
			t.Errorf("body=%q, want %q", texts, want)
		}
	}
	diagnosticLocation := regexp.MustCompile(`[ab]\.jsonl:[0-9]+:`)
	assertDiagnostics := func(stderr string, want []string) {
		t.Helper()
		if got := diagnosticLocation.FindAllString(stderr, -1); !slices.Equal(got, want) {
			t.Errorf("diagnostics=%q, want %q; stderr=%q", got, want, stderr)
		}
	}
	b := metadata + codexRecoveryBodyLine("B")
	write("a.jsonl", originalA)
	write("b.jsonl", b)
	_, stderr := runImport(0)
	assertDiagnostics(stderr, initialDiagnostics)
	assertBody("A", "B")

	write("a.jsonl", brokenA)
	b += codexRecoveryBodyLine("B append")
	for i := range malformedRowsB {
		b += fmt.Sprintf("not json %d\n", i)
	}
	write("b.jsonl", b)
	stdout, stderr := runImport(1)
	if want := fmt.Sprintf("Imported 0 files (2 scanned, 0 skipped, 2 failed, %d unparsed lines)\n", malformedRowsB+1); stdout != want {
		t.Errorf("stdout=%q, want %q", stdout, want)
	}
	assertDiagnostics(stderr, blockedDiagnostics)
	assertBody("A", "B")

	write("a.jsonl", originalA)
	runImport(0)
	assertBody("A", "B", "B append")
}

func TestImportConfiguredCmdRetainsSummaryAndEarlierDiagnosticOnFatalError(t *testing.T) {
	dir := t.TempDir()
	root := filepath.Join(dir, "input")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"a", "b", "c", "d"} {
		data := fmt.Sprintf(`{"type":"session_meta","payload":{"id":%q,"cwd":""}}
{"type":"response_item","payload":{"type":"message","role":"user","content":[{"type":"input_text","text":"body"}]}}
`, id)
		if err := os.WriteFile(filepath.Join(root, id+".jsonl"), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	var db *core.DB
	fn := fmt.Sprintf("close_import_%d", time.Now().UnixNano())
	if err := sqlite.RegisterScalarFunction(fn, 0, func(*sqlite.FunctionContext, []driver.Value) (driver.Value, error) { return int64(0), db.Close() }); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "import.db")
	var err error
	db, err = core.OpenDB(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	setup, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer setup.Close()
	for _, query := range []string{
		"CREATE TRIGGER reject_group BEFORE INSERT ON sessions WHEN NEW.session_id='b' BEGIN SELECT RAISE(ABORT, 'initial failure'); END",
		"CREATE TRIGGER close_writer AFTER INSERT ON sessions WHEN NEW.session_id='c' BEGIN SELECT " + fn + "(); END",
	} {
		if _, err := setup.Exec(query); err != nil {
			t.Fatal(err)
		}
	}
	var out, errOut bytes.Buffer
	code, err := importConfiguredCmd(nil, staticImportDB(db), config{DB: filepath.Join(t.TempDir(), "test.db"), Inputs: []core.Input{{Source: core.SourceCodex, Root: root}}}, strings.NewReader(""), &out, &errOut, false)
	if code != 1 || err == nil || !strings.Contains(err.Error(), "d: begin: sql: database is closed") {
		t.Fatalf("exit=%d err=%v", code, err)
	}
	if out.String() != "Imported 2 files (4 scanned, 0 skipped, 2 failed, 0 unparsed lines)\n" {
		t.Fatalf("stdout: %q", out.String())
	}
	if !strings.Contains(errOut.String(), "b: constraint failed: initial failure") {
		t.Fatalf("initial diagnostic lost: %q", errOut.String())
	}
}

func TestImportConfiguredCmdReportsDiagnosticsWhenSummaryWriteFails(t *testing.T) {
	root := filepath.Join(t.TempDir(), "input")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	data := `{"type":"session_meta","payload":{"id":"a","cwd":""}}
{"type":"response_item","payload":{"type":"message","role":"user","content":[{"type":"input_text","text":"body"}]}}
not json
`
	if err := os.WriteFile(filepath.Join(root, "a.jsonl"), []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	db, err := core.OpenDB(filepath.Join(t.TempDir(), "import.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var errOut bytes.Buffer
	code, err := importConfiguredCmd(nil, staticImportDB(db), config{DB: filepath.Join(t.TempDir(), "test.db"), Inputs: []core.Input{{Source: core.SourceCodex, Root: root}}}, strings.NewReader(""), failWriter{}, &errOut, false)
	if code != 1 || !errors.Is(err, errFailWriter) {
		t.Fatalf("exit=%d err=%v", code, err)
	}
	if !strings.Contains(errOut.String(), "a.jsonl:3:") {
		t.Fatalf("diagnostic lost: %q", errOut.String())
	}
}
