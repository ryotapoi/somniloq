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

func (s *source) exceptionLines() map[int]bool {
	lines := make(map[int]bool)
	positions := token.NewFileSet()
	file, _ := parser.ParseFile(positions, "", s.text.String(), parser.ParseComments|parser.SkipObjectResolution)
	if file == nil {
		return lines
	}
	for _, group := range file.Comments {
		for _, comment := range group.List {
			text, ok := strings.CutPrefix(comment.Text, "//")
			if !ok {
				continue
			}
			body := strings.TrimLeft(text, "/ ")
			if body == "nolint" || strings.HasPrefix(body, "nolint:") || strings.HasPrefix(body, "nolint ") {
				lines[positions.PositionFor(comment.Pos(), false).Line] = true
			}
		}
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

func (diff *fileDiff) writeExceptions(out io.Writer) {
	if len(diff.changes) == 0 {
		return
	}
	oldExceptions, newExceptions := diff.before.exceptionLines(), diff.after.exceptionLines()
	printedPath := false
	for _, change := range diff.changes {
		exceptionLines := newExceptions
		if change.text[0] == '-' {
			exceptionLines = oldExceptions
		}
		if !exceptionLines[change.number] {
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

func reportExceptions(patch io.Reader, out io.Writer) error {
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
			diff.writeExceptions(out)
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
			diff.writeExceptions(out)
			return nil
		}
	}
}

func main() {
	out := bufio.NewWriter(os.Stdout)
	err := reportExceptions(os.Stdin, out)
	if err == nil {
		err = out.Flush()
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
