package called

import (
	"testing"

	"github.com/ryotapoi/somniloq/internal/conventions/testdata/violations/test-entrypoints/shared"
)

func changeEnvironment() {
	shared.ChangeEnvironment()
}

func TestParallel(t *testing.T) {
	t.Parallel()
}

func TestChangeEnvironment(t *testing.T) {
	changeEnvironment()
}
