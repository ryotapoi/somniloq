package codex

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"os"

	"github.com/ryotapoi/somniloq/internal/ingest"
)

type rolloutSnapshot struct {
	meta     *ingest.SessionMeta
	messages []ingest.NormalizedMessage
	state    ingest.ImportState
}

func readRollout(path string, prefixSize int64, old *ingest.ImportState) (rolloutSnapshot, FileReport, rolloutVersion, error) {
	file, err := os.Open(path)
	if err != nil {
		return rolloutSnapshot{}, FileReport{}, rolloutVersion{}, err
	}
	defer file.Close()

	var reader io.Reader = file
	if prefixSize >= 0 {
		reader = io.LimitReader(file, prefixSize)
	}
	var messages []ingest.NormalizedMessage
	h := fileHandler{path: path}
	var beforeCursor, afterCursor ingest.SnapshotFailures
	var offset, unfinishedTail int64
	var awaitingTail bool
	digest := sha256.New()
	var reportFrom int64
	var prefixMatches bool
	if old != nil {
		reportFrom = old.LastOffset
		if old.FileSize == 0 {
			prefixMatches = hex.EncodeToString(digest.Sum(nil)) == old.ContentHash
		}
	}
	size, err := ingest.ForEachLine(reader, -1, func(line []byte) error {
		raw := line
		if old != nil {
			prefixBytes := old.FileSize - offset
			if prefixBytes > 0 && prefixBytes <= int64(len(line)) {
				digest.Write(line[:prefixBytes])
				prefixMatches = hex.EncodeToString(digest.Sum(nil)) == old.ContentHash
				if reportFrom == old.FileSize && line[prefixBytes-1] != '\n' {
					reportFrom = offset
				}
				raw = line[prefixBytes:]
			}
		}
		digest.Write(raw)

		failures := &afterCursor
		if offset < reportFrom {
			failures = &beforeCursor
		}
		offset += int64(len(line))
		message, malformed := h.HandleLine(line, failures)
		if message != nil {
			messages = append(messages, *message)
		}
		if malformed && line[len(line)-1] != '\n' {
			unfinishedTail = int64(len(line))
			if len(messages) == 0 && beforeCursor.Count+afterCursor.Count == 1 {
				awaitingTail = json.NewDecoder(bytes.NewReader(line)).Decode(new(json.RawMessage)) == io.ErrUnexpectedEOF
			}
		}
		return nil
	})
	if err != nil {
		return rolloutSnapshot{}, FileReport{}, rolloutVersion{}, err
	}

	version := rolloutVersion{size: size, hash: hex.EncodeToString(digest.Sum(nil))}
	snapshot := rolloutSnapshot{meta: h.meta, messages: messages}
	if len(messages) > 0 {
		snapshot.state = ingest.ImportState{
			JSONLPath: path, Source: ingest.SourceCodex,
			FileSize: size, LastOffset: size - unfinishedTail, ContentHash: version.hash,
		}
	}
	failures := afterCursor
	failures.Count += beforeCursor.Count
	if beforeCursor.Count > 0 {
		failures.First = beforeCursor.First
		if !prefixMatches {
			failures.Diagnostics.UnparsedLines = failures.Count
			historical := beforeCursor.Diagnostics.UnparsedDiagnostics
			recent := afterCursor.Diagnostics.UnparsedDiagnostics
			remaining := ingest.MaxUnparsedDiagnostics - len(historical)
			failures.Diagnostics.UnparsedDiagnostics = append(historical, recent[:min(remaining, len(recent))]...)
		}
	}
	return snapshot, FileReport{Path: path, Failures: failures, AwaitingTail: awaitingTail}, version, nil
}
