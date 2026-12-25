package main

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/ryotapoi/somniloq/internal/core"
)

func TestImportUpgradesSavedHistoryForAllSources(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "history.db")
	root := filepath.Join(dir, "logs")
	cfg := filepath.Join(dir, "test.toml")
	if err := os.Mkdir(root, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cfg, []byte("db = 'history.db'\n[[inputs]]\nsource = 'codex'\nroot = 'logs'\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	schema, err := os.ReadFile("../../internal/core/testdata/revision1.sql")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { raw.Close() })
	if _, err := raw.Exec(string(schema)); err != nil {
		t.Fatal(err)
	}
	root = canonicalTestPath(t, root)
	key := core.InputKey(core.SourceCodex, root)
	if _, err := raw.Exec(`INSERT INTO inputs(id,input_key,source,root) VALUES(1,?,'codex',?)`, key, root); err != nil {
		t.Fatal(err)
	}

	clID := "claude<" + string(rune(0x2028))
	body := "  saved <tag>\nraw\t "
	digest := strings.Repeat("a", 64)
	sources := []struct {
		source core.Source
		id     string
		side   any
	}{
		{core.SourceClaudeCode, clID, int64(1)},
		{core.SourceCodex, "shared", int64(1)},
		{core.SourceCursorAgent, "cursor", nil},
	}
	if _, err := raw.Exec(`
		INSERT INTO sessions(input_id,source,session_id,identity,imported_at) VALUES(1,'codex','shared','["shared"]','2026-10-01T00:00:00Z');
		INSERT INTO messages(input_id,source,session_id,identity,uuid,role,content,timestamp,number)
			VALUES(1,'codex','shared','["shared"]','normal','user','normal original','2026-10-01T00:00:00Z',1);
		INSERT INTO legacy_sessions(snapshot_sha256,source,session_id,imported_at) VALUES('digest','codex','empty','2026-10-01T00:00:00Z')`); err != nil {
		t.Fatal(err)
	}
	for _, tc := range sources {
		if _, err := raw.Exec(`INSERT INTO legacy_sessions(snapshot_sha256,source,session_id,repo_path,custom_title,imported_at)
			VALUES (?,?,?,'/repo/Old','saved title','2026-10-01T00:00:00Z')`, digest, tc.source, tc.id); err != nil {
			t.Fatal(err)
		}
		if _, err := raw.Exec(`INSERT INTO legacy_messages(snapshot_sha256,uuid,source,session_id,role,content,number,is_sidechain)
			VALUES (?,?,?,?,'assistant',?,7,?)`, digest, tc.id, tc.source, tc.id, body, tc.side); err != nil {
			t.Fatal(err)
		}
	}
	oldREF := "slq1:legacy:" + digest + ":codex:c2hhcmVk"
	normalREF := core.IdentityREF(key, core.SourceCodex, fixtureIdentity("shared"))
	run := func(want int, diagnostic string, args ...string) string {
		t.Helper()
		var out, diag bytes.Buffer
		code, err := runCommand(append([]string{"--config", cfg}, args...), strings.NewReader(""), &out, &diag, false)
		if code != want || (want == 0 && (err != nil || diag.Len() != 0)) ||
			(want != 0 && (err == nil || !strings.Contains(err.Error(), diagnostic) || out.Len() != 0)) {
			t.Fatalf("%v: exit=%d error=%v stdout=%q stderr=%q", args, code, err, out.String(), diag.String())
		}
		return out.String()
	}
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"search"}, {"show", normalREF}, {"import", "--full", "--yes"}} {
		run(2, "somniloq import with the same --config value", args...)
	}
	got, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(got, before) {
		t.Fatalf("rejected commands changed old DB: %v", err)
	}
	if _, err := os.Stat(path + ".pre-v0.15.0"); !os.IsNotExist(err) {
		t.Fatalf("rejected commands left backup: %v", err)
	}

	run(0, "", "import", "--source", "codex")
	var revision, oldTables int
	if err := raw.QueryRow("PRAGMA user_version").Scan(&revision); err != nil || revision != 2 {
		t.Fatalf("revision=%d: %v", revision, err)
	}
	if err := raw.QueryRow(`SELECT count(*) FROM sqlite_schema WHERE name IN ('legacy_sessions','legacy_messages','migration_origin')`).Scan(&oldTables); err != nil || oldTables != 0 {
		t.Fatalf("old tables=%d: %v", oldTables, err)
	}
	var backupRows int
	backup, err := sql.Open("sqlite", path+".pre-v0.15.0")
	if err != nil {
		t.Fatal(err)
	}
	defer backup.Close()
	if err := backup.QueryRow(`SELECT count(*) FROM legacy_messages WHERE content=?`, body).Scan(&backupRows); err != nil || backupRows != 3 {
		t.Fatalf("backup rows=%d: %v", backupRows, err)
	}

	list := func() []core.SearchGroup {
		t.Helper()
		var result struct{ Items []core.SearchGroup }
		if err := json.Unmarshal([]byte(run(0, "", "search", "--format", "json")), &result); err != nil {
			t.Fatal(err)
		}
		return result.Items
	}
	seen := make(map[core.Source]core.SearchGroup)
	initial := list()
	if len(initial) != 4 {
		t.Fatalf("expected converted conversations and one current conversation: %+v", initial)
	}
	for _, item := range initial {
		if item.REF == normalREF {
			if item.Input == nil || *item.Input != root {
				t.Fatalf("current input: %+v", item)
			}
			continue
		}
		if item.Input != nil || item.MemberCount != 1 || item.REF != item.Members[0] ||
			item.Project == nil || *item.Project != "/repo/Old" || item.Title == nil || *item.Title != "saved title" {
			t.Fatalf("converted search item: %+v", item)
		}
		seen[item.Source] = item
	}
	bodies := map[core.Source]string{}
	for _, tc := range sources {
		ref := seen[tc.source].REF
		if ref == "" {
			t.Fatalf("missing converted %s conversation", tc.source)
		}
		bodies[tc.source] = run(0, "", "show", ref, "--format", "json")
		items := decodeShowItems(t, []byte(bodies[tc.source]))
		if len(items) != 1 {
			t.Fatal(items)
		}
		item := items[0].(map[string]any)
		if len(item) != 8 || item["ref"] != ref || item["messageNumber"] != float64(7) ||
			item["role"] != "assistant" || item["text"] != body || item["parentRef"] != nil ||
			item["timestamp"] != nil || !reflect.DeepEqual(item["blocks"], []any{body}) {
			t.Fatal(item)
		}
		if tsv := run(0, "", "show", ref); strings.Split(tsv, "\n")[1] != "ref\tmessageNumber\trole\ttimestamp\ttext\tblocks\tparentRef\trootRef" {
			t.Fatal(tsv)
		}
		matches := run(0, "", "search", "--session", ref, "--format", "json", "saved")
		var detail struct{ Items []core.SearchOccurrence }
		if err := json.Unmarshal([]byte(matches), &detail); err != nil || len(detail.Items) != 1 ||
			detail.Items[0].REF != ref || detail.Items[0].MessageNumber != 7 || detail.Items[0].MatchText != "saved" {
			t.Fatalf("search detail: %s (%v)", matches, err)
		}
		var side any
		if err := raw.QueryRow(`SELECT is_sidechain FROM messages WHERE uuid=?`, tc.id).Scan(&side); err != nil || side != tc.side {
			t.Fatalf("sidechain=%v: %v", side, err)
		}
	}
	run(2, "invalid REF", "show", oldREF)
	run(2, "invalid REF", "search", "--session", oldREF, "saved")
	run(0, "", "import")
	if after := list(); !reflect.DeepEqual(initial, after) {
		t.Fatalf("second differential import changed saved conversations: %+v", after)
	}
	run(0, "", "import", "--full", "--yes", "--input", root)
	if after := list(); len(after) != 3 {
		t.Fatalf("full import must rebuild configured input and retain all converted conversations: %+v", after)
	}
	for s, item := range seen {
		if after := run(0, "", "show", item.REF, "--format", "json"); after != bodies[s] {
			t.Fatalf("full import changed %s saved history: %s", s, after)
		}
	}
}
