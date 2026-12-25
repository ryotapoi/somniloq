package main

import (
	"database/sql"
	"encoding/json"
	"path/filepath"
	"testing"

	"github.com/ryotapoi/somniloq/internal/core"
)

func insertOutlineMessage(t *testing.T, db *fixtureDB, sessionID, uuid, role, content, timestamp string, sidechain bool) {
	t.Helper()
	if err := db.insertMessage(testInputID(t, db,

		core.SourceClaudeCode), core.NormalizedMessage{
		UUID:        uuid,
		Number:      map[string]int{"u1": 1, "a1": 2, "s1": 3, "u2": 4}[uuid],
		Source:      core.SourceClaudeCode,
		SessionID:   sessionID,
		Role:        role,
		Content:     content,
		Timestamp:   timestamp,
		IsSidechain: sidechain,
	}); err != nil {
		t.Fatalf("InsertMessage(%s): %v", uuid, err)
	}
}

func newOutlineTestDB(t *testing.T) *fixtureDB {
	t.Helper()
	db := newFixtureDB(t)

	if err := db.insertSession(testInputID(t, db,
		core.SourceClaudeCode), core.SessionMeta{
		Source:    core.SourceClaudeCode,
		SessionID: "sess-1",
		CWD:       "/Users/test/proj",
		RepoPath:  "/Users/test/proj",
		StartedAt: "2026-03-28T15:00:00Z",
	}, "2026-03-28T15:00:00Z"); err != nil {
		t.Fatalf("UpsertSession: %v", err)
	}

	insertOutlineMessage(t, db, "sess-1", "u1", "user", "first question\nwith detail", "2026-03-28T15:00:00Z", false)
	insertOutlineMessage(t, db, "sess-1", "a1", "assistant", "answer one", "2026-03-28T15:01:00Z", false)
	insertOutlineMessage(t, db, "sess-1", "s1", "user", "sidechain prompt", "2026-03-28T15:02:00Z", true)
	insertOutlineMessage(t, db, "sess-1", "u2", "user", "\n\nsecond\tquestion after blank lines", "2026-03-28T15:03:00Z", false)
	return db
}

type fixtureDB struct {
	path   string
	writer *sql.DB
}

func newFixtureDB(t *testing.T) *fixtureDB {
	t.Helper()
	path := filepath.Join(t.TempDir(), "history.db")
	if _, err := importTestLogs(path, core.ImportOptions{Full: true}); err != nil {
		t.Fatal(err)
	}
	writer, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { writer.Close() })
	return &fixtureDB{path: path, writer: writer}
}

func (db *fixtureDB) exec(query string, args ...any) error {
	_, err := db.writer.Exec(query, args...)
	return err
}

func (db *fixtureDB) insertSession(inputID int64, meta core.SessionMeta, importedAt string) error {
	return db.exec(`INSERT INTO sessions(input_id,source,session_id,identity,parent_identity,cwd,repo_path,started_at,imported_at)
		VALUES(?,?,?,?,?,?,NULLIF(?, ''),?,?)`, inputID, meta.Source, meta.SessionID,
		fixtureIdentity(meta.SessionID), meta.ParentIdentity, meta.CWD, meta.RepoPath, meta.StartedAt, importedAt)
}

func (db *fixtureDB) insertMessage(inputID int64, msg core.NormalizedMessage) error {
	blocks := msg.Blocks
	if blocks == nil {
		blocks = []string{}
	}
	encodedBlocks, err := json.Marshal(blocks)
	if err != nil {
		return err
	}
	return db.exec(`INSERT INTO messages(input_id,source,session_id,identity,uuid,role,content,blocks_json,timestamp,number,is_sidechain)
		VALUES(?,?,?,?,?,?,?,?,?,?,?)`, inputID, msg.Source, msg.SessionID, fixtureIdentity(msg.SessionID),
		msg.UUID, msg.Role, msg.Content, string(encodedBlocks), msg.Timestamp, msg.Number, msg.IsSidechain)
}

func staticDB(db *fixtureDB) func() (*core.ReadDB, error) {
	return readTestDB(db.path)
}

func readTestDB(path string) func() (*core.ReadDB, error) {
	return func() (*core.ReadDB, error) { return core.OpenDBRead(path) }
}

func readSnapshot(t *testing.T, path string, read func(*core.Snapshot) error) {
	t.Helper()
	db, err := core.OpenDBRead(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := db.ReadSnapshot(read); err != nil {
		t.Fatal(err)
	}
}

func readSavedMessages(t *testing.T, path string, source core.Source, root, id string) []core.MessageRow {
	t.Helper()
	var messages []core.MessageRow
	readSnapshot(t, path, func(s *core.Snapshot) error {
		resolved, err := s.ResolveSession(rootREF(source, canonicalTestPath(t, root), id))
		if err != nil || resolved == nil {
			return err
		}
		messages, err = s.GetSessionMessagesFiltered(resolved.Self, core.MessageFilter{}, nil, 0)
		return err
	})
	return messages
}

func readSavedGroups(t *testing.T, path string) []core.SearchGroup {
	t.Helper()
	var groups []core.SearchGroup
	readSnapshot(t, path, func(s *core.Snapshot) error {
		var err error
		groups, err = s.SearchGroups(core.SearchCandidates{}, core.SessionFilter{}, nil, false, core.SearchTimeActive)
		return err
	})
	return groups
}

func importTestLogs(path string, opts core.ImportOptions) (*core.ImportResult, error) {
	lock, err := core.LockOperation(path)
	if err != nil {
		return nil, err
	}
	defer lock.Close()
	db, err := lock.OpenImportDB(opts.Full)
	if err != nil {
		return nil, err
	}
	defer db.Close()
	return core.Import(db, opts)
}
