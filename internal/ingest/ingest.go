package ingest

import (
	"bytes"
	"encoding/json"
	"strings"
)

// Source identifies the origin of normalized session log records.
type Source string

const (
	SourceClaudeCode  Source = "claude_code"
	SourceCodex       Source = "codex"
	SourceCursorAgent Source = "cursor_agent"
)

// Sources lists every supported source in display order.
var Sources = []Source{SourceClaudeCode, SourceCodex, SourceCursorAgent}

// CLIName is the spelling used in configuration files and --source flags.
func (s Source) CLIName() string {
	return strings.ReplaceAll(string(s), "_", "-")
}

func ParseCLIName(name string) (Source, bool) {
	for _, source := range Sources {
		if source.CLIName() == name {
			return source, true
		}
	}
	return "", false
}

// ImportState records the incremental import cursor for one JSONL file.
type ImportState struct {
	JSONLPath   string
	Source      Source
	FileSize    int64
	LastOffset  int64
	ImportedAt  string
	ContentHash string
}

// NormalizedMessage is a source-independent message row ready for persistence.
type NormalizedMessage struct {
	Identity    string
	UUID        string
	Source      Source
	ParentUUID  *string
	SessionID   string
	Role        string
	Content     string
	Blocks      []string
	Timestamp   string
	IsSidechain bool
	Number      int
	OriginPath  string
	OriginLine  int
	Membership  string
	PayloadID   string
}

// SessionMeta is a source-independent session row ready for persistence.
type SessionMeta struct {
	Source          Source
	Identity        string
	RootIdentity    string
	SessionID       string
	ParentSessionID string
	ParentIdentity  string
	CWD             string
	RepoPath        string
	GitBranch       string
	Version         string
	StartedAt       string
	EndedAt         string
}

// NormalizedRecord is one conversation record normalized into session and
// message data. Metadata-only records are handled by adapters because their
// meaning is source-specific.
type NormalizedRecord struct {
	Session SessionMeta
	Message NormalizedMessage
}

// ImportTransaction is the source-neutral persistence surface adapters need
// while processing one file. internal/core owns the SQLite implementation
// behind this interface.
type ImportTransaction interface {
	UpsertSession(meta SessionMeta, importedAt string) error
	InsertMessage(msg NormalizedMessage) error
	UpsertImportState(state ImportState) error
	Commit() error
	Rollback() error
}

// NewImportTransaction starts the transaction used to persist one file.
// ProcessJSONL owns when it is called and the resulting transaction's
// commit/rollback lifecycle.
type NewImportTransaction func() (ImportTransaction, error)

// RepoResolver resolves a session's working directory to its repository root.
// Contract: an empty cwd resolves to ""; a cwd whose root cannot be determined
// resolves to the cwd itself, never "" — persistence treats "" as missing
// (NULL), which would silently break per-project grouping.
type RepoResolver func(cwd string) string

// Adapter discovers one source's importable JSONL files.
type Adapter interface {
	// ScanFiles walks rootDir for importable JSONL files. Scan failures are
	// non-fatal: unreadable directories are skipped and reported in errs
	// alongside the files that could be discovered. A missing rootDir means
	// the source is unused and yields no files and no errors.
	ScanFiles(rootDir string) (files []string, errs []error)
}

// Identity encodes the source identity without HTML escaping or whitespace.
func Identity(parts ...string) string {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(parts)
	return strings.TrimSuffix(b.String(), "\n")
}
