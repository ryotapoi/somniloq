package pkg

import "testing"

func TestPlatform(t *testing.T) {
	t.Skip("requires platform fixture")
	unrelated{}.Skip("fake platform skip")
}
