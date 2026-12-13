package scripts_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestHumanReview(t *testing.T) {
	repo := t.TempDir()
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = repo
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	write := func(path, text string) {
		t.Helper()
		path = filepath.Join(repo, path)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	remove := func(path string) {
		t.Helper()
		if err := os.Remove(filepath.Join(repo, path)); err != nil {
			t.Fatal(err)
		}
	}

	copyFile := func(from, to string) {
		t.Helper()
		content, err := os.ReadFile(from)
		if err != nil {
			t.Fatal(err)
		}
		write(to, string(content))
	}
	for _, path := range []string{"human-review.sh", "internal/skipdiff/main.go"} {
		copyFile(path, filepath.Join("scripts", path))
	}
	const conventions = "../internal/conventions"
	conventionSources, err := filepath.Glob(filepath.Join(conventions, "*.go"))
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range conventionSources {
		if !strings.HasSuffix(path, "_test.go") {
			copyFile(path, filepath.Join("internal/conventions", filepath.Base(path)))
		}
	}
	otherOS := "linux"
	if runtime.GOOS == otherOS {
		otherOS = "darwin"
	}
	platformTest := "pkg/platform_" + otherOS + "_test.go"
	copySkipFixtures := func(version string) {
		t.Helper()
		fixtures := filepath.Join(conventions, "testdata/violations/skip", version)
		for _, name := range []string{"integration_test.go", "suite.go", "tagged_suite.go", "unit_test.go"} {
			copyFile(filepath.Join(fixtures, name), filepath.Join("pkg", name))
		}
		copyFile(filepath.Join(fixtures, "skips_test.go.txt"), "pkg/skips_test.go")
		copyFile(filepath.Join(fixtures, "platform_test.go"), platformTest)
	}
	scriptPath := filepath.Join(repo, "scripts", "human-review.sh")
	if err := os.Chmod(scriptPath, 0o755); err != nil {
		t.Fatal(err)
	}

	git("init", "-q")
	write("go.mod", "module github.com/ryotapoi/somniloq\n\ngo 1.18\n")
	write(".golangci.yml", "version: '2'\n")
	write("tools/go.mod", "module example.com/old/tools\n")
	write("tools/old", "tool metadata\n")
	write("examples/skills/old.md", "skill\n")
	write("docs/enforced-rules.md", "| Rule | `pkg/old_test.go`, `pkg/shared_test.go` |\n")
	write("pkg/old_test.go", "package pkg\nvar old = 1\n")
	write("pkg/shared_test.go", "package pkg\nvar shared = 1\n")
	write("pkg/current_test.go", "package pkg\nvar current = 1\n")
	write("pkg/unlisted_test.go", "package pkg\nvar unlisted = 1\n")
	copySkipFixtures("before")
	write("pkg/deleted file_test.go", "package pkg\n\nimport \"testing\"\n\nfunc exerciseDeleted(b *testing.B) {\nb.SkipNow()\n}\n")
	write("pkg/suppressions.go", "package pkg\n\n//nolint:staticcheck // Old reason.\nvar changed = 1\n"+
		"var removed = 1 //nolint:staticcheck // Removed exception.\n"+
		"var directiveRaw = `\n//nolint:staticcheck // Old raw string.\n`\n"+
		"var directiveQuoted = \"//nolint:staticcheck // Old string.\"\n"+
		"/*\n//nolint:staticcheck // In a block comment.\n*/\n")
	write("old/platform_linux.go", "package old\n")
	git("add", ".")
	git("-c", "user.name=Test", "-c", "user.email=test@example.com", "-c", "commit.gpgsign=false", "commit", "-qm", "baseline")
	git("-c", "user.name=Test", "-c", "user.email=test@example.com", "-c", "commit.gpgsign=false", "commit", "--allow-empty", "-qm", "previous version")
	git("tag", "previous")
	git("branch", "not-a-tag")

	for _, args := range [][]string{nil, {"previous", "extra"}, {"missing"}, {"not-a-tag"}, {"previous~1"}} {
		if out, err := exec.Command(scriptPath, args...).CombinedOutput(); err == nil {
			t.Errorf("human-review %v unexpectedly succeeded:\n%s", args, out)
		}
	}
	if out, err := exec.Command(scriptPath, "previous").CombinedOutput(); err != nil || len(out) != 0 {
		t.Fatalf("unchanged report: %v\n%s", err, out)
	}

	write("go.mod", "module github.com/ryotapoi/somniloq\n\ngo 1.18\n\n// Current module metadata.\n")
	write(".golangci.yml", "version: '2'\nlinters: {}\n")
	write("tools/go.mod", "module example.com/current/tools\n")
	write("tools/go.sum", "tool checksums\n")
	remove("tools/old")
	write("fixtures/output.golden", "output\n")
	remove("examples/skills/old.md")
	write("examples/skills/new.md", "skill\n")
	write("docs/enforced-rules.md", "| Rule | `pkg/shared_test.go`, `pkg/current_test.go` |\n| Other | `pkg/shared_test.go` |\n\n`pkg/unlisted_test.go`\n")
	write("pkg/old_test.go", "package pkg\nvar old = 2\n")
	write("pkg/shared_test.go", "package pkg\nvar shared = 2\n")
	write("pkg/current_test.go", "package pkg\nvar current = 2\n")
	write("pkg/unlisted_test.go", "package pkg\nvar unlisted = 2\n")
	copySkipFixtures("after")
	write("pkg/suppressions.go", "package pkg\n\n//nolint:staticcheck // New reason.\nvar changed = 1\n"+
		"var removed = 1\nvar added = 1 //nolint:staticcheck // Added exception.\n"+
		"var directiveRaw = `\n//nolint:staticcheck // New raw string.\n`\n"+
		"var directiveQuoted = \"//nolint:staticcheck // New string.\"\n"+
		"/*\n//nolint:staticcheck // Still in a block comment.\n*/\n")
	remove("pkg/deleted file_test.go")
	remove("old/platform_linux.go")
	write("new/platform_darwin_arm64_test.go", "package new\n")
	write("testdata/fixture.go", "package testdata\n")
	write(".github/workflows/ci.yml", "workflow\n")
	write(".agents/skills/review/SKILL.md", "agent skill\n")
	write("scripts/check.sh", "check\n")
	write("specs/check.tla", "spec\n")
	git("add", ".agents", ".github", "examples/skills/new.md", "fixtures", "new", "scripts", "specs", "testdata", "tools/go.sum")
	write("untracked/ignored.go", "package untracked\n")

	want := `Surfaces
A	examples/skills/new.md
D	examples/skills/old.md
A	fixtures/output.golden
M	go.mod
- package old
+ package new
- OS file old/platform_linux.go
+ OS file new/platform_darwin_arm64_test.go
Checks
A	.agents/skills/review/SKILL.md
A	.github/workflows/ci.yml
M	.golangci.yml
M	docs/enforced-rules.md
M	pkg/current_test.go
M	pkg/old_test.go
M	pkg/shared_test.go
A	scripts/check.sh
A	specs/check.tla
M	tools/go.mod
A	tools/go.sum
D	tools/old
Exceptions
pkg/deleted file_test.go
-b.SkipNow()
pkg/integration_test.go
-	s.T().Skip("old integration fixture")
+	s.T().Skip("requires integration fixture")
` + platformTest + `
-	t.Skip("old platform fixture")
+	t.Skip("requires platform fixture")
pkg/skips_test.go
-	tb.Skip("old")
-	suite.T().Skip("removed")
+	tb.Skipf("new")
+	b.SkipNow()
pkg/suppressions.go
-//nolint:staticcheck // Old reason.
+//nolint:staticcheck // New reason.
-var removed = 1 //nolint:staticcheck // Removed exception.
+var added = 1 //nolint:staticcheck // Added exception.
pkg/unit_test.go
+	t.Skip("requires unit fixture")
`
	for name, flags := range map[string]string{
		"default":       "",
		"explicit tags": "-tags=integration",
		"other flags":   "-tags=integration,unrelated -mod=readonly",
	} {
		t.Run(name, func(t *testing.T) {
			cmd := exec.Command(scriptPath, "previous")
			cmd.Env = append(cmd.Environ(), "GOFLAGS="+flags)
			out, err := cmd.CombinedOutput()
			if err != nil || string(out) != want {
				t.Fatalf("human-review previous: %v\ngot:\n%s\nwant:\n%s", err, out, want)
			}
			t.Logf("%s", out)
		})
	}
}
