package core

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/ryotapoi/somniloq/internal/ingest"
	"github.com/ryotapoi/somniloq/internal/ingest/claudecode"
	"github.com/ryotapoi/somniloq/internal/ingest/cursoragent"
)

type failingFileAdapter struct {
	failPath string
	failErr  error
}

func (a *failingFileAdapter) ScanFiles(string) ([]string, []error) {
	return nil, nil
}

func (a *failingFileAdapter) ProcessFile(_ cursoragent.NewImportTransaction, path string, _ int64) (ingest.ProcessResult, error) {
	if path == a.failPath {
		return ingest.ProcessResult{}, a.failErr
	}
	return ingest.ProcessResult{}, nil
}

func TestImportWithAdapter_FileFailuresContinue(t *testing.T) {
	db := testDB(t)
	dir := testTempDir(t)
	missingPath := filepath.Join(dir, "missing.jsonl")
	failPath := filepath.Join(dir, "fail.jsonl")
	successPath := filepath.Join(dir, "success.jsonl")
	for _, path := range []string{failPath, successPath} {
		must(t, os.WriteFile(path, nil, 0o644))
	}
	processErr := errors.New("process failure")
	adapter := &failingFileAdapter{failPath: failPath, failErr: processErr}

	result := &ImportResult{}
	importChangedCursorFiles(importWriter{db: db, importedAt: "2026-03-28T15:00:00Z"}, testInput(t, db, SourceClaudeCode), adapter, []string{missingPath, failPath, successPath}, result)
	if result.FilesFailed != 2 || result.FilesImported != 1 || len(result.Errors) != 2 {
		t.Fatalf("result = %+v, want two failures and one import", result)
	}
	if !strings.Contains(result.Errors[0].Error(), missingPath+": stat:") || !errors.Is(result.Errors[0], os.ErrNotExist) {
		t.Errorf("stat error should retain path and cause: %v", result.Errors[0])
	}
	if !strings.Contains(result.Errors[1].Error(), failPath+":") || !errors.Is(result.Errors[1], processErr) {
		t.Errorf("process error should retain path and cause: %v", result.Errors[1])
	}
}

func TestImportResultAdd_CapsDiagnosticsAcrossBatches(t *testing.T) {
	diagnostics := []error{
		errors.New("first"), errors.New("second"), errors.New("third"),
		errors.New("fourth"), errors.New("fifth"), errors.New("sixth"),
		errors.New("seventh"), errors.New("eighth"),
	}
	want := []error{diagnostics[0], diagnostics[1], diagnostics[2], diagnostics[3], diagnostics[4]}
	var result ImportResult

	result.add(&ImportResult{UnparsedDiagnostics: diagnostics[:2]})
	result.add(&ImportResult{UnparsedDiagnostics: diagnostics[2:6]})
	if !reflect.DeepEqual(result.UnparsedDiagnostics, want) {
		t.Fatalf("diagnostics at cap = %v, want %v", result.UnparsedDiagnostics, want)
	}

	result.add(&ImportResult{UnparsedDiagnostics: diagnostics[6:]})
	if !reflect.DeepEqual(result.UnparsedDiagnostics, want) {
		t.Errorf("diagnostics after cap = %v, want %v", result.UnparsedDiagnostics, want)
	}
}

