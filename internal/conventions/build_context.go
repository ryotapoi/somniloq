package conventions

import (
	"fmt"
	"go/ast"
	"go/build"
	"go/build/constraint"
	"io"
	"maps"
	"os/exec"
	"slices"
	"strings"
)

func fileBuildContext(dir, name string, file *ast.File) (build.Context, bool, error) {
	native, err := nativeBuildContext(dir)
	if err != nil {
		return native, false, err
	}
	return matchingFileBuildContext(native, dir, name, file, "")
}

func nativeBuildContext(dir string) (build.Context, error) {
	native := build.Default
	cmd := exec.Command("go", "env", "GOFLAGS")
	cmd.Dir = dir
	flags, err := cmd.Output()
	if err != nil {
		return native, fmt.Errorf("go env GOFLAGS: %w", err)
	}
	native.BuildTags = goFlagTags(string(flags))
	return native, nil
}

func matchingFileBuildContext(native build.Context, dir, name string, file *ast.File, onlyOS string) (build.Context, bool, error) {
	match, err := native.MatchFile(dir, name)
	if err != nil || match {
		return native, false, err
	}

	expr, err := buildConstraint(file)
	if err != nil {
		return native, false, err
	}
	output, err := exec.Command("go", "tool", "dist", "list").Output()
	if err != nil {
		return native, false, fmt.Errorf("go tool dist list: %w", err)
	}
	platforms := strings.Fields(string(output))
	fixedTags := map[string]bool{"cgo": true, "unix": true, "gc": true, "gccgo": true, "boringcrypto": true}
	for _, platform := range platforms {
		goos, goarch, _ := strings.Cut(platform, "/")
		fixedTags[goos], fixedTags[goarch] = true, true
	}

	stem := strings.TrimSuffix(strings.TrimSuffix(name, ".go"), "_test")
	rank := func(platform string) int {
		goos, goarch, _ := strings.Cut(platform, "/")
		score := 0
		if strings.HasSuffix(stem, "_"+goos) || strings.HasSuffix(stem, "_"+goos+"_"+goarch) {
			score -= 2
		}
		if goarch == native.GOARCH {
			score--
		}
		return score
	}
	slices.SortStableFunc(platforms, func(a, b string) int { return rank(a) - rank(b) })
	platforms = append([]string{native.GOOS + "/" + native.GOARCH}, platforms...)
	for _, allowTagRemoval := range []bool{false, true} {
		for _, platform := range platforms {
			context := native
			context.GOOS, context.GOARCH, _ = strings.Cut(platform, "/")
			if onlyOS != "" && context.GOOS != onlyOS {
				continue
			}
			if context.GOOS != native.GOOS || context.GOARCH != native.GOARCH {
				context.CgoEnabled = false
			}
			match, err := context.MatchFile(dir, name)
			if err != nil || match {
				return context, false, err
			}
			if expr == nil {
				continue
			}
			var tags []string
			solveBuildTags(context, expr, fixedTags, allowTagRemoval, func(selected []string) bool {
				candidate := context
				candidate.BuildTags = selected
				match, err = candidate.MatchFile(dir, name)
				if err != nil || match {
					tags = candidate.BuildTags
					return true
				}
				return false
			})
			if err != nil || match {
				context.BuildTags = tags
				return context, true, err
			}
		}
	}
	if onlyOS != "" {
		return build.Context{}, false, nil
	}
	return native, false, fmt.Errorf("%s: no Go build context selects the source file", name)
}

func goFlagTags(flags string) []string {
	var tags []string
	for flags = strings.TrimSpace(flags); flags != ""; flags = strings.TrimSpace(flags) {
		var field string
		if flags[0] == '"' || flags[0] == '\'' {
			field, flags, _ = strings.Cut(flags[1:], flags[:1])
		} else if i := strings.IndexAny(flags, " \t\r\n"); i >= 0 {
			field, flags = flags[:i], flags[i:]
		} else {
			field, flags = flags, ""
		}
		field = strings.TrimPrefix(field, "--")
		field = strings.TrimPrefix(field, "-")
		if value, ok := strings.CutPrefix(field, "tags="); ok {
			tags = strings.Fields(strings.NewReplacer(",", " ", "'", "").Replace(value))
		}
	}
	return tags
}

func buildConstraint(file *ast.File) (constraint.Expr, error) {
	var legacy constraint.Expr
	for _, group := range file.Comments {
		if group.Pos() > file.Package {
			break
		}
		for _, comment := range group.List {
			line := comment.Text
			if constraint.IsGoBuild(line) {
				return constraint.Parse(line)
			}
			if group != file.Doc && constraint.IsPlusBuild(line) {
				expr, err := constraint.Parse(line)
				if err != nil {
					return nil, err
				}
				if legacy == nil {
					legacy = expr
				} else {
					legacy = &constraint.AndExpr{X: legacy, Y: expr}
				}
			}
		}
	}
	return legacy, nil
}

func solveBuildTags(context build.Context, expr constraint.Expr, fixedTags map[string]bool, allowTagRemoval bool, accept func([]string) bool) {
	chosen := make(map[string]bool)
	fixed := func(tag string) bool {
		platform, _, _ := strings.Cut(tag, ".")
		return fixedTags[platform] || strings.HasPrefix(tag, "go1.") || strings.HasPrefix(tag, "goexperiment.")
	}
	choose := func(tag string, want bool, next func() bool) bool {
		if set, ok := chosen[tag]; ok {
			return set == want && next()
		}
		explicit := slices.Contains(context.BuildTags, tag)
		if explicit && !allowTagRemoval {
			return want && next()
		}
		if fixed(tag) {
			probe := context
			probe.BuildTags = nil
			probe.OpenFile = func(string) (io.ReadCloser, error) {
				return io.NopCloser(strings.NewReader("//go:build " + tag + "\n\npackage probe\n")), nil
			}
			set, err := probe.MatchFile(".", "probe.go")
			if err != nil || set || !explicit {
				return err == nil && set == want && next()
			}
		}
		chosen[tag] = want
		found := next()
		delete(chosen, tag)
		return found
	}
	satisfyConstraint(expr, true, choose, func() bool {
		tags := slices.DeleteFunc(slices.Clone(context.BuildTags), func(tag string) bool {
			set, constrained := chosen[tag]
			return constrained && !set
		})
		for _, tag := range slices.Sorted(maps.Keys(chosen)) {
			if chosen[tag] && !slices.Contains(context.BuildTags, tag) {
				tags = append(tags, tag)
			}
		}
		return accept(tags)
	})
}

func satisfyConstraint(expr constraint.Expr, want bool, choose func(string, bool, func() bool) bool, next func() bool) bool {
	switch expr := expr.(type) {
	case *constraint.TagExpr:
		return choose(expr.Tag, want, next)
	case *constraint.NotExpr:
		return satisfyConstraint(expr.X, !want, choose, next)
	case *constraint.AndExpr:
		if want {
			return satisfyConstraint(expr.X, want, choose, func() bool {
				return satisfyConstraint(expr.Y, want, choose, next)
			})
		}
		return satisfyConstraint(expr.X, want, choose, next) || satisfyConstraint(expr.Y, want, choose, next)
	case *constraint.OrExpr:
		if want {
			return satisfyConstraint(expr.X, want, choose, next) || satisfyConstraint(expr.Y, want, choose, next)
		}
		return satisfyConstraint(expr.X, want, choose, func() bool {
			return satisfyConstraint(expr.Y, want, choose, next)
		})
	}
	return false
}
