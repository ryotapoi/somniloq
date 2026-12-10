package core

import (
	"go/build"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"
)

func TestPackageDependenciesFollowCmdCoreIngest(t *testing.T) {
	const module = "github.com/ryotapoi/somniloq/"
	forbidden := map[string][]string{
		"cmd/":             {module + "internal/ingest"},
		"internal/ingest/": {"database/sql", "modernc.org/sqlite"},
	}
	var dirs []string
	for _, root := range []string{"../../cmd", "../../internal/ingest"} {
		must(t, filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
			if err != nil || !entry.IsDir() {
				return err
			}
			if entry.Name() == "testdata" {
				return filepath.SkipDir
			}
			dirs = append(dirs, path)
			return nil
		}))
	}
	checked := 0
	for _, dir := range dirs {
		pkg, err := build.ImportDir(dir, 0)
		if _, noGo := err.(*build.NoGoError); noGo {
			continue
		}
		must(t, err)
		rel, err := filepath.Rel("../..", dir)
		must(t, err)
		rel = filepath.ToSlash(rel) + "/"
		for prefix, banned := range forbidden {
			if !strings.HasPrefix(rel, prefix) {
				continue
			}
			checked++
			for _, imported := range append(append(pkg.Imports, pkg.TestImports...), pkg.XTestImports...) {
				for _, b := range banned {
					if imported == b || strings.HasPrefix(imported, b+"/") {
						t.Errorf("%s must not import %s: dependencies go cmd -> core -> ingest and ingest stays free of SQL (decisions/0029)", rel, imported)
					}
				}
			}
		}
	}
	if checked < 5 {
		t.Fatalf("checked %d packages; the directory globs no longer match the layout", checked)
	}
}
