package shared

import "os"

func ChangeEnvironment() {
	_ = os.Setenv("TEST_PROCESS_STATE", "value")
}
