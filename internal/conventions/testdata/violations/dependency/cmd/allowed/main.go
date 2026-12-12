package main

import (
	"os"

	_ "github.com/ryotapoi/somniloq/internal/core/deep"
	_ "github.com/ryotapoi/somniloq/internal/ingest_extra"
)

func main() {
	_ = os.Remove("example")
}
