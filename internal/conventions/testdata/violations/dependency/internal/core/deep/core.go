package deep

import (
	_ "database/sql"
	"os"

	_ "github.com/ryotapoi/somniloq/internal/ingest/deep/child"
	_ "modernc.org/sqlite"
)

var Link = os.Link