func TestImport_FileShrink(t *testing.T) {
	db := testDB(t)
	dir := testTempDir(t)

	projDir := filepath.Join(dir, "-test-proj")
	os.MkdirAll(projDir, 0o755)

	jsonl := `{"type":"user","uuid":"u1","sessionId":"s1","timestamp":"2026-03-28T14:00:00Z","cwd":"/nonexistent/not-a-repo","gitBranch":"main","version":"2.1.86","isSidechain":false,"message":{"role":"user","content":"original"}}
{"type":"assistant","uuid":"a1","sessionId":"s1","timestamp":"2026-03-28T14:01:00Z","cwd":"/nonexistent/not-a-repo","gitBranch":"main","version":"2.1.86","isSidechain":false,"message":{"role":"assistant","content":[{"type":"text","text":"reply"}]}}
`
	path := filepath.Join(projDir, "s1.jsonl")
	os.WriteFile(path, []byte(jsonl), 0o644)

	if _, err := testImport(db, ImportOptions{Inputs: []Input{{Source: SourceClaudeCode, Root: dir}}, Source: ImportSource(SourceClaudeCode.CLIName())}); err != nil {
		t.Fatalf("first Import failed: %v", err)
	}

	smallJsonl := `{"type":"user","uuid":"u3","sessionId":"s1","timestamp":"2026-03-28T15:00:00Z","cwd":"/nonexistent/not-a-repo","gitBranch":"main","version":"2.1.86","isSidechain":false,"message":{"role":"user","content":"new"}}
`
	os.WriteFile(path, []byte(smallJsonl), 0o644)

	res, err := testImport(db, ImportOptions{Inputs: []Input{{Source: SourceClaudeCode, Root: dir}}, Source: ImportSource(SourceClaudeCode.CLIName())})
	if err != nil {
		t.Fatalf("Import after shrink failed: %v", err)
	}
	if res.FilesImported != 1 {
		t.Errorf("shrunk file should be re-imported, got imported=%d", res.FilesImported)
	}

	var count int
	if err := db.db.QueryRow("SELECT COUNT(*) FROM messages").Scan(&count); err != nil {
		t.Fatalf("COUNT failed: %v", err)
	}
	if count != 1 {
		t.Errorf("expected 1 message (canonical snapshot replaced), got %d", count)
	}

	state, err := db.GetImportState(testOnlyInput(t, db), path)
	if err != nil {
		t.Fatalf("GetImportState: %v", err)
	}
	if state == nil {
		t.Fatal("import_state missing after shrink import")
	}
	if state.FileSize != int64(len(smallJsonl)) || state.LastOffset != int64(len(smallJsonl)) {
		t.Errorf("import_state = {FileSize:%d LastOffset:%d}, want both %d", state.FileSize, state.LastOffset, len(smallJsonl))
	}
}

func TestImport_InvalidSourceDoesNotDelete(t *testing.T) {
	db := testDB(t)
	must(t, db.UpsertSession(testInput(t, db, SourceClaudeCode), SessionMeta{Source: SourceClaudeCode, SessionID: "kept"}, "2026-03-28T15:00:00Z"))
	must(t, db.InsertMessage(testInput(t, db, SourceClaudeCode), NormalizedMessage{
		Source:    SourceClaudeCode,
		UUID:      "kept-message",
		SessionID: "kept",
		Role:      "user",
		Content:   "keep me",
		Timestamp: "2026-03-28T15:00:00Z",
	}))

	if _, err := testImport(db, ImportOptions{Full: true, Source: ImportSource("bad")}); err == nil {
		t.Fatal("Import should reject an unknown source")
	}

	var count int
	if err := db.db.QueryRow("SELECT COUNT(*) FROM messages WHERE uuid='kept-message'").Scan(&count); err != nil {
		t.Fatalf("COUNT failed: %v", err)
	}
	if count != 1 {
		t.Errorf("message count after failed import: got %d, want 1", count)
	}
}

func TestScanJSONLFiles_NonexistentDir(t *testing.T) {
	files, errs := claudecode.NewAdapter(ResolveRepoPath).ScanFiles("/nonexistent/path")
	if len(errs) != 0 {
		t.Fatalf("ScanJSONLFiles should not error on missing dir: %v", errs)
	}
	if len(files) != 0 {
		t.Errorf("expected 0 files, got %d", len(files))
	}
}

