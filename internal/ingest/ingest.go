package ingest

import (
	"bytes"
	"encoding/json"
	"strings"
)

type ImportState struct {
	JSONLPath   string
	Source      Source
	FileSize    int64
	LastOffset  int64
	ImportedAt  string
	ContentHash string
}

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

type NormalizedRecord struct {
	Session SessionMeta
	Message NormalizedMessage
}

type ImportTransaction interface {
	UpsertSession(meta SessionMeta) error
	InsertMessage(msg NormalizedMessage) error
	UpsertImportState(state ImportState) error
	Commit() error
	Rollback() error
}

type NewImportTransaction func() (ImportTransaction, error)

type RepoResolver func(cwd string) string

type Adapter interface {
	ScanFiles(rootDir string) (files []string, errs []error)
}

func Identity(parts ...string) string {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(parts)
	return strings.TrimSuffix(b.String(), "\n")
}
