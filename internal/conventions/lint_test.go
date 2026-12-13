package conventions_test

import (
	"encoding/json"
	"errors"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"os/exec"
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

type lintDiagnostic struct {
	FromLinter string
	Text       string
	Pos        token.Position
}

func lintViolations(t *testing.T, dir, config string, packages ...string) []lintDiagnostic {
	t.Helper()
	args := append([]string{"tool", "-modfile=tools/go.mod", "golangci-lint", "run",
		"--config=" + config, "--output.json.path=stdout", "--output.text.path=", "--show-stats=false",
		"--max-issues-per-linter=0", "--max-same-issues=0"}, packages...)
	cmd := exec.Command("go", args...)
	cmd.Dir = dir
	out, err := cmd.Output()
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() != 1 {
		t.Fatalf("lint fixtures: expected lint exit 1, got %v\n%s", err, out)
	}
	var report struct{ Issues []lintDiagnostic }
	if err := json.Unmarshal(out, &report); err != nil {
		t.Fatalf("decode lint diagnostics: %v\nstdout: %s\nstderr: %s", err, out, exit.Stderr)
	}
	return report.Issues
}

func TestLintViolationFixtures(t *testing.T) {
	const fixtureRoot = "internal/conventions/testdata/violations/"
	dir := t.TempDir()
	copyRepoFiles(t, dir, ".golangci.yml", "go.mod", "go.sum", "tools/go.mod", "tools/go.sum")
	for _, fixtureDir := range []string{"staticcheck", "nolintlint"} {
		path := fixtureRoot + fixtureDir
		if err := os.CopyFS(filepath.Join(dir, path), os.DirFS(filepath.Join(repoRoot, path))); err != nil {
			t.Fatal(err)
		}
	}
	for _, file := range []string{"invalid_separator.go", "space_before_name.go"} {
		path := filepath.Join(dir, fixtureRoot, "nolintlint", file)
		if err := os.Rename(path+".txt", path); err != nil {
			t.Fatal(err)
		}
	}
	report := lintViolations(t, dir, ".golangci.yml", "./"+fixtureRoot+"staticcheck", "./"+fixtureRoot+"nolintlint")
	fixtures := []struct {
		file          string
		linter        string
		message       string
		invalidFormat bool
	}{
		{file: "staticcheck/invalid_regexp.go", linter: "staticcheck", message: "SA1000:"},
		{file: "nolintlint/valid.go"},
		{file: "nolintlint/unnamed.go", linter: "nolintlint", message: "mention specific linter", invalidFormat: true},
		{file: "nolintlint/missing_reason.go", linter: "nolintlint", message: "provide explanation", invalidFormat: true},
		{file: "nolintlint/empty_reason.go", linter: "nolintlint", message: "provide explanation", invalidFormat: true},
		{file: "nolintlint/invalid_separator.go", linter: "staticcheck", message: "SA1000:", invalidFormat: true},
		{file: "nolintlint/missing_space.go", invalidFormat: true},
		{file: "nolintlint/self_suppression.go", invalidFormat: true},
		{file: "nolintlint/space_before_name.go", invalidFormat: true},
		{file: "nolintlint/all_linters.go", invalidFormat: true},
		{file: "nolintlint/package_wide.go", invalidFormat: true},
	}
	diagnostics := make(map[string][]lintDiagnostic)
	for _, issue := range report {
		path := filepath.ToSlash(issue.Pos.Filename)
		diagnostics[path] = append(diagnostics[path], issue)
	}
	for _, fixture := range fixtures {
		path := fixtureRoot + fixture.file
		issues := diagnostics[path]
		delete(diagnostics, path)
		t.Run(fixture.file, func(t *testing.T) {
			if fixture.linter == "" {
				if len(issues) != 0 {
					t.Errorf("unexpected lint diagnostics: %+v", issues)
				}
			} else if len(issues) != 1 || issues[0].FromLinter != fixture.linter || !strings.Contains(issues[0].Text, fixture.message) {
				t.Errorf("expected %q from %q, got %+v", fixture.message, fixture.linter, issues)
			}
			invalid, err := invalidNolintPositions(filepath.Join(dir, path))
			if err != nil {
				t.Fatal(err)
			}
			if (len(invalid) > 0) != fixture.invalidFormat {
				t.Errorf("expected malformed suppression = %t, got diagnostics at %v", fixture.invalidFormat, invalid)
			}
		})
	}
	if len(diagnostics) > 0 {
		t.Errorf("unexpected lint diagnostics: %+v", diagnostics)
	}
}
