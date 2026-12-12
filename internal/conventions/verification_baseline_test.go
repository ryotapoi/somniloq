package conventions_test

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestVerificationBaseline(t *testing.T) {
	const fixture = "internal/core/testdata/revision2.sql"
	const violations = "testdata/violations/verify-baseline"
	for _, tc := range []struct {
		name, path, content, diagnostic string
	}{
		{name: "unchanged"},
		{name: "lower budget", path: commentBudgetPath, content: "internal/core/import.go\t1\n"},
		{name: "remove budget", path: commentBudgetPath},
		{name: "increase budget", path: commentBudgetPath, content: "comment-budget-increased.golden", diagnostic: "internal/core/import.go: comment budget increased from 2 to 3"},
		{name: "new budget entry", path: commentBudgetPath, content: "comment-budget-new-file.golden", diagnostic: "internal/core/new.go: comment budget increased from 0 to 1"},
		{name: "rewrite released fixture", path: fixture, content: "revision2.sql", diagnostic: fixture + " changed since VERIFY_BASE="},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := newVerificationRepo(t)
			writeVerificationFile(t, root, commentBudgetPath, "internal/core/import.go\t2\n")
			writeVerificationFile(t, root, fixture, "CREATE TABLE released_fixture (id INTEGER PRIMARY KEY);\n")
			runVerificationGit(t, root, "add", ".")
			runVerificationGit(t, root, "commit", "-m", "Baseline")
			base := runVerificationGit(t, root, "rev-parse", "HEAD")
			if tc.path != "" {
				content := tc.content
				if tc.diagnostic != "" {
					data, err := os.ReadFile(filepath.Join(violations, tc.content))
					if err != nil {
						t.Fatal(err)
					}
					content = string(data)
				}
				writeVerificationFile(t, root, tc.path, content)
			}
			code := 0
			if tc.diagnostic != "" {
				code = 1
			}
			checkVerificationScript(t, root, "verify-baseline.sh", base, "", code, tc.diagnostic)
			if tc.path != "" {
				runVerificationGit(t, root, "add", ".")
				runVerificationGit(t, root, "commit", "-m", tc.name)
				checkVerificationScript(t, root, "verify-baseline.sh", base, "", code, tc.diagnostic)
			}
		})
	}
}

func TestFormalVerificationSelection(t *testing.T) {
	const model = "specs/import-concurrency/ImportConcurrency.tla"
	const check = "specs/import-concurrency/check.sh"
	const candidate = "internal/core/import.go"
	for _, tc := range []struct {
		name, changed, movedTo, diagnostic string
		tlcStatus, want                    int
	}{
		{name: "unrelated", changed: "README.md", diagnostic: "Skipping TLC", tlcStatus: 91},
		{name: "model", changed: model, diagnostic: "Ran TLC fixture"},
		{name: "implementation", changed: candidate, diagnostic: "Ran TLC fixture"},
		{name: "source selection", changed: "internal/core/types.go", diagnostic: "Ran TLC fixture"},
		{name: "model failure", changed: model, diagnostic: "Ran TLC fixture", tlcStatus: 23, want: 23},
		{name: "moved out of scope", changed: candidate, movedTo: "archive/old.go", diagnostic: "Ran TLC fixture"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := newVerificationRepo(t)
			writeVerificationFile(t, root, candidate, "baseline\n")
			writeVerificationFile(t, root, check, "#!/bin/sh\nprintf 'Ran TLC fixture\\n'\nexit "+strconv.Itoa(tc.tlcStatus)+"\n")
			if err := os.Chmod(filepath.Join(root, check), 0o755); err != nil {
				t.Fatal(err)
			}
			runVerificationGit(t, root, "add", ".")
			runVerificationGit(t, root, "commit", "-m", "Baseline")
			base := runVerificationGit(t, root, "rev-parse", "HEAD")
			if tc.movedTo == "" {
				writeVerificationFile(t, root, tc.changed, "changed\n")
			} else {
				if err := os.MkdirAll(filepath.Dir(filepath.Join(root, tc.movedTo)), 0o755); err != nil {
					t.Fatal(err)
				}
				runVerificationGit(t, root, "mv", tc.changed, tc.movedTo)
			}
			runVerificationGit(t, root, "add", ".")
			runVerificationGit(t, root, "commit", "-m", tc.name)
			checkVerificationScript(t, root, "verify-formal.sh", base, "", tc.want, tc.diagnostic)
		})
	}
}

