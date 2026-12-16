package conventions

import (
	"bytes"
	"encoding/json"
	"fmt"
	"go/ast"
	"go/build"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
)

type listedPackage struct {
	Dir            string
	ImportPath     string
	GoFiles        []string
	IgnoredGoFiles []string
	Export         string
	DepOnly        bool
	ForTest        string
	ImportMap      map[string]string
}

type packageList struct {
	packages []listedPackage
	exports  map[string]string
	sizes    types.Sizes
}

func listPackages(dir string, tests bool, patterns ...string) (packageList, error) {
	return listPackagesFor(dir, build.Default, false, tests, patterns...)
}

func listPackagesFor(dir string, context build.Context, overrideTags, tests bool, patterns ...string) (packageList, error) {
	args := []string{"list", "-buildvcs=false", "-deps", "-export", "-json"}
	if tests {
		args = append(args, "-test")
	}
	if overrideTags {
		args = append(args, "-tags="+strings.Join(context.BuildTags, ","))
	}
	cmd := exec.Command("go", append(args, patterns...)...)
	cmd.Dir = dir
	setCrossBuildEnv(cmd, context)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return packageList{}, fmt.Errorf("go list in %s: %w\n%s", dir, err, &stderr)
	}

	list := packageList{exports: make(map[string]string), sizes: types.SizesFor("gc", context.GOARCH)}
	decoder := json.NewDecoder(bytes.NewReader(out))
	for {
		var pkg listedPackage
		err := decoder.Decode(&pkg)
		if err == io.EOF {
			return list, nil
		}
		if err != nil {
			return packageList{}, err
		}
		list.exports[pkg.ImportPath] = pkg.Export
		if !pkg.DepOnly && !pkg.testBinary() {
			list.packages = append(list.packages, pkg)
		}
	}
}

func setCrossBuildEnv(cmd *exec.Cmd, context build.Context) {
	if context.GOOS != build.Default.GOOS || context.GOARCH != build.Default.GOARCH {
		cmd.Env = append(cmd.Environ(), "GOOS="+context.GOOS, "GOARCH="+context.GOARCH, "CGO_ENABLED=0")
	}
}

func (p listedPackage) testBinary() bool {
	return p.ForTest == "" && strings.HasSuffix(p.ImportPath, ".test") &&
		len(p.GoFiles) == 1 && filepath.IsAbs(p.GoFiles[0])
}

type typedSource struct {
	positions *token.FileSet
	files     []*ast.File
	pkg       *types.Package
	info      *types.Info
	importer  types.Importer
}

func (list packageList) load(pkg listedPackage) (typedSource, error) {
	positions := token.NewFileSet()
	var files []*ast.File
	for _, name := range pkg.GoFiles {
		file, err := parser.ParseFile(positions, filepath.Join(pkg.Dir, name), nil, parser.SkipObjectResolution)
		if err != nil {
			return typedSource{}, err
		}
		files = append(files, file)
	}
	imports := importer.ForCompiler(positions, "gc", func(path string) (io.ReadCloser, error) {
		if mapped := pkg.ImportMap[path]; mapped != "" {
			path = mapped
		}
		if export := list.exports[path]; export != "" {
			return os.Open(export)
		}
		return nil, fmt.Errorf("no export data for %s", path)
	})
	info := &types.Info{
		Types:      make(map[ast.Expr]types.TypeAndValue),
		Uses:       make(map[*ast.Ident]types.Object),
		Defs:       make(map[*ast.Ident]types.Object),
		Selections: make(map[*ast.SelectorExpr]*types.Selection),
	}
	path, _, _ := strings.Cut(pkg.ImportPath, " [")
	config := types.Config{Importer: imports, Sizes: list.sizes}
	checked, err := config.Check(path, positions, files, info)
	if err != nil {
		return typedSource{}, err
	}
	return typedSource{positions, files, checked, info, imports}, nil
}

func loadPackageFile(root, path string, file *ast.File) (typedSource, error) {
	dir, name := filepath.Join(root, filepath.Dir(path)), filepath.Base(path)
	context, overrideTags, err := fileBuildContext(dir, name, file)
	if err != nil {
		return typedSource{}, err
	}
	list, err := listPackagesFor(dir, context, overrideTags, strings.HasSuffix(path, "_test.go"), ".", "testing")
	if err != nil {
		return typedSource{}, err
	}
	for _, pkg := range list.packages {
		if pkg.Dir == dir && slices.Contains(pkg.GoFiles, name) {
			return list.load(pkg)
		}
	}
	return typedSource{}, fmt.Errorf("%s: go list did not select the source file", path)
}
