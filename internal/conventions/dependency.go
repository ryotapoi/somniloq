package conventions

import (
	"fmt"
	"path/filepath"
	"strings"
)

func checkDependencies(dir string) (int, []error, error) {
	const module = "github.com/ryotapoi/somniloq/"
	dir, err := filepath.Abs(dir)
	if err != nil {
		return 0, nil, err
	}
	list, err := listPackages(dir, true, "./cmd/...", "./internal/ingest/...")
	if err != nil {
		return 0, nil, err
	}
	checked := make(map[string]bool)
	var violations []error
	for _, pkg := range list.packages {
		rel, err := filepath.Rel(dir, pkg.Dir)
		if err != nil {
			return 0, nil, err
		}
		var forbidden []string
		path := filepath.ToSlash(rel) + "/"
		switch {
		case strings.HasPrefix(path, "cmd/"):
			forbidden = []string{module + "internal/ingest"}
		case strings.HasPrefix(path, "internal/ingest/"):
			forbidden = []string{"database/sql", "modernc.org/sqlite"}
		default:
			continue
		}
		source, err := list.load(pkg)
		if err != nil {
			return 0, nil, err
		}
		checked[rel] = true
		for _, imported := range source.pkg.Imports() {
			for _, banned := range forbidden {
				if imported.Path() == banned || strings.HasPrefix(imported.Path(), banned+"/") {
					violations = append(violations, fmt.Errorf("%s must not import %s: dependencies go cmd -> core -> ingest and ingest stays free of SQL (decisions/0029)", pkg.ImportPath, imported.Path()))
				}
			}
		}
	}
	return len(checked), violations, nil
}
