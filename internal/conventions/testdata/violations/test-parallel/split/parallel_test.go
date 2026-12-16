//go:build !windows

package split

import "testing"

func TestOtherPlatformParallel(t *testing.T) {
	t.Parallel()
}
