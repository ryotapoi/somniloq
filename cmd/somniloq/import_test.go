package main

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/ryotapoi/somniloq/internal/core"
)

func TestImportConfiguredCmd_ConfirmationIOErrorDoesNotOpenDB(t *testing.T) {
	readErr := errors.New("read failed")
	tests := []struct {
		name string
		in   io.Reader
		err  io.Writer
		want error
	}{
		{"prompt write", strings.NewReader("y\\n"), failWriter{}, errFailWriter},
		{"read", &readError{err: readErr}, &bytes.Buffer{}, readErr},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			opened := false
			open := func(bool) (*core.DB, error) {
				opened = true
				return nil, errors.New("openDB must not be called after confirmation I/O error")
			}
			code, err := importConfiguredCmd([]string{"--full"}, open, config{}, tt.in, &bytes.Buffer{}, tt.err, true)
			if code != 1 {
				t.Errorf("exit code = %d, want 1", code)
			}
			if !errors.Is(err, tt.want) {
				t.Errorf("error = %v, want %v", err, tt.want)
			}
			if opened {
				t.Error("openDB was called after confirmation I/O error")
			}
		})
	}
}

func TestImportConfiguredCmd_FullConfirmation(t *testing.T) {
	const prompt = "This will rebuild selected inputs and re-import. Continue? [y/N] "
	const summary = "Imported 1 files (1 scanned, 0 skipped, 0 failed, 0 unparsed lines)\n"

	tests := []struct {
		name       string
		args       []string
		input      string
		isTTY      bool
		wantCode   int
		wantError  string
		wantOut    string
		wantErrOut string
		wantOpen   bool
		wantFull   bool
	}{
		{"non-TTY without yes", []string{"--full"}, "", false, 1, "--full requires confirmation; use --yes to skip in non-interactive mode", "", "", false, false},
		{"TTY rejects", []string{"--full"}, "n\n", true, 0, "", "", prompt, false, false},
		{"TTY confirms", []string{"--full"}, "y\n", true, 0, "", summary, prompt, true, true},
		{"non-TTY with yes", []string{"--full", "--yes"}, "", false, 0, "", summary, "", true, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			projectsDir := filepath.Join(dir, "projects")
			projectDir := filepath.Join(projectsDir, "-test-project")
			if err := os.MkdirAll(projectDir, 0o755); err != nil {
				t.Fatalf("MkdirAll: %v", err)
			}
			writeSession := func(sessionID, content string) string {
				path := filepath.Join(projectDir, sessionID+".jsonl")
				jsonl := `{"type":"user","uuid":"` + sessionID + `-u1","sessionId":"` + sessionID + `","timestamp":"2026-03-28T14:00:00Z","cwd":"","gitBranch":"main","version":"2.1.86","isSidechain":false,"message":{"role":"user","content":"` + content + `"}}` + "\n"
				if err := os.WriteFile(path, []byte(jsonl), 0o644); err != nil {
					t.Fatalf("WriteFile(%s): %v", path, err)
				}
				return path
			}
			oldPath := writeSession("old", "old content")
			writeSession("kept", "kept content")
			dbPath := filepath.Join(dir, "somniloq.db")
			open := func(bool) (*core.DB, error) { return core.OpenDB(dbPath) }
			cfg := config{DB: dbPath, Inputs: []core.Input{{Source: core.SourceClaudeCode, Root: projectsDir}}}

			var seedOut, seedErrOut bytes.Buffer
			code, err := importConfiguredCmd([]string{"--source", "claude-code"}, open, cfg, strings.NewReader(""), &seedOut, &seedErrOut, false)
			if code != 0 || err != nil {
				t.Fatalf("seed importConfiguredCmd = (%d, %v), stdout = %q, stderr = %q", code, err, seedOut.String(), seedErrOut.String())
			}
			if got, want := seedOut.String(), "Imported 2 files (2 scanned, 0 skipped, 0 failed, 0 unparsed lines)\n"; got != want {
				t.Fatalf("seed stdout = %q, want %q", got, want)
			}
			if err := os.Remove(oldPath); err != nil {
				t.Fatalf("Remove(%s): %v", oldPath, err)
			}

			openCalls := 0
			countedOpen := func(bool) (*core.DB, error) {
				openCalls++
				return open(false)
			}
			var out, errOut bytes.Buffer
			code, err = importConfiguredCmd(append(tt.args, "--source", "claude-code"), countedOpen, cfg, strings.NewReader(tt.input), &out, &errOut, tt.isTTY)
			if code != tt.wantCode {
				t.Errorf("exit code = %d, want %d", code, tt.wantCode)
			}
			if tt.wantError == "" {
				if err != nil {
					t.Errorf("error = %v, want nil", err)
				}
			} else if err == nil || err.Error() != tt.wantError {
				t.Errorf("error = %v, want %q", err, tt.wantError)
			}
			if got := out.String(); got != tt.wantOut {
				t.Errorf("stdout = %q, want %q", got, tt.wantOut)
			}
			if got := errOut.String(); got != tt.wantErrOut {
				t.Errorf("stderr = %q, want %q", got, tt.wantErrOut)
			}
			wantOpenCalls := 0
			if tt.wantOpen {
				wantOpenCalls = 1
			}
			if openCalls != wantOpenCalls {
				t.Errorf("openDB calls = %d, want %d", openCalls, wantOpenCalls)
			}

			db, err := open(false)
			if err != nil {
				t.Fatalf("reopen DB: %v", err)
			}
			defer func() {
				if err := db.Close(); err != nil {
					t.Errorf("Close DB: %v", err)
				}
			}()
			oldSession, err := db.GetSession(importedInputID(t, db, core.SourceClaudeCode, projectsDir), core.SourceClaudeCode, "old")
			if err != nil {
				t.Fatalf("GetSession(old): %v", err)
			}
			wantOldPresent := !tt.wantFull
			if (oldSession != nil) != wantOldPresent {
				t.Errorf("old session = %v, want present = %t", oldSession, wantOldPresent)
			}
			oldMessages, err := db.GetMessages(importedInputID(t, db, core.SourceClaudeCode, projectsDir), core.SourceClaudeCode, "old")
			if err != nil {
				t.Fatalf("GetMessages(old): %v", err)
			}
			wantOld := 1
			if tt.wantFull {
				wantOld = 0
			}
			if len(oldMessages) != wantOld {
				t.Errorf("old messages = %v, want %d", oldMessages, wantOld)
			}
			keptMessages, err := db.GetMessages(importedInputID(t, db, core.SourceClaudeCode, projectsDir), core.SourceClaudeCode, "kept")
			if err != nil {
				t.Fatalf("GetMessages(kept): %v", err)
			}
			if len(keptMessages) != 1 || keptMessages[0].Content != "kept content" {
				t.Errorf("kept messages = %v, want one with original content", keptMessages)
			}
		})
	}
}

