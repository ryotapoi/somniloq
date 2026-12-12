package main

import (
	"go/ast"
	"go/token"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/ryotapoi/somniloq/internal/testutil"
)

func TestTSVOutputGolden(t *testing.T) {
	surfaces := map[string]string{
		"writeSearchDetailTSV": "search (detail)",
		"writeSearchGroupTSV":  "search (list)",
		"writeShowTSV":         "show",
	}
	var lines []string
	for _, arg := range outputArguments(t, surfaces, 2, "writePageTSVHeader") {
		literal, ok := arg.expr.(*ast.BasicLit)
		if !ok || literal.Kind != token.STRING {
			t.Fatalf("%s: %s TSV header must be a string literal", arg.pos, arg.surface)
		}
		header, err := strconv.Unquote(literal.Value)
		if err != nil {
			t.Fatal(err)
		}
		lines = append(lines, arg.surface+"\t"+header)
	}
	if !t.Failed() {
		slices.Sort(lines)
		got := strings.Join(lines, "\n") + "\n"
		testutil.CheckGolden(t, "testdata/tsv-output.golden", []byte(got), *updateGolden)
	}
}
