//go:build isolation_fixture

package windows

import "testing"

func TestTaggedParallel(t *testing.T) {
	t.Parallel()
}
