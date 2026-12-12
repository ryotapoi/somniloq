package conventions_test

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestProductBuildGateViolationFixtures(t *testing.T) {
	cases := []struct {
		name    string
		modules []string
		step    string
		cause   string
		advice  string
	}{
		{
			name:    "tidy",
			modules: []string{"go.mod", "unused/go.mod"},
			step:    "go mod tidy -diff",
			cause:   "-require example.com/unused v0.0.0",
			advice:  "keep product module metadata in sync with its imports by running go mod tidy",
		},
		{
			name:    "cgo",
			modules: []string{"go.mod"},
			step:    "CGO_ENABLED=0 go build -o bin/somniloq ./cmd/somniloq",
			cause:   "build constraints exclude all Go files",
			advice:  "somniloq ships a cgo-free binary. Use pure-Go dependencies or provide a cgo-free implementation.",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			fixture := filepath.Join("testdata", "violations", "verify-"+tc.name)
			if err := os.CopyFS(dir, os.DirFS(fixture)); err != nil {
				t.Fatal(err)
			}
			for _, name := range tc.modules {
				path := filepath.Join(dir, name)
				if err := os.Rename(path+".txt", path); err != nil {
					t.Fatal(err)
				}
			}
			copyRepoFiles(t, dir, "scripts/verify.sh")
			cmd := exec.Command("bash", "scripts/verify.sh")
			cmd.Dir = dir
			cmd.Env = append(os.Environ(), "GOWORK=off")
			out, err := cmd.CombinedOutput()
			var exit *exec.ExitError
			if !errors.As(err, &exit) || exit.ExitCode() != 1 {
				t.Fatalf("verify: want exit 1 for %s, got %v\n%s", tc.step, err, out)
			}
			for _, text := range []string{"==> " + tc.step, tc.cause, tc.advice} {
				if !strings.Contains(string(out), text) {
					t.Errorf("verify: missing %q\n%s", text, out)
				}
			}
			if strings.Contains(string(out), "==> goimports -l") {
				t.Errorf("verify ran general checks after the product gate failed:\n%s", out)
			}
		})
	}
}
