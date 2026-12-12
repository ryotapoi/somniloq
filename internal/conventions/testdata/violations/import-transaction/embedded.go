package violation

import "github.com/ryotapoi/somniloq/internal/ingest"

type cursorWrites interface {
	LastCursorBodyNumber(sessionID string) (int, error)
}

type ImportTransaction interface {
	ingest.ImportTransaction
	cursorWrites
}
