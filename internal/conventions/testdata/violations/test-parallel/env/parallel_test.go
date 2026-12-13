package env

import "testing"

type embedded struct{ *testing.T }

func TestInternal(t *testing.T) {
	embedded{t}.Parallel()
}
