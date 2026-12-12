package conventions

import (
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"
)

func TestPackageDependenciesFollowCmdCoreIngest(t *testing.T) {
	checked, violations, err := checkDependencies("../..")
	if err != nil {
		t.Fatal(err)
	}
	if checked < 5 {
		t.Fatalf("checked %d packages; the directory globs no longer match the layout", checked)
	}
	for _, violation := range violations {
		t.Error(violation)
	}
}

func TestDependencyViolations(t *testing.T) {
	dir := t.TempDir()
	if err := os.CopyFS(dir, os.DirFS("testdata/violations/dependency")); err != nil {
		t.Fatal(err)
	}
	for _, file := range []string{"go.mod", "go.sum"} {
		data, err := os.ReadFile(filepath.Join("../..", file))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, file), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}

	checked, violations, err := checkDependencies(dir)
	if err != nil {
		t.Fatal(err)
	}
	if checked != 5 {
		t.Fatalf("checked %d package directories, want 5", checked)
	}
	const module = "github.com/ryotapoi/somniloq/"
	want := []string{
		module + "cmd/direct must not import " + module + "internal/ingest/adapter",
		module + "cmd/tests [" + module + "cmd/tests.test] must not import " + module + "internal/ingest/adapter",
		module + "cmd/tests_test [" + module + "cmd/tests.test] must not import " + module + "internal/ingest/adapter",
		module + "internal/ingest/sql must not import database/sql",
		module + "internal/ingest/sqlite must not import modernc.org/sqlite/lib",
	}
	var got []string
	for _, violation := range violations {
		key, _, _ := strings.Cut(violation.Error(), ": dependencies")
		got = append(got, key)
	}
	sort.Strings(got)
	sort.Strings(want)
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("violations:\n%v\nwant:\n%v", got, want)
	}
}
