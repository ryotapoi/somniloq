package env_test

import "testing"

type unrelated struct{}

func (unrelated) Parallel() {}

func TestExternal(t *testing.T) {
	t.Parallel()
	unrelated{}.Parallel()
}
