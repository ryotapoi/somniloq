package core

import (
	"io"
	"os"
	"os/exec"
	"strings"
)

const worktreePathFragment = "/.claude/worktrees/"

func ResolveRepoPath(cwd string) string {
	if cwd == "" {
		return ""
	}
	if i := strings.Index(cwd, worktreePathFragment); i >= 0 {
		if i == 0 {
			return "/"
		}
		return cwd[:i]
	}
	env := make([]string, 0, len(os.Environ()))
	for _, entry := range os.Environ() {
		if !strings.HasPrefix(entry, "GIT_") {
			env = append(env, entry)
		}
	}
	gitOutput := func(args ...string) (string, error) {
		cmd := exec.Command("git", append([]string{"-C", cwd}, args...)...)
		cmd.Env = env
		cmd.Stderr = io.Discard
		out, err := cmd.Output()
		return string(out), err
	}
	out, err := gitOutput("rev-parse", "--show-toplevel")
	if err != nil {
		return cwd
	}
	root := strings.TrimSuffix(out, "\n")
	gitDir, err := gitOutput("rev-parse", "--path-format=absolute", "--git-dir")
	if err != nil {
		return root
	}
	commonDir, err := gitOutput("rev-parse", "--path-format=absolute", "--git-common-dir")
	if err != nil {
		return root
	}
	if strings.TrimSuffix(gitDir, "\n") == strings.TrimSuffix(commonDir, "\n") {
		return root
	}
	out, err = gitOutput("worktree", "list", "--porcelain", "-z")
	if err != nil {
		return root
	}
	first, _, _ := strings.Cut(out, "\x00")
	if main, ok := strings.CutPrefix(first, "worktree "); ok {
		return main
	}
	return root
}
