package conventions

import (
	"go/ast"
	"go/build"
	"go/token"
	"go/types"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

func TestTestIsolation(t *testing.T) {
	violations := checkTestIsolation(t, "../..", ".")
	for _, violation := range slices.Concat(violations.parallel, violations.assignments) {
		t.Error(violation)
	}
}

func TestProcessStatePrecludesParallelTestsViolations(t *testing.T) {
	common := []string{
		"clock_test.go:11", "clock_test.go:12", "directory_test.go:10", "external_test.go:10",
		"helper_parallel_test.go:6", "parallel_test.go:8",
	}
	for _, tc := range []struct {
		goos string
		want []string
	}{
		{"linux", append(slices.Clone(common), "umask_test.go:13")},
		{"windows", append(slices.Clone(common), "only_windows_test.go:13", "parallel_amd64_test.go:8")},
	} {
		t.Run(tc.goos, func(t *testing.T) {
			context := build.Default
			context.GOOS, context.GOARCH = tc.goos, "amd64"
			list, err := listPackagesFor(".", context, false, true, "./testdata/violations/test-parallel/...")
			if err != nil {
				t.Fatal(err)
			}
			got := inspectTestIsolation(t, list).parallel
			slices.Sort(tc.want)
			if !slices.Equal(diagnosticLocations(got), tc.want) {
				t.Fatalf("violations = %v, want locations %v", got, tc.want)
			}
		})
	}
}

func TestTestIsolationFindsHelpersAndWindowsTests(t *testing.T) {
	got := checkTestIsolation(t, ".", "./testdata/violations/test-parallel")
	want := []string{
		"clock_test.go:11", "clock_test.go:12", "directory_test.go:10", "external_test.go:10",
		"helper_parallel_test.go:6", "only_windows_test.go:13", "parallel_amd64_test.go:8", "parallel_test.go:8",
		"tagged_windows_test.go:8",
	}
	unix, err := build.Default.MatchFile("testdata/violations/test-parallel/umask", "umask_test.go")
	if err != nil {
		t.Fatal(err)
	}
	if unix {
		want = append(want, "umask_test.go:13")
	}
	if !slices.Equal(diagnosticLocations(got.parallel), want) {
		t.Fatalf("violations = %v, want locations %v", got.parallel, want)
	}
}

func TestTestIsolationFindsModuleRootHelper(t *testing.T) {
	dir := t.TempDir()
	if err := os.CopyFS(dir, os.DirFS("testdata/violations/test-parallel/directory")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module "+strings.TrimSuffix(modulePath, "/")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	got := checkTestIsolation(t, dir, ".").parallel
	want := []string{"directory_test.go:10"}
	if !slices.Equal(diagnosticLocations(got), want) {
		t.Fatalf("violations = %v, want locations %v", got, want)
	}
}

func TestTestIsolationFollowsTestEntryPoints(t *testing.T) {
	got := checkTestIsolation(t, ".", "./testdata/violations/test-entrypoints").parallel
	want := []string{"called_test.go:14", "subtest_test.go:14"}
	if !slices.Equal(diagnosticLocations(got), want) {
		t.Fatalf("violations = %v, want locations %v", got, want)
	}
}

func TestTestReplacementAssignmentsStayInTestsViolations(t *testing.T) {
	got := checkTestIsolation(t, ".", "./testdata/violations/test-replacement").assignments
	want := []string{"callback.go:5", "production.go:9"}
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
	state    processState
	parallel []string
	writes   []variableWrite
}

type processState struct {
	mutates bool
	calls   []string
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

func checkTestIsolation(t *testing.T, dir, directory string) isolationViolations {
	t.Helper()
	pattern := directory + "/..."
	list, err := listPackages(dir, true, pattern)
	if err != nil {
		t.Fatal(err)
	}
	violations := inspectTestIsolation(t, list)
	native, err := nativeBuildContext(dir)
	if err != nil {
		t.Fatal(err)
	}
	windows := native
	windows.GOOS, windows.GOARCH, windows.CgoEnabled = "windows", "amd64", false
	var contexts []build.Context
	if !sameBuildContext(native, windows) {
		contexts = append(contexts, windows)
	}
	builds, err := alternateBuilds(dir, windows, true, true, windows.GOOS, directory)
	if err != nil {
		t.Fatal(err)
	}
	for _, alternate := range builds {
		if !sameBuildContext(alternate.context, native) {
			contexts = append(contexts, alternate.context)
		}
	}
	for _, context := range contexts {
		list, err := listPackagesFor(dir, context, true, true, pattern)
		if err != nil {
			t.Fatalf("%s/%s: %v", context.GOOS, context.GOARCH, err)
		}
		other := inspectTestIsolation(t, list)
		violations.parallel = append(violations.parallel, other.parallel...)
		violations.assignments = append(violations.assignments, other.assignments...)
	}
	slices.Sort(violations.parallel)
	slices.Sort(violations.assignments)
	violations.parallel = slices.Compact(violations.parallel)
	violations.assignments = slices.Compact(violations.assignments)
	return violations
}

func inspectTestIsolation(t *testing.T, list packageList) isolationViolations {
	t.Helper()
	processes := make(map[string]*testProcess)
	functions := make(map[string]processState)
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
		source.checkTestProcess(processes[path], functions)
	}
	replacements := map[packageVariable]bool{{modulePath + "internal/core", "timeNow"}: true}
	for _, process := range processes {
		for _, write := range process.writes {
			if write.inTest {
				replacements[write.variable] = true
				process.state.mutates = true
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
		if len(process.parallel) > 0 && process.state.reachesMutation(functions, make(map[string]bool)) {
			violations.parallel = append(violations.parallel, process.parallel...)
		}
	}
	return violations
}

func (state processState) reachesMutation(functions map[string]processState, seen map[string]bool) bool {
	if state.mutates {
		return true
	}
	for _, call := range state.calls {
		if !seen[call] {
			seen[call] = true
			if functions[call].reachesMutation(functions, seen) {
				return true
			}
		}
	}
	return false
}

func (source typedSource) checkTestProcess(process *testProcess, functions map[string]processState) {
	for _, file := range source.files {
		inTest := strings.HasSuffix(source.positions.Position(file.Pos()).Filename, "_test.go")
		for _, decl := range file.Decls {
			var local processState
			source.inspectIsolationDecl(decl, process, &local, inTest)
			fn, isFunction := decl.(*ast.FuncDecl)
			if isFunction && (inTest || local.mutates || len(local.calls) > 0) {
				if name := moduleFunctionName(source.info.Defs[fn.Name]); name != "" {
					functions[name] = local
				}
			}
			if inTest {
				process.state.mutates = process.state.mutates || local.mutates
				if !isFunction || isTestEntryPoint(fn) {
					process.state.calls = append(process.state.calls, local.calls...)
				}
			}
		}
	}
}

func isTestEntryPoint(fn *ast.FuncDecl) bool {
	name := fn.Name.Name
	return fn.Recv == nil && (name == "init" || strings.HasPrefix(name, "Test") ||
		strings.HasPrefix(name, "Benchmark") || strings.HasPrefix(name, "Fuzz") || strings.HasPrefix(name, "Example"))
}

func (source typedSource) inspectIsolationDecl(decl ast.Decl, process *testProcess, state *processState, inTest bool) {
	var uncalledLiteral *ast.FuncLit
	ast.PreorderStack(decl, nil, func(node ast.Node, parents []ast.Node) bool {
		if uncalledLiteral != nil && !slices.Contains(parents, ast.Node(uncalledLiteral)) {
			uncalledLiteral = nil
		}
		switch node := node.(type) {
		case *ast.FuncLit:
			if !inTest && uncalledLiteral == nil && !immediatelyCalled(node, parents) {
				uncalledLiteral = node
			}
		case *ast.CallExpr:
			if inTest || uncalledLiteral != nil {
				return true
			}
			expr := ast.Unparen(node.Fun)
			switch instantiation := expr.(type) {
			case *ast.IndexExpr:
				expr = instantiation.X
			case *ast.IndexListExpr:
				expr = instantiation.X
			}
			callee := source.usedObject(expr)
			if name := moduleFunctionName(callee); name != "" {
				state.calls = append(state.calls, name)
			}
			_, mutates := testProcessOperation(callee)
			state.mutates = state.mutates || mutates
		case *ast.Ident:
			if !inTest {
				return true
			}
			obj := source.info.Uses[node]
			if name := moduleFunctionName(obj); name != "" {
				state.calls = append(state.calls, name)
			}
			parallel, mutates := testProcessOperation(obj)
			if parallel {
				process.parallel = append(process.parallel, source.isolationLocation(node.Pos())+
					" testing.T.Parallel conflicts with tests that change process-wide state in this test binary")
			}
			state.mutates = state.mutates || mutates
		case *ast.AssignStmt:
			for _, lhs := range node.Lhs {
				variable, ok := source.usedObject(lhs).(*types.Var)
				if !ok || variable.Pkg() == nil || variable.Parent() != variable.Pkg().Scope() {
					continue
				}
				if uncalledLiteral == nil && variable.Pkg().Path() == "time" && variable.Name() == "Local" {
					state.mutates = true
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
		return true
	})
}

func immediatelyCalled(literal *ast.FuncLit, parents []ast.Node) bool {
	for _, parent := range slices.Backward(parents) {
		switch parent := parent.(type) {
		case *ast.ParenExpr:
			continue
		case *ast.CallExpr:
			return ast.Unparen(parent.Fun) == literal
		default:
			return false
		}
	}
	return false
}

func moduleFunctionName(obj types.Object) string {
	if fn, ok := obj.(*types.Func); ok && fn.Pkg() != nil && strings.HasPrefix(fn.Pkg().Path()+"/", modulePath) {
		return fn.Origin().FullName()
	}
	return ""
}

func (source typedSource) usedObject(expr ast.Expr) types.Object {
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
