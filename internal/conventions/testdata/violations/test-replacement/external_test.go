package replacement_test

import (
	"testing"

	replacement "github.com/ryotapoi/somniloq/internal/conventions/testdata/violations/test-replacement"
)

func TestReplaceClock(t *testing.T) {
	old := replacement.ReplaceClock
	t.Cleanup(func() { replacement.ReplaceClock = old })
	replacement.ReplaceClock = func() string { return "test" }
}
