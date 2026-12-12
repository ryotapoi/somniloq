package main

import (
	"bufio"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"os"
	"strings"
)

type source struct {
	text  strings.Builder
	lines int
}

func (s *source) appendLine(line string) {
	s.text.WriteString(line)
	s.text.WriteByte('\n')
	s.lines++
}

func (s *source) skipLines() map[int]bool {
	lines := make(map[int]bool)
	positions := token.NewFileSet()
	file, _ := parser.ParseFile(positions, "", s.text.String(), parser.SkipObjectResolution)
	if file == nil {
		return lines
	}
	ast.Inspect(file, func(node ast.Node) bool {
		call, ok := node.(*ast.CallExpr)
		if !ok {
			return true
		}
		selector, ok := call.Fun.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		receiver, ok := selector.X.(*ast.Ident)
		if !ok || receiver.Name != "t" {
			return true
		}
		switch selector.Sel.Name {
		case "Skip", "Skipf", "SkipNow":
			lines[positions.PositionFor(call.Pos(), false).Line] = true
		}
		return true
	})
	return lines
}

type changedLine struct {
	text   string
	number int
}

type fileDiff struct {
	path, oldPath string
	before, after source
	changes       []changedLine
}

func (diff *fileDiff) writeSkips(out io.Writer) {
	if len(diff.changes) == 0 {
		return
	}
	oldSkips, newSkips := diff.before.skipLines(), diff.after.skipLines()
	printedPath := false
	for _, change := range diff.changes {
		skipLines := newSkips
		if change.text[0] == '-' {
			skipLines = oldSkips
		}
		if !skipLines[change.number] {
			continue
		}
		if !printedPath {
			fmt.Fprintln(out, diff.path)
			printedPath = true
		}
		fmt.Fprintln(out, change.text)
	}
}

func diffPath(header string) string {
	path := strings.TrimSuffix(header[4:], "\t")
	if strings.HasPrefix(path, `"`) {
		return `"` + path[3:]
	}
	return path[2:]
}

func reportSkips(patch io.Reader, out io.Writer) error {
	reader := bufio.NewReader(patch)
	var diff fileDiff
	inHunk := false
	for {
		line, err := reader.ReadString('\n')
		if err != nil && err != io.EOF {
			return err
		}
		line = strings.TrimSuffix(line, "\n")
		switch {
		case strings.HasPrefix(line, "diff --git "):
			diff.writeSkips(out)
			diff = fileDiff{}
			inHunk = false
		case strings.HasPrefix(line, "@@ "):
			inHunk = true
		case !inHunk && strings.HasPrefix(line, "--- ") && line != "--- /dev/null":
			diff.oldPath = diffPath(line)
		case !inHunk && line == "+++ /dev/null":
			diff.path = diff.oldPath
		case !inHunk && strings.HasPrefix(line, "+++ "):
			diff.path = diffPath(line)
		case inHunk && strings.HasPrefix(line, " "):
			diff.before.appendLine(line[1:])
			diff.after.appendLine(line[1:])
		case inHunk && strings.HasPrefix(line, "-"):
			diff.before.appendLine(line[1:])
			diff.changes = append(diff.changes, changedLine{line, diff.before.lines})
		case inHunk && strings.HasPrefix(line, "+"):
			diff.after.appendLine(line[1:])
			diff.changes = append(diff.changes, changedLine{line, diff.after.lines})
		}
		if err == io.EOF {
			diff.writeSkips(out)
			return nil
		}
	}
}

func main() {
	out := bufio.NewWriter(os.Stdout)
	err := reportSkips(os.Stdin, out)
	if err == nil {
		err = out.Flush()
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
