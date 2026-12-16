package conventions

import (
	"fmt"
	"os/exec"
	"strings"
	"testing"
)

func TestCrossOSDependencies(t *testing.T) {
	if err := CheckCrossOSDependencies("../.."); err != nil {
		t.Fatal(err)
	}
}

func CheckCrossOSDependencies(root string) error {
	builds, err := crossOSBuilds(root, true, "cmd", "internal/ingest")
	if err != nil || len(builds) == 0 {
		return err
	}
	tool := exec.Command("go", "tool", "-modfile=tools/go.mod", "-n", "golangci-lint")
	tool.Dir = root
	executable, err := tool.Output()
	if err != nil {
		return fmt.Errorf("find host golangci-lint: %w", err)
	}
	for _, alternate := range builds {
		context := alternate.context
		tags := strings.Join(context.BuildTags, ",")
		if tags == "" {
			tags = " "
		}
		args := []string{"run", "--enable-only=depguard", "--tests=false", "--build-tags=" + tags}
		cmd := exec.Command(strings.TrimSpace(string(executable)), append(args, alternate.packages...)...)
		cmd.Dir = root
		setCrossBuildEnv(cmd, context)
		if output, err := cmd.CombinedOutput(); err != nil {
			return fmt.Errorf("golangci-lint %s/%s: %w\n%s", context.GOOS, context.GOARCH, err, output)
		}
	}
	return nil
}
