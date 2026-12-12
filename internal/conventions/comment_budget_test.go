package conventions_test

import (
	"errors"
	"fmt"
	"go/scanner"
	"go/token"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

const commentBudgetPath = "internal/conventions/testdata/comment-budget.golden"

var goCommentDirective = regexp.MustCompile(`^//go:[a-z][a-z0-9]*(?:[ \t]|$)`)
var nolintCommentDirective = regexp.MustCompile(`^//nolint(?::[a-zA-Z0-9_-]+(?:,[a-zA-Z0-9_-]+)*)?[ \t]*(?://.*)?$`)

func TestCommentBudget(t *testing.T) {
	data, err := os.ReadFile(filepath.Join(repoRoot, commentBudgetPath))
	if err != nil {
		t.Fatal(err)
	}
	budget, err := parseCommentBudget(string(data))
	if err != nil {
		t.Fatal(err)
	}
	actual, err := worktreeCommentCounts(repoRoot)
	if err != nil {
		t.Fatal(err)
	}
	for _, mismatch := range commentBudgetMismatches(actual, budget) {
		t.Error(mismatch)
	}
}

func parseCommentBudget(data string) (map[string]int, error) {
	budget := make(map[string]int)
	if data == "" {
		return budget, nil
	}
	var previous string
	for line := range strings.SplitSeq(strings.TrimSuffix(data, "\n"), "\n") {
		name, value, _ := strings.Cut(line, "\t")
		count, err := strconv.Atoi(value)
		if !fs.ValidPath(name) || !strings.HasSuffix(name, ".go") || err != nil || count <= 0 || strconv.Itoa(count) != value {
			return nil, fmt.Errorf("%s: expected a repository-relative Go path, a tab, and a positive count, got %q", commentBudgetPath, line)
		}
		if name <= previous {
			return nil, fmt.Errorf("%s: paths must be unique and sorted, got %q after %q", commentBudgetPath, name, previous)
		}
		budget[name] = count
		previous = name
	}
	return budget, nil
}

func worktreeCommentCounts(root string) (map[string]int, error) {
	cmd := exec.Command("git", "ls-files", "--cached", "--others", "--exclude-standard", "-z", "--", "*.go")
	cmd.Dir = root
	paths, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("list Go source files: %w", err)
	}
	counts := make(map[string]int)
	for name := range strings.SplitSeq(strings.TrimSuffix(string(paths), "\x00"), "\x00") {
		if name == "" {
			continue
		}
		path := filepath.Join(root, filepath.FromSlash(name))
		source, err := os.ReadFile(path)
		if errors.Is(err, fs.ErrNotExist) {
			if _, statErr := os.Lstat(path); errors.Is(statErr, fs.ErrNotExist) {
				continue
			}
		}
		if err != nil {
			return nil, err
		}
		if count := countCommentLines(name, source); count > 0 {
			counts[name] = count
		}
	}
	return counts, nil
}

func countCommentLines(name string, source []byte) int {
	file := token.NewFileSet().AddFile(name, -1, len(source))
	var scan scanner.Scanner
	scan.Init(file, source, nil, scanner.ScanComments)
	beforePackage := true
	count, lastLine := 0, 0
	for {
		pos, kind, literal := scan.Scan()
		switch kind {
		case token.EOF:
			return count
		case token.PACKAGE:
			beforePackage = false
		case token.COMMENT:
			position := file.PositionFor(pos, false)
			generator, hasGeneratedPrefix := strings.CutPrefix(literal, "// Code generated ")
			generated := beforePackage && position.Column == 1 && hasGeneratedPrefix && strings.HasSuffix(generator, " DO NOT EDIT.")
			if generated || goCommentDirective.MatchString(literal) || nolintCommentDirective.MatchString(literal) {
				continue
			}
			end := position.Line + strings.Count(literal, "\n")
			count += end - max(lastLine, position.Line-1)
			lastLine = end
		}
	}
}

func commentBudgetMismatches(actual, budget map[string]int) []string {
	paths := maps.Clone(budget)
	maps.Copy(paths, actual)
	var mismatches []string
	for _, name := range slices.Sorted(maps.Keys(paths)) {
		count, limit := actual[name], budget[name]
		switch {
		case count > limit:
			mismatches = append(mismatches, fmt.Sprintf("%s has %d comment lines, budget %d: remove comments or express their purpose with a name, a type, or a check's failure message", name, count, limit))
		case count == 0 && limit > 0:
			mismatches = append(mismatches, fmt.Sprintf("%s has %d comment lines, budget %d: remove its entry from %s", name, count, limit, commentBudgetPath))
		case count < limit:
			mismatches = append(mismatches, fmt.Sprintf("%s has %d comment lines, budget %d: lower its entry in %s to %d", name, count, limit, commentBudgetPath, count))
		}
	}
	return mismatches
}

func TestCommentBudgetViolationFixtures(t *testing.T) {
	const path = "internal/conventions/testdata/violations/comment-budget/counting_windows_test.go"
	source, err := os.ReadFile(filepath.Join(repoRoot, path))
	if err != nil {
		t.Fatal(err)
	}
	const removedPath = "removed.go"
	actual := map[string]int{path: countCommentLines(path, source)}
	cases := []struct {
		name   string
		table  string
		prefix string
		action string
	}{
		{name: "unlisted", prefix: path + " has 16 comment lines, budget 0:", action: "remove comments"},
		{name: "lower existing entry", table: path + "\t17\n", prefix: path + " has 16 comment lines, budget 17:", action: "lower its entry in " + commentBudgetPath + " to 16"},
		{name: "remove unused entry", table: path + "\t16\n" + removedPath + "\t1\n", prefix: removedPath + " has 0 comment lines, budget 1:", action: "remove its entry from " + commentBudgetPath},
		{name: "matching entry", table: path + "\t16\n"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			budget, err := parseCommentBudget(tc.table)
			if err != nil {
				t.Fatal(err)
			}
			got := commentBudgetMismatches(actual, budget)
			if tc.prefix == "" {
				if len(got) != 0 {
					t.Errorf("expected no mismatches, got %q", got)
				}
			} else if len(got) != 1 || !strings.HasPrefix(got[0], tc.prefix) || !strings.Contains(got[0], tc.action) {
				t.Errorf("expected one mismatch starting with %q and containing %q, got %q", tc.prefix, tc.action, got)
			}
		})
	}
}

func TestCommentBudgetRejectsMalformedTable(t *testing.T) {
	for _, table := range []string{
		"file.go 1\n",
		"file.go\t0\n",
		"file.go\t1\textra\n",
		"../file.go\t1\n",
		"file.go\t1\nfile.go\t2\n",
		"z.go\t1\na.go\t1\n",
	} {
		if _, err := parseCommentBudget(table); err == nil {
			t.Errorf("expected a malformed table error for %q", table)
		}
	}
}
