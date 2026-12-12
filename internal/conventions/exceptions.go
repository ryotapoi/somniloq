package conventions

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"path/filepath"
	"strings"
)

func ExceptionLines(root, path, text string, changed map[int]bool) (map[int]bool, error) {
	lines := make(map[int]bool)
	if len(changed) == 0 {
		return lines, nil
	}

	positions := token.NewFileSet()
	file, parseErr := parser.ParseFile(positions, path, text, parser.ParseComments|parser.SkipObjectResolution)
	if file == nil {
		return lines, nil
	}
	for _, group := range file.Comments {
		for _, comment := range group.List {
			text, ok := strings.CutPrefix(comment.Text, "//")
			if !ok {
				continue
			}
			body := strings.TrimLeft(text, "/ ")
			line := positions.PositionFor(comment.Pos(), false).Line
			if changed[line] && (body == "nolint" || strings.HasPrefix(body, "nolint:") || strings.HasPrefix(body, "nolint ")) {
				lines[line] = true
			}
		}
	}

	if len(skipSelectors(positions, file, changed)) == 0 {
		return lines, nil
	}
	if parseErr != nil {
		return nil, parseErr
	}
	root, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	source, err := loadPackageFile(root, path, file)
	if err != nil {
		return nil, err
	}
	testing, err := source.importer.Import("testing")
	if err != nil {
		return nil, err
	}
	tb := testing.Scope().Lookup("TB").Type().Underlying().(*types.Interface)
	for _, file := range source.files {
		name := source.positions.PositionFor(file.Package, false).Filename
		if name != filepath.Join(root, path) {
			continue
		}
		for line, selectors := range skipSelectors(source.positions, file, changed) {
			for _, selector := range selectors {
				selection := source.info.Selections[selector]
				if selection != nil && testingReceiver(selection.Recv(), tb) {
					lines[line] = true
				}
			}
		}
		return lines, nil
	}
	return nil, fmt.Errorf("%s: source file is missing from the typed package", path)
}

func skipSelectors(positions *token.FileSet, file *ast.File, changed map[int]bool) map[int][]*ast.SelectorExpr {
	selectors := make(map[int][]*ast.SelectorExpr)
	ast.Inspect(file, func(node ast.Node) bool {
		selector, ok := node.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		switch selector.Sel.Name {
		case "Skip", "Skipf", "SkipNow":
			start := positions.PositionFor(selector.Pos(), false).Line
			method := positions.PositionFor(selector.Sel.Pos(), false).Line
			if changed[start] {
				selectors[start] = append(selectors[start], selector)
			}
			if start != method && changed[method] {
				selectors[method] = append(selectors[method], selector)
			}
		}
		return true
	})
	return selectors
}

func testingReceiver(receiver types.Type, tb *types.Interface) bool {
	return types.Implements(receiver, tb) || types.Implements(types.NewPointer(receiver), tb)
}
