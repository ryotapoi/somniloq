package ingest

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
)

type SnapshotFailures struct {
	Count       int
	Diagnostics ProcessResult
	start       int64
}

func NewSnapshotFailures(data []byte, old *ImportState) SnapshotFailures {
	start := int64(0)
	if old != nil && int64(len(data)) >= old.FileSize {
		sum := sha256.Sum256(data[:old.FileSize])
		if hex.EncodeToString(sum[:]) == old.ContentHash {
			start = old.LastOffset
			if start > 0 && start == old.FileSize && data[start-1] != '\n' {
				start = int64(bytes.LastIndexByte(data[:start], '\n') + 1)
			}
		}
	}
	return SnapshotFailures{start: start}
}

func (f *SnapshotFailures) Add(offset int64, diagnostic func() error) {
	f.Count++
	if offset < f.start {
		return
	}
	f.Diagnostics.UnparsedLines++
	if len(f.Diagnostics.UnparsedDiagnostics) < MaxUnparsedDiagnostics {
		f.Diagnostics.UnparsedDiagnostics = append(f.Diagnostics.UnparsedDiagnostics, diagnostic())
	}
}
