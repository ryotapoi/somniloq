package codex

import (
	"bytes"
	"encoding/json"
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

// ForImportPass shares repository lookups across per-owner body loads while
// keeping a later import free to observe repository changes.
func (a Adapter) ForImportPass() Adapter {
	a.resolveRepoPath = memoizeRepoResolver(a.resolveRepoPath)
	return a
}

func (a Adapter) ScanFiles(rootDir string) ([]string, []error) {
	return ingest.ScanFilesRecursive(rootDir, func(path string, isDir bool) bool {
		return isDir || strings.HasSuffix(path, ".jsonl")
	})
}

// fileHandler holds per-file state while building an owner group. Line numbers
// count every physical line (blank ones included) because message UUIDs are
// derived from file path + line number.
type fileHandler struct {
	resolveRepoPath ingest.RepoResolver
	path            string
	meta            *ingest.SessionMeta
	lineNumber      int
	historyStart    *int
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
	// A message arriving before session_meta is Ignored, not Unparsed: the line
	// parses fine, we just cannot attribute it to a session yet. Counting it as
	// unparsed would put a non-zero number on structurally valid rollouts and
	// drown out the real signal.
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
	meta, err := parseSessionMeta(rec)
	if err != nil {
		return err
	}
	if h.meta != nil {
		return nil
	}
	var payload SessionMetaPayload
	if err := json.Unmarshal(rec.Payload, &payload); err != nil {
		return err
	}
	meta.RepoPath = h.resolveRepoPath(meta.CWD)
	h.historyStart = payload.HistoryStart
	h.meta = meta
	return nil
}

// Cache both repository roots and failure fallbacks only for one processing
// pass. A later pass retries Git, so repository changes cannot leak across runs.
func memoizeRepoResolver(resolve ingest.RepoResolver) ingest.RepoResolver {
	paths := map[string]string{}
	return func(cwd string) string {
		if path, ok := paths[cwd]; ok {
			return path
		}
		path := resolve(cwd)
		paths[cwd] = path
		return path
	}
}
