package conventions_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestDependencyViolations(t *testing.T) {
	dir := t.TempDir()
	if err := os.CopyFS(dir, os.DirFS("testdata/violations/dependency")); err != nil {
		t.Fatal(err)
	}
	copyRepoFiles(t, dir, ".golangci.yml", "go.mod", "go.sum", "tools/go.mod", "tools/go.sum")

	diagnostics := lintViolations(t, dir, ".golangci.yml", "./...")
	const module = "github.com/ryotapoi/somniloq/"
	want := map[string]string{
		"depguard:cmd/direct/main.go:database/sql":                                     "core owns database access",
		"depguard:cmd/direct/main.go:database/sql/driver":                              "core owns database access",
		"depguard:cmd/direct/main.go:" + module + "internal/ingest":                    "Call a core API to import logs",
		"depguard:cmd/direct/main.go:" + module + "internal/ingest/deep/child":         "Call a core API to import logs",
		"depguard:cmd/direct/main.go:modernc.org/sqlite":                               "core owns database access",
		"depguard:cmd/direct/main.go:modernc.org/sqlite/lib":                           "core owns database access",
		"depguard:internal/ingest/adapter/adapter.go:" + module + "internal/core/deep": "Return records for core to persist",
		"depguard:internal/ingest/adapter/adapter_test.go:" + module + "internal/core": "Return records for core to persist",
		"depguard:internal/ingest/adapter/adapter_test.go:database/sql/driver":         "Keep SQL and transactions in core",
		"depguard:internal/ingest/adapter/adapter_test.go:modernc.org/sqlite":          "Keep SQL and transactions in core",
		"depguard:internal/ingest/sql/sql.go:database/sql":                             "Keep SQL and transactions in core",
		"depguard:internal/ingest/sqlite/sqlite.go:modernc.org/sqlite/lib":             "Keep SQL and transactions in core",
	}
	for _, operation := range []string{
		"WriteFile", "Create", "CreateTemp", "OpenFile", "Remove", "RemoveAll", "Rename", "Mkdir", "MkdirAll", "MkdirTemp", "Link",
		"Symlink", "Truncate", "Chmod", "Chown", "Lchown", "Chtimes", "CopyFS",
	} {
		want["forbidigo:internal/ingest/ingest.go:system."+operation] = "Keep file writes in cmd or core"
	}
	want["forbidigo:internal/ingest/adapter/adapter.go:system.WriteFile"] = "Keep file writes in cmd or core"
	want["forbidigo:internal/ingest/claudecode/line_reader.go:buffer.NewReader"] = "Use ingest.ForEachLine"
	want["forbidigo:internal/ingest/codex/line_reader.go:bufio.NewReaderSize"] = "Use ingest.ForEachLine"
	want["forbidigo:internal/ingest/cursoragent/line_reader.go:bufio.NewScanner"] = "Use ingest.ForEachLine"
	for _, issue := range diagnostics {
		name := filepath.ToSlash(issue.Pos.Filename)
		words := strings.Fields(issue.Text)
		var violated string
		switch {
		case issue.FromLinter == "depguard" && len(words) >= 2:
			violated = strings.Trim(words[1], "'")
		case issue.FromLinter == "forbidigo" && len(words) >= 3:
			violated = strings.Trim(words[2], "`")
		}
		key := issue.FromLinter + ":" + name + ":" + violated
		if reason, ok := want[key]; !ok || !strings.Contains(issue.Text, reason) {
			t.Errorf("unexpected diagnostic: %+v", issue)
		}
		delete(want, key)
	}
	if len(want) > 0 {
		var missing []string
		for key := range want {
			missing = append(missing, key)
		}
		slices.Sort(missing)
		t.Errorf("missing diagnostics: %v", missing)
	}
}

func copyRepoFiles(t *testing.T, dir string, names ...string) {
	t.Helper()
	for _, name := range names {
		data, err := os.ReadFile(filepath.Join(repoRoot, name))
		if err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
}
