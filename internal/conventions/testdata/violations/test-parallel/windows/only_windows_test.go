package windows

import (
	"os"
	"testing"
)

func TestWindowsEnvironment(t *testing.T) {
	_ = os.Setenv("TEST_PROCESS_STATE", "value")
}

func TestWindowsParallel(t *testing.T) {
	t.Parallel()
}
