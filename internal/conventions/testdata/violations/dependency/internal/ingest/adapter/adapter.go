package adapter

import (
	system "os"

	_ "github.com/ryotapoi/somniloq/internal/core/deep"
)

func Write() error {
	return system.WriteFile("example", nil, 0o600)
}
