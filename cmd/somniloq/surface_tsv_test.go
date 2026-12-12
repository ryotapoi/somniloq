package main

import (
	"go/ast"
	"go/token"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/ryotapoi/somniloq/internal/conventions"
	"github.com/ryotapoi/somniloq/internal/testutil"
)

func TestTSVOutputGolden(t *testing.T) {
	surfaces := map[string]string{
		"writeSearchDetailTSV": "search (detail)",
		"writeSearchGroupTSV":  "search (list)",
		"writeShowTSV":         "show",
	}
	var lines []string
	args, err := conventions.OutputArguments(".", surfaces, 2, "writePageTSVHeader")
	if err != nil {
		t.Fatal(err)
	}
	for _, arg := range args {
		literal, ok := arg.Expr.(*ast.BasicLit)
		if !ok || literal.Kind != token.STRING {
			t.Fatalf("%s: %s TSV header must be a string literal", arg.Pos, arg.Surface)
		}
		header, err := strconv.Unquote(literal.Value)
		if err != nil {
			t.Fatal(err)
		}
		lines = append(lines, arg.Surface+"\t"+header)
	}
	if !t.Failed() {
		slices.Sort(lines)
		got := strings.Join(lines, "\n") + "\n"
		testutil.CheckGolden(t, "testdata/tsv-output.golden", []byte(got), *updateGolden)
	}
}
