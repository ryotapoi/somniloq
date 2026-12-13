//go:build unix

package umask

import (
	"syscall"
	"testing"
)

func TestUmaskAndParallel(t *testing.T) {
	mask := syscall.Umask(0)
	t.Cleanup(func() { syscall.Umask(mask) })
	t.Parallel()
}
