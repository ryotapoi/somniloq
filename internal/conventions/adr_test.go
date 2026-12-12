package conventions_test

import (
	"errors"
	"fmt"
	"go/scanner"
	"go/token"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

var decisionFile = regexp.MustCompile(`^([0-9]{4})-.+\.md$`)
var decisionReference = regexp.MustCompile(`(?:\bADR[ \t]+|\bdecisions/)([0-9]{4})\b`)

func TestNoReferencesToSupersededDecisions(t *testing.T) {
	got, err := staleDecisionReferences(repoRoot)
	if err != nil {
		t.Fatal(err)
	}
	for _, violation := range got {
		t.Error(violation)
	}
}

func staleDecisionReferences(root string) ([]string, error) {
	files, err := worktreeFiles(root, "AGENTS.md", ":(glob)README*.md", "docs", ".agents/skills", "decisions", "*.go")
	if err != nil {
		return nil, err
	}
	statuses, err := worktreeDecisionStatuses(root, files)
	if err != nil {
		return nil, err
	}
	var violations []string
	for _, name := range files {
		if strings.HasPrefix(name, "decisions/") || strings.HasPrefix(name, "backlog/") {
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
			for _, match := range decisionReference.FindAllStringSubmatchIndex(text, -1) {
				number := text[match[2]:match[3]]
				if statuses[number] == "current" {
					continue
				}
				reason := "no current decision with that number exists"
				if statuses[number] == "superseded" {
					reason = "the decision is superseded"
				}
				position := file.PositionFor(file.Pos(offset), false)
				if sourceNewlines {
					position.Line += strings.Count(text[:match[0]], "\n")
				}
				violations = append(violations, fmt.Sprintf("%s:%d mentions %s, but %s. Reference the current test, check, or contract.", name, position.Line, text[match[0]:match[1]], reason))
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

func worktreeDecisionStatuses(root string, files []string) (map[string]string, error) {
	statuses := make(map[string]string)
	for _, name := range files {
		dir, base := path.Split(name)
		if dir != "decisions/" {
			continue
		}
		match := decisionFile.FindStringSubmatch(base)
		if match == nil {
			continue
		}
		source, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(name)))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		status, err := decisionStatus(string(source))
		if err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		if _, exists := statuses[match[1]]; exists {
			return nil, fmt.Errorf("%s: duplicate decision number %s", name, match[1])
		}
		statuses[match[1]] = status
	}
	return statuses, nil
}

func decisionStatus(source string) (string, error) {
	source = strings.ReplaceAll(source, "\r\n", "\n")
	metadata, ok := strings.CutPrefix(source, "---\n")
	metadata, _, closed := strings.Cut(metadata, "\n---\n")
	if ok && closed {
		for line := range strings.SplitSeq(metadata, "\n") {
			if value, found := strings.CutPrefix(line, "status:"); found {
				status := strings.TrimSpace(value)
				if status == "current" || status == "superseded" {
					return status, nil
				}
			}
		}
	}
	return "", errors.New("set status to current or superseded in the decision front matter")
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

func TestStaleDecisionReferenceFixtures(t *testing.T) {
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
	got, err := staleDecisionReferences(root)
	if err != nil {
		t.Fatal(err)
	}
	wantData, err := os.ReadFile(filepath.Join(root, "expected.txt"))
	if err != nil {
		t.Fatal(err)
	}
	want := make(map[string]string)
	for line := range strings.SplitSeq(strings.TrimSpace(string(wantData)), "\n") {
		position, reference, _ := strings.Cut(line, "\t")
		want[position] = reference
	}
	for _, message := range got {
		position, detail, _ := strings.Cut(message, " mentions ")
		reference, exists := want[position]
		if !exists || !strings.HasPrefix(detail, reference+",") {
			t.Errorf("unexpected violation: %s", message)
			continue
		}
		reason := "no current decision with that number exists"
		if strings.HasSuffix(reference, "0003") {
			reason = "the decision is superseded"
		}
		if !strings.Contains(detail, reason+". Reference the current test, check, or contract.") {
			t.Errorf("missing reason or alternative in %s", message)
		}
		delete(want, position)
	}
	if len(want) > 0 {
		t.Errorf("missing violations: %v", want)
	}
}
