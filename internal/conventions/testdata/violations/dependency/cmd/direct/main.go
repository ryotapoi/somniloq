package main

import (
	_ "database/sql"
	_ "database/sql/driver"

	_ "github.com/ryotapoi/somniloq/internal/ingest"
	_ "github.com/ryotapoi/somniloq/internal/ingest/deep/child"
	_ "modernc.org/sqlite"
	_ "modernc.org/sqlite/lib"
)

func main() {}
