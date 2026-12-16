//go:build darwin || windows

package windows

import "testing"

func TestAMD64Parallel(t *testing.T) {
	t.Parallel()
}
