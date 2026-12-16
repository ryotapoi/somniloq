package clean

import "os"

func unused() {
	_ = os.Chdir(".")
}

func prepareChange() {
	_ = func() {
		unused()
		_ = os.Setenv("TEST_PROCESS_STATE", "value")
	}
}
