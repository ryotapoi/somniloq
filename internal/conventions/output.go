package conventions

import (
	"errors"
	"fmt"
	"go/ast"
	"go/build"
	"go/token"
	"go/types"
	"maps"
	"slices"
)

type OutputArgument struct {
	Surface string
	Expr    ast.Expr
	Type    types.Type
	Pos     token.Position
}

func OutputArguments(dir string, surfaces map[string]string, index int, writers ...string) ([]OutputArgument, error) {
	return outputArgumentsFor(dir, build.Default, false, surfaces, index, writers)
}

func OutputArgumentsAcrossOS(dir string, surfaces map[string]string, index int, writers ...string) ([]OutputArgument, error) {
	arguments, err := OutputArguments(dir, surfaces, index, writers...)
	if err != nil {
		return arguments, err
	}
	builds, err := crossOSBuilds(dir, false, ".")
	if err != nil {
		return nil, err
	}
	for _, alternate := range builds {
		args, err := outputArgumentsFor(dir, alternate.context, true, surfaces, index, writers)
		arguments = append(arguments, args...)
		if err != nil {
			return arguments, fmt.Errorf("%s/%s: %w", alternate.context.GOOS, alternate.context.GOARCH, err)
		}
	}
	return arguments, nil
}

func outputArgumentsFor(dir string, context build.Context, overrideTags bool, surfaces map[string]string, index int, writers []string) ([]OutputArgument, error) {
	list, err := listPackagesFor(dir, context, overrideTags, false, ".")
	if err != nil {
		return nil, err
	}
	if len(list.packages) != 1 {
		return nil, fmt.Errorf("expected one CLI source package in %s, got %d", dir, len(list.packages))
	}
	source, err := list.load(list.packages[0])
	if err != nil {
		return nil, err
	}
	return source.outputArguments(surfaces, index, writers)
}

func (source typedSource) outputArguments(surfaces map[string]string, index int, writers []string) ([]OutputArgument, error) {
	targets := make(map[types.Object]bool)
	for _, name := range writers {
		writer, ok := source.pkg.Scope().Lookup(name).(*types.Func)
		if !ok {
			return nil, fmt.Errorf("%s: output writer not found", name)
		}
		targets[writer] = true
	}
	registered := make(map[types.Object]string)
	names := slices.Sorted(maps.Keys(surfaces))
	for _, name := range names {
		fn, ok := source.pkg.Scope().Lookup(name).(*types.Func)
		if !ok {
			return nil, fmt.Errorf("%s: registered caller not found", name)
		}
		registered[fn] = surfaces[name]
	}

	var arguments []OutputArgument
	var violations []error
	seen := make(map[types.Object]bool)
	for _, file := range source.files {
		for _, decl := range file.Decls {
			var caller types.Object
			callerName := "package initializer"
			if fn, ok := decl.(*ast.FuncDecl); ok {
				caller = source.info.Defs[fn.Name]
				callerName = fn.Name.Name
			}
			directCallees := make(map[*ast.Ident]bool)
			ast.Inspect(decl, func(node ast.Node) bool {
				switch node := node.(type) {
				case *ast.CallExpr:
					callee := calledIdent(node)
					if callee == nil || !targets[source.info.Uses[callee]] {
						break
					}
					directCallees[callee] = true
					surface, ok := registered[caller]
					if !ok {
						violations = append(violations, fmt.Errorf("%s: %s calls %s; register the caller and its command in the output golden test", source.positions.Position(node.Pos()), callerName, callee.Name))
						break
					}
					seen[caller] = true
					if index >= len(node.Args) {
						violations = append(violations, fmt.Errorf("%s: %s must pass output argument %d explicitly", source.positions.Position(node.Pos()), callee.Name, index+1))
						break
					}
					arg := ast.Unparen(node.Args[index])
					arguments = append(arguments, OutputArgument{surface, arg, source.info.TypeOf(arg), source.positions.Position(arg.Pos())})
				case *ast.Ident:
					if targets[source.info.Uses[node]] && !directCallees[node] {
						violations = append(violations, fmt.Errorf("%s: %s uses %s as a function value; call the writer directly from a registered caller", source.positions.Position(node.Pos()), callerName, node.Name))
					}
				}
				return true
			})
		}
	}
	for _, name := range names {
		if !seen[source.pkg.Scope().Lookup(name)] {
			violations = append(violations, fmt.Errorf("%s: registered caller has no output writer call", name))
		}
	}
	return arguments, errors.Join(violations...)
}

func calledIdent(call *ast.CallExpr) *ast.Ident {
	switch callee := ast.Unparen(call.Fun).(type) {
	case *ast.Ident:
		return callee
	case *ast.SelectorExpr:
		return callee.Sel
	default:
		return nil
	}
}