// Pins the summary line scripts parse, including the unparsed-lines counter.
func TestImportConfiguredCmd_OutputIncludesUnparsedLines(t *testing.T) {
	db, err := core.OpenDB(":memory:")
	if err != nil {
		t.Fatalf("OpenDB: %v", err)
	}
	defer db.Close()

	dir := t.TempDir()
	projDir := filepath.Join(dir, "-Users-test-proj")
	if err := os.MkdirAll(projDir, 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	jsonl := `{"type":"user","uuid":"u1","sessionId":"s1","timestamp":"2026-03-28T14:00:00Z","cwd":"","gitBranch":"main","version":"2.1.86","isSidechain":false,"message":{"role":"user","content":"hi"}}
{broken json
`
	if err := os.WriteFile(filepath.Join(projDir, "s1.jsonl"), []byte(jsonl), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	var out, errOut bytes.Buffer
	code, err := importConfiguredCmd([]string{"--source", "claude-code"}, staticImportDB(db), config{DB: filepath.Join(t.TempDir(), "test.db"), Inputs: []core.Input{{Source: core.SourceClaudeCode, Root: dir}}}, strings.NewReader(""), &out, &errOut, false)
	if err != nil {
		t.Fatalf("importConfiguredCmd: %v", err)
	}
	if code != 0 {
		t.Fatalf("exit code = %d, want 0 (stderr: %q)", code, errOut.String())
	}
	want := "Imported 1 files (1 scanned, 0 skipped, 0 failed, 1 unparsed lines)\n"
	if out.String() != want {
		t.Errorf("stdout = %q, want %q", out.String(), want)
	}
	gotErr := errOut.String()
	errLines := strings.Split(gotErr, "\n")
	if len(errLines) != 2 || errLines[1] != "" {
		t.Fatalf("stderr = %q, want exactly one newline-terminated diagnostic line", gotErr)
	}
	wantErrPrefix := "  error: " + canonicalTestPath(t, filepath.Join(projDir, "s1.jsonl")) + ":2: "
	if !strings.HasPrefix(errLines[0], wantErrPrefix) {
		t.Errorf("stderr diagnostic = %q, want prefix %q", errLines[0], wantErrPrefix)
	} else if detail := strings.TrimPrefix(errLines[0], wantErrPrefix); detail == "" {
		t.Errorf("stderr diagnostic = %q, want non-empty detail after prefix %q", errLines[0], wantErrPrefix)
	}
}

func TestImportConfiguredCmd_ErrorStderrWriteFailure(t *testing.T) {
	db, err := core.OpenDB(":memory:")
	if err != nil {
		t.Fatalf("OpenDB: %v", err)
	}
	defer db.Close()

	dir := t.TempDir()
	projectsPath := filepath.Join(dir, "projects")
	if err := os.WriteFile(projectsPath, []byte("not a directory"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	var out bytes.Buffer
	code, err := importConfiguredCmd([]string{"--source", "claude-code"}, staticImportDB(db), config{DB: filepath.Join(t.TempDir(), "test.db"), Inputs: []core.Input{{Source: core.SourceClaudeCode, Root: projectsPath}}}, strings.NewReader(""), &out, failWriter{}, false)
	if code != 1 {
		t.Errorf("exit code = %d, want 1", code)
	}
	if !errors.Is(err, errFailWriter) {
		t.Errorf("error = %v, want %v", err, errFailWriter)
	}
	if got, want := out.String(), "Imported 0 files (0 scanned, 0 skipped, 0 failed, 0 unparsed lines)\n"; got != want {
		t.Errorf("stdout = %q, want %q", got, want)
	}
}

func TestImportConfiguredCmd_UnparsedStderrWriteFailure(t *testing.T) {
	db, err := core.OpenDB(":memory:")
	if err != nil {
		t.Fatalf("OpenDB: %v", err)
	}
	defer db.Close()

	dir := t.TempDir()
	projDir := filepath.Join(dir, "project")
	if err := os.MkdirAll(projDir, 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	if err := os.WriteFile(filepath.Join(projDir, "session.jsonl"), []byte("{broken json\n"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	var out bytes.Buffer
	code, err := importConfiguredCmd([]string{"--source", "claude-code"}, staticImportDB(db), config{DB: filepath.Join(t.TempDir(), "test.db"), Inputs: []core.Input{{Source: core.SourceClaudeCode, Root: dir}}}, strings.NewReader(""), &out, failWriter{}, false)
	if code != 1 {
		t.Errorf("exit code = %d, want 1", code)
	}
	if !errors.Is(err, errFailWriter) {
		t.Errorf("error = %v, want %v", err, errFailWriter)
	}
	if got, want := out.String(), "Imported 1 files (1 scanned, 0 skipped, 0 failed, 1 unparsed lines)\n"; got != want {
		t.Errorf("stdout = %q, want %q", got, want)
	}
}

func TestImportConfiguredCmd_CursorAgentRootWiring(t *testing.T) {
	db, err := core.OpenDB(":memory:")
	if err != nil {
		t.Fatalf("OpenDB: %v", err)
	}
	defer db.Close()

	dir := t.TempDir()
	cursorRoot := filepath.Join(dir, "cursor")
	path := filepath.Join(cursorRoot, "project", "agent-transcripts", "session", "session.jsonl")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(`{"role":"user","message":{"content":[{"type":"text","text":"hello"}]}}`+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	var out, errOut bytes.Buffer
	code, err := importConfiguredCmd([]string{"--source", "cursor-agent"}, staticImportDB(db), config{DB: filepath.Join(t.TempDir(), "test.db"), Inputs: []core.Input{{Source: core.SourceCursorAgent, Root: cursorRoot}}}, strings.NewReader(""), &out, &errOut, false)
	if err != nil || code != 0 {
		t.Fatalf("importConfiguredCmd = %d, %v (stderr: %q)", code, err, errOut.String())
	}
	if got, want := out.String(), "Imported 1 files (1 scanned, 0 skipped, 0 failed, 0 unparsed lines)\n"; got != want {
		t.Errorf("stdout = %q, want %q", got, want)
	}
}

// Incomplete Claude snapshots preserve their input; errors remain non-fatal
// to the command, appear on stderr, and produce exit code 1.
func TestImportConfiguredCmd_ScanErrorExitsNonZero(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("permission checks do not apply to root")
	}
	db, err := core.OpenDB(":memory:")
	if err != nil {
		t.Fatalf("OpenDB: %v", err)
	}
	defer db.Close()

	dir := t.TempDir()
	projDir := filepath.Join(dir, "-Users-test-proj")
	if err := os.MkdirAll(projDir, 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	jsonl := `{"type":"user","uuid":"u1","sessionId":"s1","timestamp":"2026-03-28T14:00:00Z","cwd":"","gitBranch":"main","version":"2.1.86","isSidechain":false,"message":{"role":"user","content":"hi"}}
`
	if err := os.WriteFile(filepath.Join(projDir, "s1.jsonl"), []byte(jsonl), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	badDir := filepath.Join(dir, "-Users-test-bad")
	if err := os.MkdirAll(badDir, 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	if err := os.Chmod(badDir, 0o000); err != nil {
		t.Fatalf("Chmod: %v", err)
	}
	t.Cleanup(func() { os.Chmod(badDir, 0o755) })

	var out, errOut bytes.Buffer
	code, err := importConfiguredCmd([]string{"--source", "claude-code"}, staticImportDB(db), config{DB: filepath.Join(t.TempDir(), "test.db"), Inputs: []core.Input{{Source: core.SourceClaudeCode, Root: dir}}}, strings.NewReader(""), &out, &errOut, false)
	if err != nil {
		t.Fatalf("importConfiguredCmd: %v", err)
	}
	if code != 1 {
		t.Fatalf("exit code = %d, want 1 (stderr: %q)", code, errOut.String())
	}
	want := "Imported 0 files (1 scanned, 0 skipped, 1 failed, 0 unparsed lines)\n"
	if out.String() != want {
		t.Errorf("stdout = %q, want %q", out.String(), want)
	}
	if !strings.Contains(errOut.String(), "error: scan "+canonicalTestPath(t, badDir)) {
		t.Errorf("stderr should report the scan error: %q", errOut.String())
	}
}

func TestImportConfiguredCmd_FullRootFileAndMissingRoot(t *testing.T) {
	fixtures := []struct {
		source    core.Source
		fixture   string
		logPath   string
		sessionID string
	}{
		{core.SourceCodex, "v0.14.0/codex/input-b/root.jsonl", "root.jsonl", "root"},
		{core.SourceCursorAgent, "cursor-agent/cursor-agent.jsonl", "project/agent-transcripts/session-sample/session-sample.jsonl", cursorFixtureSessionID},
	}
	for _, fixture := range fixtures {
		t.Run(string(fixture.source), func(t *testing.T) {
			dir := canonicalTestPath(t, t.TempDir())
			root := filepath.Join(dir, "logs")
			path := filepath.Join(root, fixture.logPath)
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				t.Fatal(err)
			}
			data, err := os.ReadFile(filepath.Join("..", "..", "internal", "ingest", "testdata", fixture.fixture))
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, data, 0o644); err != nil {
				t.Fatal(err)
			}
			dbPath := filepath.Join(dir, "somniloq.db")
			open := func(bool) (*core.DB, error) { return core.OpenDB(dbPath) }
			cfg := config{DB: dbPath, Inputs: []core.Input{{Source: fixture.source, Root: root}}}
			var out, errOut bytes.Buffer
			runImport := func(args ...string) int {
				t.Helper()
				out.Reset()
				errOut.Reset()
				code, err := importConfiguredCmd(args, open, cfg, strings.NewReader(""), &out, &errOut, false)
				if err != nil {
					t.Fatalf("import %v: %v (stderr: %q)", args, err, errOut.String())
				}
				return code
			}
			readHistory := func() (*core.SessionRow, []core.MessageRow, *core.ImportState) {
				t.Helper()
				db, err := open(false)
				if err != nil {
					t.Fatal(err)
				}
				defer db.Close()
				id := importedInputID(t, db, fixture.source, root)
				session, err := db.GetSession(id, fixture.source, fixture.sessionID)
				if err != nil {
					t.Fatal(err)
				}
				messages, err := db.GetMessages(id, fixture.source, fixture.sessionID)
				if err != nil {
					t.Fatal(err)
				}
				state, err := db.GetImportState(id, path)
				if err != nil {
					t.Fatal(err)
				}
				return session, messages, state
			}

			if code := runImport(); code != 0 {
				t.Fatalf("seed import exit = %d, stdout = %q, stderr = %q", code, out.String(), errOut.String())
			}
			wantSession, wantMessages, wantState := readHistory()
			if wantSession == nil || len(wantMessages) == 0 || wantState == nil {
				t.Fatalf("seed history = %v, %v, %v", wantSession, wantMessages, wantState)
			}

			if err := os.Rename(root, filepath.Join(dir, "original")); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(root, nil, 0o644); err != nil {
				t.Fatal(err)
			}
			if code := runImport("--full", "--yes"); code != 1 || !strings.Contains(errOut.String(), "error: scan "+root+":") {
				t.Errorf("file root exit = %d, stdout = %q, stderr = %q; want exit 1 and root scan error", code, out.String(), errOut.String())
			}
			session, messages, state := readHistory()
			if !reflect.DeepEqual(session, wantSession) || !reflect.DeepEqual(messages, wantMessages) || !reflect.DeepEqual(state, wantState) {
				t.Fatalf("history after scan error = %+v, %+v, %+v; want %+v, %+v, %+v", session, messages, state, wantSession, wantMessages, wantState)
			}

			if err := os.Remove(root); err != nil {
				t.Fatal(err)
			}
			if code := runImport("--full", "--yes"); code != 0 || errOut.Len() != 0 {
				t.Errorf("missing root exit = %d, stdout = %q, stderr = %q; want exit 0 and no diagnostic", code, out.String(), errOut.String())
			}
			session, messages, state = readHistory()
			if session != nil || len(messages) != 0 || state != nil {
				t.Errorf("history after missing root = %+v, %+v, %+v; want empty", session, messages, state)
			}
		})
	}
}

func TestImportConfiguredCmd_RejectsUnexpectedArgumentsBeforeSideEffects(t *testing.T) {
	tests := []struct {
		name string
		args []string
	}{
		{"positional", []string{"unexpected"}},
		{"full yes before positional and source", []string{"--full", "--yes", "unexpected", "--source", "codex"}},
		{"source before positional", []string{"--source", "codex", "unexpected"}},
		{"after separator", []string{"--", "unexpected"}},
		{"before full confirmation", []string{"--full", "unexpected"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			open := func(bool) (*core.DB, error) {
				t.Fatal("DB must not be opened for unexpected arguments")
				return nil, nil
			}
			in := strings.NewReader("y\n")
			var out, errOut bytes.Buffer
			code, err := importConfiguredCmd(tt.args, open, config{}, in, &out, &errOut, true)
			if code != 2 || err != nil {
				t.Fatalf("importConfiguredCmd = (%d, %v), want (1, nil)", code, err)
			}
			if out.Len() != 0 {
				t.Errorf("stdout = %q, want empty", out.String())
			}
			if !strings.Contains(errOut.String(), "unexpected arguments") || !strings.Contains(errOut.String(), "usage: somniloq import") {
				t.Errorf("stderr = %q, want argument diagnostic and usage", errOut.String())
			}
			if in.Len() != len("y\n") || strings.Contains(errOut.String(), "Continue?") {
				t.Errorf("confirmation occurred: unread input = %d, stderr = %q", in.Len(), errOut.String())
			}
		})
	}
}

func TestImportConfiguredCmdRejectsInvalidSelectorsBeforeOpeningDB(t *testing.T) {
	for _, args := range [][]string{{"--source", "unknown"}, {"--input", ""}, {"--db", "unused"}} {
		opened := false
		open := func(bool) (*core.DB, error) { opened = true; return nil, errors.New("unexpected DB open") }
		code, _ := importConfiguredCmd(args, open, config{}, strings.NewReader(""), &bytes.Buffer{}, &bytes.Buffer{}, false)
		if code != 2 || opened {
			t.Fatalf("args %v: code %d opened %t", args, code, opened)
		}
	}
}
