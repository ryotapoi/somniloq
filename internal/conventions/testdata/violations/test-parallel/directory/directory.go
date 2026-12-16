package directory

import "os"

func changeDirectory() {
	(func() {
		_ = os.Chdir(".")
	})()
}
