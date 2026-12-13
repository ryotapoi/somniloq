package replacement

import "testing"

var timeNow = func() string { return "old" }

func TestClockAndParallel(t *testing.T) {
	old := timeNow
	t.Cleanup(func() { timeNow = old })
	timeNow = func() string { return "new" }
	t.Parallel()
}
