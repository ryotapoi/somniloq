package clean

import (
	"testing"
	"time"
)

type local struct{ Local *time.Location }

func (local) Setenv(string, string) {}

func TestParallelWithoutGlobalMutation(t *testing.T) {
	timeNow := func() string { return "" }
	timeNow = func() string { return time.Local.String() }
	_ = timeNow()
	var clock local
	clock.Local = time.UTC
	clock.Setenv("ignored", "")
	t.Parallel()
}
