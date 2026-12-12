package adapter_test

import (
	_ "database/sql/driver"
	"os"

	_ "github.com/ryotapoi/somniloq/internal/core"
	_ "modernc.org/sqlite"
)

var WriteFile = os.WriteFile