func TestVerificationRequiresBaseline(t *testing.T) {
	const zero = "0000000000000000000000000000000000000000"
	root := newVerificationRepo(t)
	writeVerificationFile(t, root, commentBudgetPath, "")
	runVerificationGit(t, root, "add", ".")
	runVerificationGit(t, root, "commit", "-m", "Baseline")
	for _, script := range []string{"verify-baseline.sh", "verify-formal.sh"} {
		t.Run(script, func(t *testing.T) {
			checkVerificationScript(t, root, script, "", "", 1, "Set VERIFY_BASE")
			checkVerificationScript(t, root, script, "missing-commit", "", 1, "Could not resolve VERIFY_BASE")
			checkVerificationScript(t, root, script, zero, "pull_request", 1, "Could not resolve VERIFY_BASE")
			checkVerificationScript(t, root, script, zero, "push", 1, "no merge base")
		})
	}
	runVerificationGit(t, root, "update-ref", "refs/remotes/origin/main", "HEAD")
	checkVerificationScript(t, root, "verify-baseline.sh", zero, "push", 0, "")
	checkVerificationScript(t, root, "verify-formal.sh", zero, "push", 0, "Skipping TLC")
}

func TestVerificationComparisonErrors(t *testing.T) {
	root := newVerificationRepo(t)
	runVerificationGit(t, root, "add", ".")
	runVerificationGit(t, root, "commit", "-m", "Baseline without budget")
	base := runVerificationGit(t, root, "rev-parse", "HEAD")
	writeVerificationFile(t, root, commentBudgetPath, "")
	checkVerificationScript(t, root, "verify-baseline.sh", base, "", 1, "Could not read "+commentBudgetPath)

	runVerificationGit(t, root, "symbolic-ref", "HEAD", "refs/heads/missing")
	checkVerificationScript(t, root, "verify-formal.sh", base, "", 1, "Could not compare HEAD with VERIFY_BASE=")
}

func newVerificationRepo(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	runVerificationGit(t, root, "init", "--quiet", "--template=")
	copyRepoFiles(t, root, "scripts/verification-base.sh", "scripts/verify-baseline.sh", "scripts/verify-formal.sh")
	return root
}

func runVerificationGit(t *testing.T, root string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-c", "user.name=Verification Test", "-c", "user.email=verify@example.com", "-c", "commit.gpgsign=false"}, args...)...)
	cmd.Dir = root
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func writeVerificationFile(t *testing.T, root, path, content string) {
	t.Helper()
	path = filepath.Join(root, path)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func checkVerificationScript(t *testing.T, root, script, base, event string, want int, diagnostic string) {
	t.Helper()
	cmd := exec.Command("bash", filepath.Join("scripts", script))
	cmd.Dir = root
	cmd.Env = append(os.Environ(), "VERIFY_BASE="+base, "GITHUB_EVENT_NAME="+event)
	out, err := cmd.CombinedOutput()
	code := 0
	if err != nil {
		var exit *exec.ExitError
		if !errors.As(err, &exit) {
			t.Fatal(err)
		}
		code = exit.ExitCode()
	}
	if code != want || !strings.Contains(string(out), diagnostic) {
		t.Fatalf("%s: want exit %d with %q, got exit %d\n%s", script, want, diagnostic, code, out)
	}
}
