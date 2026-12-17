package conventions_test

import (
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

const repoRoot = "../.."

var nolintFormat = regexp.MustCompile(`^//nolint:[a-z0-9][a-z0-9-]* // \S`)

func invalidNolintPositions(path string) ([]token.Position, error) {
	positions := token.NewFileSet()
	file, err := parser.ParseFile(positions, path, nil, parser.ParseComments|parser.SkipObjectResolution)
	if err != nil {
		return nil, err
	}
	packageLine := positions.PositionFor(file.Name.End(), false).Line
	var invalid []token.Position
	for _, group := range file.Comments {
		for _, comment := range group.List {
			if !strings.HasPrefix(comment.Text, "//") {
				continue
			}
			body := strings.TrimLeft(comment.Text, "/ ")
			if body != "nolint" && !strings.HasPrefix(body, "nolint:") && !strings.HasPrefix(body, "nolint ") {
				continue
			}
			position := positions.PositionFor(comment.Pos(), false)
			suppressesAllLinters := strings.HasPrefix(body, "nolint:all")
			if suppressesAllLinters || position.Line <= packageLine || !nolintFormat.MatchString(comment.Text) {
				invalid = append(invalid, position)
			}
		}
	}
	return invalid, nil
}

func TestNolintDirectiveFormat(t *testing.T) {
	err := filepath.WalkDir(repoRoot, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		name := entry.Name()
		ignored := path != repoRoot && (strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_"))
		if entry.IsDir() {
			if ignored || name == "testdata" || name == "vendor" {
				return filepath.SkipDir
			}
			return nil
		}
		if ignored || filepath.Ext(name) != ".go" {
			return nil
		}
		invalid, err := invalidNolintPositions(path)
		for _, position := range invalid {
			t.Errorf("%s: use //nolint:<linter> // <reason> for a specific linter at the site of the exception", position)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}
