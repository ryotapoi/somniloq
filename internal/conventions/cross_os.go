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

func crossOSBuilds(root string, recursive bool, directories ...string) ([]crossOSBuild, error) {
	native, err := nativeBuildContext(root)
	if err != nil {
		return nil, err
	}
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
			if ignored || filepath.Ext(name) != ".go" || strings.HasSuffix(name, "_test.go") {
				return nil
			}
			dir := filepath.Dir(path)
			match, err := native.MatchFile(dir, name)
			if err != nil || match {
				return err
			}
			file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.PackageClauseOnly|parser.ParseComments|parser.SkipObjectResolution)
			if err != nil {
				return err
			}
			context, _, err := matchingFileBuildContext(native, dir, name, file)
			if err != nil || context.GOOS == native.GOOS {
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
				other := candidate.context
				return other.GOOS == context.GOOS && other.GOARCH == context.GOARCH && slices.Equal(other.BuildTags, context.BuildTags)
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
