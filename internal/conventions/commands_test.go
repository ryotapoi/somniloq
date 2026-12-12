package conventions_test

import (
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestCLICommandsGoldenViolationFixture(t *testing.T) {
	dir := t.TempDir()
	root, err := filepath.Abs(repoRoot)
	if err != nil {
		t.Fatal(err)
	}
	source := filepath.Join(root, "internal/conventions/testdata/violations/cli-commands/extra.go.txt")
	destination := filepath.Join(root, "cmd/somniloq/extra_fixture.go")
	data, err := json.Marshal(struct{ Replace map[string]string }{map[string]string{destination: source}})
	if err != nil {
		t.Fatal(err)
	}
	overlay := filepath.Join(dir, "overlay.json")
	if err := os.WriteFile(overlay, data, 0o600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("go", "test", "-count=1", "-overlay="+overlay, "./cmd/somniloq", "-run", "^TestCLICommandsGolden$")
	cmd.Dir = root
	out, err := cmd.CombinedOutput()
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() != 1 {
		t.Fatalf("want CLI golden test exit 1, got %v\n%s", err, out)
	}
	golden, err := os.ReadFile(filepath.Join(root, "cmd/somniloq/testdata/commands.golden"))
	if err != nil {
		t.Fatal(err)
	}
	expected := append(strings.Split(strings.TrimSuffix(string(golden), "\n"), "\n"), "config extra", "extra")
	slices.Sort(expected)
	lines := strings.Split(string(out), "\n")
	for i := range lines {
		lines[i] = strings.TrimSpace(lines[i])
	}
	if !strings.Contains(string(out), "testdata/commands.golden differs") || !strings.Contains(strings.Join(lines, "\n"), "got:\n"+strings.Join(expected, "\n")+"\n") {
		t.Fatalf("want golden mismatch with flagless and nested commands, got:\n%s", out)
	}
}
