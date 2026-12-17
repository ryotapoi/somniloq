package conventions_test

import (
	"errors"
	"go/scanner"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

const repoRoot = "../.."

var goCommentDirective = regexp.MustCompile(`^//go:[a-z][a-z0-9]*(?:[ \t]|$)`)
var nolintCommentDirective = regexp.MustCompile(`^//nolint(?::[a-zA-Z0-9_-]+(?:,[a-zA-Z0-9_-]+)*)?[ \t]*(?://.*)?$`)

func TestNoGoComments(t *testing.T) {
	paths, err := worktreeFiles(repoRoot, "*.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range paths {
		source, err := os.ReadFile(filepath.Join(repoRoot, filepath.FromSlash(name)))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		if count := countCommentLines(name, source); count > 0 {
			t.Errorf("%s has %d comment lines: remove comments or express their purpose with a name, a type, or a check's failure message", name, count)
		}
	}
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
