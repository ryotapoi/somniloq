package env

import "testing"

func TestEnvironment(t *testing.T) {
	t.Setenv("TEST_PROCESS_STATE", "value")
}
