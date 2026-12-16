package conventions

import (
	"go/build"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
)

type crossOSBuild struct {
	context  build.Context
	packages []string
}

func sameBuildContext(first, second build.Context) bool {
	return first.GOOS == second.GOOS && first.GOARCH == second.GOARCH && slices.Equal(first.BuildTags, second.BuildTags)
}

func crossOSBuilds(root string, recursive bool, directories ...string) ([]crossOSBuild, error) {
	native, err := nativeBuildContext(root)
	if err != nil {
		return nil, err
	}
	return alternateBuilds(root, native, recursive, false, "", directories...)
}

func alternateBuilds(root string, base build.Context, recursive, tests bool, onlyOS string, directories ...string) ([]crossOSBuild, error) {
	var builds []crossOSBuild
	for _, directory := range directories {
		start := filepath.Join(root, directory)
		err := filepath.WalkDir(start, func(path string, entry fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			name := entry.Name()
			ignored := strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_")
			if entry.IsDir() {
				if path != start && (!recursive || ignored || name == "testdata" || name == "vendor") {
					return filepath.SkipDir
				}
				return nil
			}
			if ignored || filepath.Ext(name) != ".go" || (!tests && strings.HasSuffix(name, "_test.go")) {
				return nil
			}
			dir := filepath.Dir(path)
			match, err := base.MatchFile(dir, name)
			if err != nil || match {
				return err
			}
			file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.PackageClauseOnly|parser.ParseComments|parser.SkipObjectResolution)
			if err != nil {
				return err
			}
			context, _, err := matchingFileBuildContext(base, dir, name, file, onlyOS)
			if err != nil || context.GOOS == "" || (onlyOS == "" && context.GOOS == base.GOOS) || sameBuildContext(context, base) {
				return err
			}
			relativeDir, err := filepath.Rel(root, dir)
			if err != nil {
				return err
			}
			pattern := "."
			if relativeDir != "." {
				pattern = "./" + filepath.ToSlash(relativeDir)
			}
			index := slices.IndexFunc(builds, func(candidate crossOSBuild) bool {
				return sameBuildContext(candidate.context, context)
			})
			if index < 0 {
				builds = append(builds, crossOSBuild{context: context, packages: []string{pattern}})
			} else if !slices.Contains(builds[index].packages, pattern) {
				builds[index].packages = append(builds[index].packages, pattern)
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	return builds, nil
}
