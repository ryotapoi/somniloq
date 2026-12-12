package main

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	"github.com/ryotapoi/somniloq/internal/conventions"
)

type source struct {
	text    strings.Builder
	lines   int
	changed map[int]bool
}

func (s *source) appendLine(line string) {
	s.text.WriteString(line)
	s.text.WriteByte('\n')
	s.lines++
}

func (s *source) appendChange(line string) {
	s.appendLine(line)
	if s.changed == nil {
		s.changed = make(map[int]bool)
	}
	s.changed[s.lines] = true
}

func (s *source) exceptionLines(root, path string) (map[int]bool, error) {
	if strings.HasPrefix(path, `"`) {
		decoded, err := strconv.Unquote(path)
		if err != nil {
			return nil, err
		}
		path = decoded
	}
	return conventions.ExceptionLines(root, path, s.text.String(), s.changed)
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

func (diff *fileDiff) writeExceptions(oldRoot string, out io.Writer) error {
	if len(diff.changes) == 0 {
		return nil
	}
	oldExceptions, err := diff.before.exceptionLines(oldRoot, diff.oldPath)
	if err != nil {
		return fmt.Errorf("%s (before): %w", diff.path, err)
	}
	newExceptions, err := diff.after.exceptionLines(".", diff.path)
	if err != nil {
		return fmt.Errorf("%s (after): %w", diff.path, err)
	}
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
	return nil
}

func diffPath(header string) string {
	path := strings.TrimSuffix(header[4:], "\t")
	if strings.HasPrefix(path, `"`) {
		return `"` + path[3:]
	}
	return path[2:]
}

func reportExceptions(oldRoot string, patch io.Reader, out io.Writer) error {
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
			if err := diff.writeExceptions(oldRoot, out); err != nil {
				return err
			}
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
			diff.before.appendChange(line[1:])
			diff.changes = append(diff.changes, changedLine{line, diff.before.lines})
		case inHunk && strings.HasPrefix(line, "+"):
			diff.after.appendChange(line[1:])
			diff.changes = append(diff.changes, changedLine{line, diff.after.lines})
		}
		if err == io.EOF {
			return diff.writeExceptions(oldRoot, out)
		}
	}
}

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: skipdiff <baseline directory>")
		os.Exit(2)
	}
	out := bufio.NewWriter(os.Stdout)
	err := reportExceptions(os.Args[1], os.Stdin, out)
	if err == nil {
		err = out.Flush()
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
