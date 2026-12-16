package subtest

import (
	"testing"

	"github.com/ryotapoi/somniloq/internal/conventions/testdata/violations/test-entrypoints/shared"
)

func changeEnvironment(t *testing.T) {
	shared.ChangeEnvironment()
}

func TestParallel(t *testing.T) {
	t.Parallel()
}

func TestChangeEnvironment(t *testing.T) {
	t.Run("change environment", changeEnvironment)
}
