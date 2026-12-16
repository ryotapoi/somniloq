package conventions

import (
	"go/ast"
	"go/constant"
	"slices"
	"strings"
	"testing"
)

func TestOutputWriterViolations(t *testing.T) {
	args, err := OutputArguments("testdata/violations/output", map[string]string{
		"registered": "one",
		"missing":    "two",
	}, 1, "writeJSON", "writeSearchDetailJSON", "writePageTSVHeader")
	if err == nil {
		t.Fatal("output violations were not reported")
	}
	var messages []string
	for _, line := range strings.Split(err.Error(), "\n") {
		if _, suffix, ok := strings.Cut(line, "aliases.go:"); ok {
			line = suffix
		}
		messages = append(messages, line)
	}
	want := []string{
		"7:9: package initializer calls writeJSON; register the caller and its command in the output golden test",
		"16:2: unregistered calls writeSearchDetailJSON; register the caller and its command in the output golden test",
		"17:11: unregistered uses writeJSON as a function value; call the writer directly from a registered caller",
		"22:64: throughSelector uses writePageTSVHeader as a function value; call the writer directly from a registered caller",
		"missing: registered caller has no output writer call",
	}
	if !slices.Equal(messages, want) {
		t.Fatalf("violations:\n%s\nwant:\n%s", strings.Join(messages, "\n"), strings.Join(want, "\n"))
	}
	if len(args) != 1 || args[0].Surface != "one" || args[0].Type.String() != "int" {
		t.Fatalf("expected one registered integer output, got %v", args)
	}
	if literal, ok := args[0].Expr.(*ast.BasicLit); !ok || constant.MakeFromLiteral(literal.Value, literal.Kind, 0).ExactString() != "2" {
		t.Fatalf("expected registered argument 2, got %v", args[0].Expr)
	}
}

func TestCrossOSOutputWriterViolations(t *testing.T) {
	const dir = "testdata/violations/output_cross_os"
	_, err := OutputArgumentsAcrossOS(dir, map[string]string{"registered": "one"}, 0, "writeJSON")
	if err == nil {
		t.Fatal("Windows output violation was not reported")
	}
	_, diagnostic, found := strings.Cut(err.Error(), "alternate_windows.go:")
	const want = "9:2: unregistered calls writeJSON; register the caller and its command in the output golden test"
	if !found || diagnostic != want {
		t.Fatalf("expected %q, got %v", want, err)
	}
}
