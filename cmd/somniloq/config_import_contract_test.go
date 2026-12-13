package main

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ryotapoi/somniloq/internal/core"
)

func TestConfiguredImportKeepsRawValuesInStorageAndJSON(t *testing.T) {
	t.Setenv("TZ", "UTC")
	dir := canonicalTestPath(t, t.TempDir())
	logDir := filepath.Join(dir, "logs", "project")
	if err := os.MkdirAll(logDir, 0o700); err != nil {
		t.Fatal(err)
	}
	rawRepo := filepath.Join(dir, "old-repo")
	const rawTimestamp = "2026-03-28T10:15:00.123+09:00"
	const text = "read <input> & write >output"
	line := fmt.Sprintf(`{"type":"user","uuid":"original","sessionId":"owner","cwd":%q,"timestamp":%q,"message":{"role":"user","content":%q}}`+"\n",
		rawRepo, rawTimestamp, text)
	if err := os.WriteFile(filepath.Join(logDir, "owner.jsonl"), []byte(line), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg := writeConfigFixture(t, dir, fmt.Sprintf(`db = 'history.db'
dayBoundary = '04:00'
[[inputs]]
source = 'claude-code'
root = 'logs'
[projectAliases]
new-repo = [%q]
`, rawRepo))
	home := t.TempDir()
	run := func(args ...string) string {
		t.Helper()
		code, stdout, stderr := runSomniloqMain(t, home, append([]string{"--config", cfg}, args...)...)
		if code != 0 || stderr != "" {
			t.Fatalf("%v: exit %d, stdout %q, stderr %q", args, code, stdout, stderr)
		}
		return stdout
	}
	run("import")

	db, err := sql.Open("sqlite", filepath.Join(dir, "history.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	var repo, started, ended, timestamp string
	err = db.QueryRow(`SELECT s.repo_path, s.started_at, s.ended_at, m.timestamp
		FROM sessions AS s JOIN messages AS m USING (input_id, source, identity)
		WHERE s.session_id = 'owner' AND m.uuid = 'original'`).Scan(&repo, &started, &ended, &timestamp)
	if err != nil {
		t.Fatal(err)
	}
	if repo != rawRepo || started != rawTimestamp || ended != rawTimestamp || timestamp != rawTimestamp {
		t.Fatalf("stored repo and timestamps = %q %q %q %q; want original repo %q and timestamp %q despite configured alias and day boundary",
			repo, started, ended, timestamp, rawRepo, rawTimestamp)
	}
	ref := core.RootREF(core.InputKey(core.SourceClaudeCode, filepath.Join(dir, "logs")), core.SourceClaudeCode, "owner")
	got := run("show", ref, "--format", "json", "--since", "2026-03-27", "--until", "2026-03-27")
	if !strings.Contains(got, `"text": "`+text+`"`) {
		t.Fatalf("show JSON must preserve literal <, >, and & in the original text: %s", got)
	}
}
