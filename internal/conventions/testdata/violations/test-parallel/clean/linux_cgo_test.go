//go:build linux && cgo

package clean

import "testing"

func TestLinuxCGOParallel(t *testing.T) {
	t.Parallel()
}
