package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

type outputArgument struct {
	surface string
	expr    ast.Expr
	typ     types.Type
	pos     token.Position
}

func outputArguments(t *testing.T, surfaces map[string]string, index int, writers ...string) []outputArgument {
	t.Helper()
	fset, files, pkg, info := loadOutputSources(t)
	targets := make(map[types.Object]bool)
	for _, name := range writers {
		writer, ok := pkg.Scope().Lookup(name).(*types.Func)
		if !ok {
			t.Fatalf("%s: output writer not found", name)
		}
		targets[writer] = true
	}
	registered := make(map[types.Object]string)
	for name, surface := range surfaces {
		fn, ok := pkg.Scope().Lookup(name).(*types.Func)
		if !ok {
			t.Fatalf("%s: registered caller not found", name)
		}
		registered[fn] = surface
	}

	var arguments []outputArgument
	seen := make(map[types.Object]bool)
	for _, file := range files {
		for _, decl := range file.Decls {
			var caller types.Object
			if fn, ok := decl.(*ast.FuncDecl); ok {
				caller = info.Defs[fn.Name]
			}
			ast.Inspect(decl, func(node ast.Node) bool {
				call, ok := node.(*ast.CallExpr)
				if !ok {
					return true
				}
				callee, ok := ast.Unparen(call.Fun).(*ast.Ident)
				if !ok || !targets[info.Uses[callee]] {
					return true
				}
				surface, ok := registered[caller]
				if !ok {
					name := "package initializer"
					if caller != nil {
						name = caller.Name()
					}
					t.Errorf("%s: %s calls %s; register the caller and its command in this golden test", fset.Position(call.Pos()), name, callee.Name)
					return true
				}
				seen[caller] = true
				arg := ast.Unparen(call.Args[index])
				arguments = append(arguments, outputArgument{surface, arg, info.TypeOf(arg), fset.Position(arg.Pos())})
				return true
			})
		}
	}
	for fn := range registered {
		if !seen[fn] {
			t.Errorf("%s: registered caller has no output writer call", fn.Name())
		}
	}
	return arguments
}

func loadOutputSources(t *testing.T) (*token.FileSet, []*ast.File, *types.Package, *types.Info) {
	t.Helper()
	cmd := exec.Command("go", "list", "-buildvcs=false", "-deps", "-export", "-json", ".")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	list, err := cmd.Output()
	if err != nil {
		t.Fatalf("go list: %v\n%s", err, &stderr)
	}

	type listedPackage struct {
		ImportPath string
		Dir        string
		GoFiles    []string
		Export     string
		DepOnly    bool
	}
	var cli listedPackage
	exports := make(map[string]string)
	decoder := json.NewDecoder(bytes.NewReader(list))
	for {
		var pkg listedPackage
		err := decoder.Decode(&pkg)
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		if pkg.DepOnly {
			exports[pkg.ImportPath] = pkg.Export
		} else {
			cli = pkg
		}
	}
	if len(cli.GoFiles) == 0 {
		t.Fatal("go list returned no CLI source files")
	}

	fset := token.NewFileSet()
	files := make([]*ast.File, 0, len(cli.GoFiles))
	for _, name := range cli.GoFiles {
		file, err := parser.ParseFile(fset, filepath.Join(cli.Dir, name), nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, file)
	}
	config := types.Config{
		Importer: importer.ForCompiler(fset, "gc", func(path string) (io.ReadCloser, error) {
			file := exports[path]
			if file == "" {
				return nil, fmt.Errorf("no export data for %s", path)
			}
			return os.Open(file)
		}),
	}
	info := &types.Info{
		Types: make(map[ast.Expr]types.TypeAndValue),
		Uses:  make(map[*ast.Ident]types.Object),
		Defs:  make(map[*ast.Ident]types.Object),
	}
	pkg, err := config.Check(cli.ImportPath, fset, files, info)
	if err != nil {
		t.Fatal(err)
	}
	return fset, files, pkg, info
}
