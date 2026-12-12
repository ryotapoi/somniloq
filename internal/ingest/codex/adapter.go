package codex

import (
	"bytes"
	"fmt"
	"strings"

	"github.com/ryotapoi/somniloq/internal/ingest"
)

type Adapter struct {
	resolveRepoPath ingest.RepoResolver
}

func NewAdapter(resolveRepoPath ingest.RepoResolver) Adapter {
	return Adapter{resolveRepoPath: resolveRepoPath}
}

func (a Adapter) ScanFiles(rootDir string) ([]string, []error) {
	return ingest.ScanFilesRecursive(rootDir, func(path string, isDir bool) bool {
		return isDir || strings.HasSuffix(path, ".jsonl")
	})
}

type fileHandler struct {
	path         string
	meta         *ingest.SessionMeta
	lineNumber   int
	historyStart *int
}

func (h *fileHandler) HandleLine(line []byte, failures *ingest.SnapshotFailures) (message *ingest.NormalizedMessage, malformed bool) {
	h.lineNumber++
	trimmed := bytes.TrimSpace(line)
	if len(trimmed) == 0 {
		return nil, false
	}
	rec, err := ParseRecord(trimmed)
	if err != nil {
		return h.unparsed(failures, err)
	}

	if rec.Type == "session_meta" {
		if err := h.applySessionMeta(rec); err != nil {
			return h.unparsed(failures, err)
		}
		return nil, false
	}

	if rec.Type != "response_item" {
		return nil, false
	}
	payload, err := parseResponseItem(rec)
	if err != nil {
		return h.unparsed(failures, err)
	}
	if !isConversationMessage(payload) || h.meta == nil {
		return nil, false
	}

	normalized, err := normalizeMessage(rec, payload, h.meta.SessionID, h.path, h.lineNumber)
	if err != nil {
		return h.unparsed(failures, err)
	}
	if strings.TrimSpace(normalized.Content) == "" {
		return nil, false
	}
	if h.historyStart != nil {
		if rec.Ordinal == nil {
			normalized.Membership = "unresolved"
		} else if *rec.Ordinal < *h.historyStart {
			normalized.Membership = "context"
		}
	}
	return normalized, false
}

func (h *fileHandler) unparsed(failures *ingest.SnapshotFailures, err error) (*ingest.NormalizedMessage, bool) {
	failures.Add(0, func() error {
		return &ParseFailure{path: h.path, Line: h.lineNumber, cause: err}
	})
	return nil, true
}

type ParseFailure struct {
	path  string
	Line  int
	cause error
}

func (f *ParseFailure) Error() string {
	return fmt.Sprintf("%s:%d: %v", f.path, f.Line, f.cause)
}

func (f *ParseFailure) Unwrap() error { return f.cause }

func (h *fileHandler) applySessionMeta(rec *RawRecord) error {
	meta, historyStart, err := parseSessionMeta(rec)
	if err != nil {
		return err
	}
	if h.meta != nil {
		return nil
	}
	h.historyStart = historyStart
	h.meta = meta
	return nil
}
