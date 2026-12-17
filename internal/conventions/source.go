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
	"strings"
)

type listedPackage struct {
	Dir        string
	ImportPath string
	GoFiles    []string
	Export     string
	DepOnly    bool
	ForTest    string
	ImportMap  map[string]string
}

type packageList struct {
	packages []listedPackage
	exports  map[string]string
	sizes    types.Sizes
}

func listPackages(dir string, tests bool, patterns ...string) (packageList, error) {
	args := []string{"list", "-buildvcs=false", "-deps", "-export", "-json"}
	if tests {
		args = append(args, "-test")
	}
	cmd := exec.Command("go", append(args, patterns...)...)
	cmd.Dir = dir
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return packageList{}, fmt.Errorf("go list in %s: %w\n%s", dir, err, &stderr)
	}

	list := packageList{exports: make(map[string]string), sizes: types.SizesFor("gc", build.Default.GOARCH)}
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

func (p listedPackage) testBinary() bool {
	return p.ForTest == "" && strings.HasSuffix(p.ImportPath, ".test") &&
		len(p.GoFiles) == 1 && filepath.IsAbs(p.GoFiles[0])
}

type typedSource struct {
	positions *token.FileSet
	files     []*ast.File
	pkg       *types.Package
	info      *types.Info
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
	return typedSource{positions, files, checked, info}, nil
}
