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

func readRollout(path, importedAt string, resolve ingest.RepoResolver, old *ingest.ImportState) (collector, FileReport, error) {
	file, err := os.Open(path)
	if err != nil {
		return collector{}, FileReport{}, err
	}
	defer file.Close()

	c := collector{}
	h := fileHandler{resolveRepoPath: resolve, importedAt: importedAt, path: path}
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
	size, err := ingest.ForEachLine(file, -1, func(line []byte) error {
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
		outcome, err := h.HandleLine(&c, line, failures)
		if err == nil && outcome.Outcome == ingest.LineUnparsed && line[len(line)-1] != '\n' {
			unfinishedTail = int64(len(line))
			if len(c.messages) == 0 && beforeCursor.Count+afterCursor.Count == 1 {
				awaitingTail = json.NewDecoder(bytes.NewReader(line)).Decode(new(json.RawMessage)) == io.ErrUnexpectedEOF
			}
		}
		return err
	})
	if err != nil {
		return collector{}, FileReport{}, err
	}

	if len(c.messages) > 0 {
		c.state = ingest.ImportState{
			JSONLPath: path, Source: ingest.SourceCodex, ImportedAt: importedAt,
			FileSize: size, LastOffset: size - unfinishedTail, ContentHash: hex.EncodeToString(digest.Sum(nil)),
		}
	}
	if c.meta == nil {
		c.meta = h.meta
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
	return c, FileReport{Path: path, Failures: failures, AwaitingTail: awaitingTail}, nil
}
