package conventions

import (
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const modulePath = "github.com/ryotapoi/somniloq/"

func TestSourceTraitsUse(t *testing.T) {
	for _, violation := range checkSourceTraitsUse(t, "../..", "./internal/...", "./cmd/...") {
		t.Error(violation)
	}
}

func TestSourceTraitsUseViolations(t *testing.T) {
	got := checkSourceTraitsUse(t, ".", "./testdata/violations/source-traits/...")
	for i, diagnostic := range got {
		_, got[i], _ = strings.Cut(diagnostic, "fixture.go:")
	}
	want := []string{
		"9:6: use a source trait instead of comparing Source with a constant",
		"10:6: use a source trait instead of comparing Source with a constant",
		"12:7: use a source trait instead of comparing Source with a constant",
		"15:7: use a source trait instead of comparing Source with a constant",
		"16:7: use a source trait instead of comparing Source with a constant",
		"18:6: construct Source through ingest.ParseSourceID or ingest.ParseCLIName",
		"19:6: construct Source through ingest.ParseSourceID or ingest.ParseCLIName",
		"20:6: construct ImportSource through core.ParseImportSource",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("violations:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func checkSourceTraitsUse(t *testing.T, dir string, patterns ...string) []string {
	t.Helper()
	list, err := listPackages(dir, false, patterns...)
	if err != nil {
		t.Fatal(err)
	}
	var violations []string
	for _, pkg := range list.packages {
		source, err := list.load(pkg)
		if err != nil {
			t.Fatal(err)
		}
		for _, file := range source.files {
			violations = append(violations, source.sourceTraitsViolations(file)...)
		}
		for _, name := range pkg.IgnoredGoFiles {
			if strings.HasSuffix(name, "_test.go") {
				continue
			}
			path := filepath.Join(pkg.Dir, name)
			parsed, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ParseComments|parser.SkipObjectResolution)
			if err != nil {
				t.Fatal(err)
			}
			alternate, err := loadPackageFile(pkg.Dir, name, parsed)
			if err != nil {
				t.Fatal(err)
			}
			for _, file := range alternate.files {
				if alternate.positions.File(file.Pos()).Name() == path {
					violations = append(violations, alternate.sourceTraitsViolations(file)...)
				}
			}
		}
	}
	return violations
}

func (source typedSource) sourceTraitsViolations(file *ast.File) []string {
	var violations []string
	for _, decl := range file.Decls {
		fn, _ := decl.(*ast.FuncDecl)
		importConstructor := source.pkg.Path() == modulePath+"internal/core" &&
			fn != nil && fn.Recv == nil && fn.Name.Name == "ParseImportSource"
		ast.Inspect(decl, func(node ast.Node) bool {
			switch node := node.(type) {
			case *ast.BinaryExpr:
				switch node.Op {
				case token.EQL, token.NEQ, token.LSS, token.LEQ, token.GTR, token.GEQ:
					if source.comparesSourceConstant(node.X, node.Y) {
						violations = append(violations, source.sourceComparisonDiagnostic(node.Pos()))
					}
				}
			case *ast.SwitchStmt:
				if node.Tag != nil {
					for _, stmt := range node.Body.List {
						for _, expr := range stmt.(*ast.CaseClause).List {
							if source.comparesSourceConstant(node.Tag, expr) {
								violations = append(violations, source.sourceComparisonDiagnostic(expr.Pos()))
							}
						}
					}
				}
			case *ast.CallExpr:
				target := source.info.Types[node.Fun]
				if target.IsType() {
					var constructor string
					switch {
					case namedSourceType(target.Type, "internal/ingest", "Source"):
						constructor = "ingest.ParseSourceID or ingest.ParseCLIName"
					case !importConstructor && namedSourceType(target.Type, "internal/core", "ImportSource"):
						constructor = "core.ParseImportSource"
					}
					if constructor != "" {
						violations = append(violations, source.positions.Position(node.Pos()).String()+
							": construct "+types.Unalias(target.Type).(*types.Named).Obj().Name()+" through "+constructor)
					}
				}
			}
			return true
		})
	}
	return violations
}

func (source typedSource) comparesSourceConstant(x, y ast.Expr) bool {
	left, right := source.info.Types[x], source.info.Types[y]
	return namedSourceType(left.Type, "internal/ingest", "Source") && right.Value != nil ||
		namedSourceType(right.Type, "internal/ingest", "Source") && left.Value != nil
}

func (source typedSource) sourceComparisonDiagnostic(pos token.Pos) string {
	return source.positions.Position(pos).String() + ": use a source trait instead of comparing Source with a constant"
}

func namedSourceType(t types.Type, pkg, name string) bool {
	named, ok := types.Unalias(t).(*types.Named)
	return ok && named.Obj().Pkg() != nil && named.Obj().Pkg().Path() == modulePath+pkg && named.Obj().Name() == name
}
