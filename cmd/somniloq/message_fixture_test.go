package main

import (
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
	writer *core.DB
}

func newFixtureDB(t *testing.T) *fixtureDB {
	t.Helper()
	path := filepath.Join(t.TempDir(), "history.db")
	db, err := core.OpenDB(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return &fixtureDB{path: path, writer: db}
}

func (db *fixtureDB) exec(query string, args ...any) error {
	tx, err := db.writer.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(query, args...); err != nil {
		return err
	}
	return tx.Commit()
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

func readFixtureSnapshot[T any](path string, read func(*core.Snapshot) (T, error)) (T, error) {
	var result T
	db, err := core.OpenDBRead(path)
	if err != nil {
		return result, err
	}
	defer db.Close()
	err = db.ReadSnapshot(func(snapshot *core.Snapshot) error {
		var err error
		result, err = read(snapshot)
		return err
	})
	return result, err
}

func readFixtureSession(path string, inputID int64, source core.Source, id string) (*core.SessionRow, error) {
	return readFixtureSnapshot(path, func(s *core.Snapshot) (*core.SessionRow, error) {
		return s.GetSession(inputID, source, id)
	})
}

func readFixtureMessages(path string, inputID int64, source core.Source, id string) ([]core.MessageRow, error) {
	return readFixtureSnapshot(path, func(s *core.Snapshot) ([]core.MessageRow, error) {
		session := core.SessionRow{InputID: inputID, Source: source, Identity: fixtureIdentity(id)}
		return s.GetSessionMessagesFiltered(session, core.MessageFilter{}, nil, 0)
	})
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