func TestImport_IncompleteClaudeInputAllowsOtherInputs(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("permission checks do not apply to root")
	}
	db := testDB(t)
	projectsDir := testTempDir(t)
	projA := filepath.Join(projectsDir, "-Users-test-projA")
	os.MkdirAll(projA, 0o755)
	jsonl := `{"type":"user","uuid":"u1","parentUuid":null,"sessionId":"s1","timestamp":"2026-03-28T14:00:00Z","cwd":"/nonexistent/not-a-repo","gitBranch":"main","version":"2.1.86","isSidechain":false,"message":{"role":"user","content":"hello"}}
`
	os.WriteFile(filepath.Join(projA, "s1.jsonl"), []byte(jsonl), 0o644)
	projBad := filepath.Join(projectsDir, "-Users-test-projBad")
	os.MkdirAll(projBad, 0o755)
	if err := os.Chmod(projBad, 0o000); err != nil {
		t.Fatalf("Chmod failed: %v", err)
	}
	t.Cleanup(func() { os.Chmod(projBad, 0o755) })

	otherRoot := testTempDir(t)
	must(t, os.MkdirAll(filepath.Join(otherRoot, "project"), 0755))
	must(t, os.WriteFile(filepath.Join(otherRoot, "project", "s1.jsonl"), []byte(jsonl), 0644))
	result, err := testImport(db, ImportOptions{Inputs: []Input{{Source: SourceClaudeCode, Root: projectsDir}, {Source: SourceClaudeCode, Root: otherRoot}, {Source: SourceCodex, Root: filepath.Join(projectsDir, "no-codex-sessions")}}, Source: ImportSourceAll})
	if err != nil {
		t.Fatalf("Import failed: %v", err)
	}
	if result.FilesImported != 1 {
		t.Errorf("FilesImported: got %d, want 1", result.FilesImported)
	}
	if len(result.Errors) != 1 {
		t.Fatalf("got %d errors, want 1: %v", len(result.Errors), result.Errors)
	}
	if !strings.Contains(result.Errors[0].Error(), projBad) {
		t.Errorf("error should name the unreadable dir: %v", result.Errors[0])
	}
}

func TestImport_MetaBeforeBody_AcrossInvocations(t *testing.T) {
	db := testDB(t)
	dir := testTempDir(t)

	projDir := filepath.Join(dir, "-test-proj")
	os.MkdirAll(projDir, 0o755)

	metaOnly := `{"type":"custom-title","customTitle":"early title","sessionId":"s1"}
{"type":"agent-name","agentName":"early-agent","sessionId":"s1"}
`
	path := filepath.Join(projDir, "s1.jsonl")
	os.WriteFile(path, []byte(metaOnly), 0o644)

	if _, err := testImport(db, ImportOptions{Inputs: []Input{{Source: SourceClaudeCode, Root: dir}}, Source: ImportSource(SourceClaudeCode.CLIName())}); err != nil {
		t.Fatalf("first Import failed: %v", err)
	}

	state, err := db.GetImportState(testOnlyInput(t, db), path)
	if err != nil {
		t.Fatalf("GetImportState failed: %v", err)
	}
	if state != nil {
		t.Fatalf("import_state should be nil after meta-only Import, got %+v", state)
	}

	appended := metaOnly + `{"type":"user","uuid":"u1","sessionId":"s1","timestamp":"2026-03-28T14:00:00Z","cwd":"/nonexistent/not-a-repo","gitBranch":"main","version":"2.1.86","isSidechain":false,"message":{"role":"user","content":"hello"}}
`
	os.WriteFile(path, []byte(appended), 0o644)

	if _, err := testImport(db, ImportOptions{Inputs: []Input{{Source: SourceClaudeCode, Root: dir}}, Source: ImportSource(SourceClaudeCode.CLIName())}); err != nil {
		t.Fatalf("second Import failed: %v", err)
	}

	var title, name string
	if err := db.db.QueryRow("SELECT COALESCE(custom_title, ''), COALESCE(agent_name, '') FROM sessions WHERE session_id='s1'").Scan(&title, &name); err != nil {
		t.Fatalf("SELECT failed: %v", err)
	}
	if title != "early title" {
		t.Errorf("custom_title: got %q, want %q", title, "early title")
	}
	if name != "early-agent" {
		t.Errorf("agent_name: got %q, want %q", name, "early-agent")
	}
}

