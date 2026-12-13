package conventions

import (
	"go/ast"
	"go/build"
	"go/token"
	"go/types"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

func TestTestIsolation(t *testing.T) {
	violations := checkTestIsolation(t, "../..", "./...")
	for _, violation := range slices.Concat(violations.parallel, violations.assignments) {
		t.Error(violation)
	}
}

func TestProcessStatePrecludesParallelTestsViolations(t *testing.T) {
	common := []string{"clock_test.go:11", "clock_test.go:12", "external_test.go:10", "parallel_test.go:8"}
	for _, tc := range []struct {
		goos string
		want []string
	}{
		{"linux", append(slices.Clone(common), "umask_test.go:13")},
		{"windows", common},
	} {
		t.Run(tc.goos, func(t *testing.T) {
			context := build.Default
			context.GOOS, context.GOARCH = tc.goos, "amd64"
			list, err := listPackagesFor(".", context, false, true, "./testdata/violations/test-parallel/...")
			if err != nil {
				t.Fatal(err)
			}
			got := inspectTestIsolation(t, list).parallel
			if !slices.Equal(diagnosticLocations(got), tc.want) {
				t.Fatalf("violations = %v, want locations %v", got, tc.want)
			}
		})
	}
}

func TestTestReplacementAssignmentsStayInTestsViolations(t *testing.T) {
	got := checkTestIsolation(t, ".", "./testdata/violations/test-replacement/...").assignments
	want := []string{"production.go:9"}
	if !slices.Equal(diagnosticLocations(got), want) {
		t.Fatalf("violations = %v, want locations %v", got, want)
	}
}

func diagnosticLocations(violations []string) []string {
	locations := make([]string, 0, len(violations))
	for _, violation := range violations {
		location, _, _ := strings.Cut(filepath.Base(violation), " ")
		locations = append(locations, location)
	}
	slices.Sort(locations)
	return locations
}

type isolationViolations struct {
	parallel    []string
	assignments []string
}

type testProcess struct {
	changesState bool
	parallel     []string
	writes       []variableWrite
}

type variableWrite struct {
	variable packageVariable
	location string
	inTest   bool
}

type packageVariable struct {
	path string
	name string
}

func checkTestIsolation(t *testing.T, dir string, patterns ...string) isolationViolations {
	t.Helper()
	list, err := listPackages(dir, true, patterns...)
	if err != nil {
		t.Fatal(err)
	}
	return inspectTestIsolation(t, list)
}

func inspectTestIsolation(t *testing.T, list packageList) isolationViolations {
	t.Helper()
	processes := make(map[string]*testProcess)
	augmented := make(map[string]bool)
	for _, pkg := range list.packages {
		if pkg.ForTest != "" {
			path, _, _ := strings.Cut(pkg.ImportPath, " [")
			augmented[pkg.ForTest] = augmented[pkg.ForTest] || path == pkg.ForTest
		}
	}
	for _, pkg := range list.packages {
		if pkg.ForTest == "" && augmented[pkg.ImportPath] {
			continue
		}
		source, err := list.load(pkg)
		if err != nil {
			t.Fatal(err)
		}
		path := pkg.ForTest
		if path == "" {
			path = pkg.ImportPath
		}
		if processes[path] == nil {
			processes[path] = &testProcess{}
		}
		source.checkTestProcess(processes[path])
	}
	replacements := map[packageVariable]bool{{modulePath + "internal/core", "timeNow"}: true}
	for _, process := range processes {
		for _, write := range process.writes {
			if write.inTest {
				replacements[write.variable] = true
				process.changesState = true
			}
		}
	}
	var violations isolationViolations
	for _, process := range processes {
		for _, write := range process.writes {
			if replacements[write.variable] && !write.inTest {
				violations.assignments = append(violations.assignments,
					write.location+" assign test replacement "+write.variable.name+" only in _test.go files")
			}
		}
		if process.changesState {
			violations.parallel = append(violations.parallel, process.parallel...)
		}
	}
	slices.Sort(violations.parallel)
	slices.Sort(violations.assignments)
	return violations
}

func (source typedSource) checkTestProcess(process *testProcess) {
	for _, file := range source.files {
		inTest := strings.HasSuffix(source.positions.Position(file.Pos()).Filename, "_test.go")
		for node := range ast.Preorder(file) {
			switch node := node.(type) {
			case *ast.Ident:
				if !inTest {
					continue
				}
				isParallel, mutates := testProcessOperation(source.info.Uses[node])
				if isParallel {
					process.parallel = append(process.parallel, source.isolationLocation(node.Pos())+
						" testing.T.Parallel conflicts with tests that change process-wide state in this test binary")
				}
				process.changesState = process.changesState || mutates
			case *ast.AssignStmt:
				for _, lhs := range node.Lhs {
					variable, ok := source.assignedObject(lhs).(*types.Var)
					if !ok || variable.Pkg() == nil || variable.Parent() != variable.Pkg().Scope() {
						continue
					}
					if variable.Pkg().Path() == "time" && variable.Name() == "Local" {
						process.changesState = process.changesState || inTest
					}
					if _, ok := variable.Type().Underlying().(*types.Signature); ok {
						process.writes = append(process.writes, variableWrite{
							variable: packageVariable{variable.Pkg().Path(), variable.Name()},
							location: source.isolationLocation(lhs.Pos()),
							inTest:   inTest,
						})
					}
				}
			}
		}
	}
}

func (source typedSource) assignedObject(expr ast.Expr) types.Object {
	switch expr := ast.Unparen(expr).(type) {
	case *ast.Ident:
		return source.info.Uses[expr]
	case *ast.SelectorExpr:
		return source.info.Uses[expr.Sel]
	}
	return nil
}

func (source typedSource) isolationLocation(pos token.Pos) string {
	position := source.positions.Position(pos)
	return position.Filename + ":" + strconv.Itoa(position.Line)
}

func testProcessOperation(obj types.Object) (parallel, mutates bool) {
	fn, ok := obj.(*types.Func)
	if !ok || fn.Pkg() == nil {
		return false, false
	}
	if receiver := fn.Signature().Recv(); receiver != nil {
		if fn.Pkg().Path() != "testing" {
			return false, false
		}
		pointer, ok := types.Unalias(receiver.Type()).(*types.Pointer)
		if !ok {
			return false, false
		}
		named, ok := types.Unalias(pointer.Elem()).(*types.Named)
		if !ok {
			return false, false
		}
		switch named.Obj().Name() {
		case "T":
			return fn.Name() == "Parallel", fn.Name() == "Setenv" || fn.Name() == "Chdir"
		case "B", "F", "common":
			return false, fn.Name() == "Setenv" || fn.Name() == "Chdir"
		}
		return false, false
	}
	switch fn.Pkg().Path() {
	case "os":
		return false, fn.Name() == "Setenv" || fn.Name() == "Unsetenv" || fn.Name() == "Clearenv" || fn.Name() == "Chdir"
	case "syscall", "golang.org/x/sys/unix":
		return false, fn.Name() == "Umask"
	}
	return false, false
}
