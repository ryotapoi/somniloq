//go:build !integration

package pkg

import "testing"

func TestUnit(t *testing.T) {
	t.Skip("requires unit fixture")
}
