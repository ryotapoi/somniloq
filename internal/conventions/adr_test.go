package conventions_test

import (
	"errors"
	"fmt"
	"go/scanner"
	"go/token"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

var decisionReference = regexp.MustCompile(`\bADR[ \t]+[0-9]{4}\b|decisions[/](?:[0-9]{4}\b)?`)

func TestNoReferencesToDecisions(t *testing.T) {
	got, err := decisionReferences(repoRoot)
	if err != nil {
		t.Fatal(err)
	}
	for _, violation := range got {
		t.Error(violation)
	}
}

func decisionReferences(root string) ([]string, error) {
	files, err := worktreeFiles(root, "AGENTS.md", ":(glob)README*.md", "docs", ".agents/skills", "*.go")
	if err != nil {
		return nil, err
	}
	var violations []string
	for _, name := range files {
		if strings.HasPrefix(name, "backlog/") {
			continue
		}
		source, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(name)))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		file := token.NewFileSet().AddFile(name, -1, len(source))
		check := func(offset int, text string, sourceNewlines bool) {
			for _, match := range decisionReference.FindAllStringIndex(text, -1) {
				position := file.PositionFor(file.Pos(offset), false)
				if sourceNewlines {
					position.Line += strings.Count(text[:match[0]], "\n")
				}
				violations = append(violations, fmt.Sprintf("%s:%d mentions %s, but decision records now live in Git history. Reference the current test, check, or contract.", name, position.Line, text[match[0]:match[1]]))
			}
		}
		if strings.HasSuffix(name, ".go") {
			scanDecisionReferences(file, source, check)
		} else {
			check(0, string(source), true)
		}
	}
	return violations, nil
}

func scanDecisionReferences(file *token.File, source []byte, check func(int, string, bool)) {
	var scan scanner.Scanner
	scan.Init(file, source, nil, scanner.ScanComments)
	for {
		pos, kind, literal := scan.Scan()
		switch kind {
		case token.EOF:
			return
		case token.COMMENT:
			check(file.Offset(pos), literal, true)
		case token.STRING:
			if strings.HasPrefix(literal, "`") {
				check(file.Offset(pos), literal, true)
			} else if value, err := strconv.Unquote(literal); err == nil {
				check(file.Offset(pos), value, false)
			}
		}
	}
}

func TestDecisionReferenceViolationFixtures(t *testing.T) {
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS("testdata/violations/adr")); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(root, "references.go.txt"), filepath.Join(root, "references.go")); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("git", "init", "-q")
	cmd.Dir = root
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git init: %v\n%s", err, out)
	}
	got, err := decisionReferences(root)
	if err != nil {
		t.Fatal(err)
	}
	wantData, err := os.ReadFile(filepath.Join(root, "expected.txt"))
	if err != nil {
		t.Fatal(err)
	}
	var references []string
	for _, message := range got {
		position, detail, _ := strings.Cut(message, " mentions ")
		reference, reason, _ := strings.Cut(detail, ", ")
		if reason != "but decision records now live in Git history. Reference the current test, check, or contract." {
			t.Errorf("missing reason or alternative in %s", message)
		}
		references = append(references, position+"\t"+reference)
	}
	want := strings.Split(strings.TrimSuffix(string(wantData), "\n"), "\n")
	slices.Sort(references)
	slices.Sort(want)
	if !slices.Equal(references, want) {
		t.Errorf("decision references:\ngot  %q\nwant %q", references, want)
	}
}
