package clock

import (
	"testing"
	clock "time"
)

func TestClockAndParallel(t *testing.T) {
	old := clock.Local
	t.Cleanup(func() { clock.Local = old })
	clock.Local = clock.UTC
	t.Parallel()
}