func TestImport_LinkedWorktreeProjects(t *testing.T) {
	repo, worktree := linkedWorktree(t)
	sub := filepath.Join(repo, "sub")
	if err := os.Mkdir(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	db := testDB(t)
	claudeRoot, codexRoot := testTempDir(t), testTempDir(t)
	project := filepath.Join(claudeRoot, "project")
	if err := os.Mkdir(project, 0o755); err != nil {
		t.Fatal(err)
	}
	other := testTempDir(t)
	for i, cwd := range []string{sub, worktree, other} {
		claude := fmt.Sprintf(`{"type":"user","uuid":"u%d","sessionId":"claude-%d","timestamp":"2026-05-01T00:00:00Z","cwd":%q,"message":{"role":"user","content":"hello"}}`+"\n", i, i, cwd)
		codex := fmt.Sprintf(`{"timestamp":"2026-05-01T00:00:00Z","type":"session_meta","payload":{"id":"codex-%d","cwd":%q}}
{"timestamp":"2026-05-01T00:00:01Z","type":"response_item","payload":{"type":"message","role":"user","content":[{"type":"input_text","text":"hello"}]}}
`, i, cwd)
		for path, body := range map[string]string{
			filepath.Join(project, fmt.Sprintf("claude-%d.jsonl", i)):    claude,
			filepath.Join(codexRoot, fmt.Sprintf("rollout-%d.jsonl", i)): codex,
		} {
			if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	opts := ImportOptions{Inputs: []Input{{Source: SourceClaudeCode, Root: claudeRoot}, {Source: SourceCodex, Root: codexRoot}}, Source: ImportSourceAll}
	result, err := testImport(db, opts)
	if err != nil {
		t.Fatal(err)
	}
	if result.FilesImported != 6 || len(result.Errors) != 0 || result.UnparsedLines != 0 {
		t.Fatalf("Import: %+v", result)
	}
	stored, err := db.ListSessions()
	if err != nil || len(stored) != 6 {
		t.Fatalf("stored sessions: %+v, %v", stored, err)
	}
	for _, session := range stored {
		want := repo
		if session.SessionID == "claude-2" || session.SessionID == "codex-2" {
			want = other
		}
		if session.RepoPath != want {
			t.Errorf("%s repo_path = %q, want %q", session.SessionID, session.RepoPath, want)
		}
	}
	const oldRepo = "/old/repo"
	if _, err := db.db.Exec("UPDATE sessions SET repo_path=? WHERE session_id IN ('claude-1', 'codex-1')", oldRepo); err != nil {
		t.Fatal(err)
	}
	result, err = testImport(db, opts)
	if err != nil || result.FilesSkipped != 6 {
		t.Fatalf("unchanged import: %+v, %v", result, err)
	}
	projects, err := db.ListProjects(SessionFilter{})
	if err != nil || !slices.Contains(projects, ProjectRow{RepoPath: oldRepo, SessionCount: 2}) {
		t.Fatalf("old projects: %+v, %v", projects, err)
	}
	opts.Full = true
	result, err = testImport(db, opts)
	if err != nil || result.FilesImported != 6 {
		t.Fatalf("full import: %+v, %v", result, err)
	}
	projects, err = db.ListProjects(SessionFilter{})
	if err != nil {
		t.Fatal(err)
	}
	counts := map[string]int{}
	for _, p := range projects {
		counts[p.RepoPath] = p.SessionCount
	}
	if !reflect.DeepEqual(counts, map[string]int{repo: 4, other: 2}) {
		t.Fatalf("projects = %v", counts)
	}
	stored, err = db.ListSessions()
	if err != nil {
		t.Fatal(err)
	}
	repos := map[string]string{}
	for _, session := range stored {
		repos[session.SessionID] = session.RepoPath
	}
	if !reflect.DeepEqual(repos, map[string]string{"claude-0": repo, "claude-1": repo, "claude-2": other, "codex-0": repo, "codex-1": repo, "codex-2": other}) {
		t.Fatalf("session repositories = %v", repos)
	}
}

func TestImport_ClaudeCodeMissingIDs(t *testing.T) {
	db := testDB(t)
	dir := testTempDir(t)
	projDir := filepath.Join(dir, "-test-proj")
	must(t, os.MkdirAll(projDir, 0o755))
	path := filepath.Join(projDir, "s1.jsonl")
	before := `{"type":"user","uuid":"u1","sessionId":"s1","cwd":"/nonexistent/valid","gitBranch":"main","version":"good","timestamp":"2026-03-28T14:00:00Z","message":{"role":"user","content":"before"}}` + "\n"
	after := `{"type":"assistant","uuid":"a1","sessionId":"s1","cwd":"/nonexistent/valid","gitBranch":"main","version":"good","timestamp":"2026-03-28T14:01:00Z","message":{"role":"assistant","content":"after"}}` + "\n"
	jsonl := before + `{"type":"user","uuid":"bad-user","message":{"role":"user","content":"bad"}}
{"type":"assistant","sessionId":"s1","cwd":"/nonexistent/invalid","gitBranch":"bad","version":"bad","timestamp":"2099-01-01T00:00:00Z","message":{"role":"assistant","content":"bad"}}
{"type":"user","sessionId":"new-session","uuid":"","message":{"role":"user","content":""}}
{"type":"assistant","sessionId":null,"uuid":"bad-assistant","message":{"role":"assistant","content":"bad"}}
` + after
	must(t, os.WriteFile(path, []byte(jsonl), 0o644))
	res, err := testImport(db, ImportOptions{Inputs: []Input{{Source: SourceClaudeCode, Root: dir}}, Source: ImportSource(SourceClaudeCode.CLIName())})
	must(t, err)
	if res.FilesImported != 1 || res.FilesFailed != 0 || len(res.Errors) != 0 || res.UnparsedLines != 4 || len(res.UnparsedDiagnostics) != 4 {
		t.Fatalf("Import result: %+v", res)
	}
	for i, field := range []string{"sessionId", "uuid", "uuid", "sessionId"} {
		got := res.UnparsedDiagnostics[i].Error()
		if !strings.HasPrefix(got, fmt.Sprintf("%s:%d: ", path, i+2)) || !strings.Contains(got, field) {
			t.Errorf("diagnostic %d = %q; want physical line and %s", i, got, field)
		}
	}

	var sessionID, cwd, branch, version, started, ended string
	must(t, db.db.QueryRow("SELECT session_id, cwd, git_branch, version, started_at, ended_at FROM sessions").Scan(&sessionID, &cwd, &branch, &version, &started, &ended))
	if sessionID != "s1" || cwd != "/nonexistent/valid" || branch != "main" || version != "good" || started != "2026-03-28T14:00:00Z" || ended != "2026-03-28T14:01:00Z" {
		t.Fatalf("session was contaminated: %q %q %q %q %q %q", sessionID, cwd, branch, version, started, ended)
	}
	var sessions int
	must(t, db.db.QueryRow("SELECT COUNT(*) FROM sessions").Scan(&sessions))
	if sessions != 1 {
		t.Fatalf("sessions = %d, want 1", sessions)
	}

	assertMessages := func(want []string) {
		t.Helper()
		rows, err := db.db.Query("SELECT uuid, session_id, role, content FROM messages ORDER BY rowid")
		must(t, err)
		defer rows.Close()
		var got []string
		for rows.Next() {
			var uuid, sid, role, content string
			must(t, rows.Scan(&uuid, &sid, &role, &content))
			got = append(got, strings.Join([]string{uuid, sid, role, content}, ":"))
		}
		must(t, rows.Err())
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("messages = %v, want %v", got, want)
		}
	}
	assertMessages([]string{"u1:s1:user:before", "a1:s1:assistant:after"})

	duplicate := strings.Replace(before, `"before"`, `"replacement"`, 1)
	appended := jsonl + duplicate + `{"type":"user","uuid":"u2","sessionId":"s1","timestamp":"2026-03-28T14:02:00Z","message":{"role":"user","content":"appended"}}` + "\n"
	must(t, os.WriteFile(path, []byte(appended), 0o644))
	res, err = testImport(db, ImportOptions{Inputs: []Input{{Source: SourceClaudeCode, Root: dir}}, Source: ImportSource(SourceClaudeCode.CLIName())})
	must(t, err)
	if res.FilesImported != 1 || res.FilesFailed != 0 || len(res.Errors) != 0 || res.UnparsedLines != 0 {
		t.Fatalf("incremental Import result: %+v", res)
	}
	assertMessages([]string{"u1:s1:user:before", "a1:s1:assistant:after", "u2:s1:user:appended"})
}
