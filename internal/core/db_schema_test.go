package core

import (
	"database/sql"
	"os"
	"path/filepath"
	"testing"
)

// Do not regenerate testdata/revision2.sql from the current schema: it is the
// shape that v0.15.0 through v0.16.0 wrote to user databases.
func TestOpenDB_OpensReleasedRevision2Database(t *testing.T) {
	released, err := os.ReadFile("testdata/revision2.sql")
	must(t, err)
	path := filepath.Join(t.TempDir(), "sessions.db")
	raw, err := sql.Open("sqlite", path)
	must(t, err)
	_, err = raw.Exec(string(released))
	must(t, err)
	must(t, raw.Close())

	db, err := OpenDBForImport(path)
	if err != nil {
		t.Fatalf("a database created by a released binary must open; change the schema by adding a revision and its upgrade: %v", err)
	}
	var revision int
	must(t, db.db.QueryRow(`PRAGMA user_version`).Scan(&revision))
	if revision != currentRevision {
		t.Fatalf("revision = %d, want %d", revision, currentRevision)
	}
	must(t, db.Close())
	db, err = OpenDBRead(path)
	must(t, err)
	must(t, db.Close())
}

func TestOpenDB_ReopenPreservesSchemaAndMessageRows(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sessions.db")
	db, err := OpenDB(path)
	must(t, err)
	inputID := testInput(t, db, SourceCodex)
	must(t, db.UpsertSession(inputID, SessionMeta{Source: SourceCodex, SessionID: "s1"}, "before"))
	message := NormalizedMessage{Source: SourceCodex, SessionID: "s1", UUID: "first", Role: "user", Content: "original", Timestamp: ""}
	must(t, db.InsertMessage(inputID, message))
	var beforeRowID, beforeVersion int
	must(t, db.db.QueryRow(`SELECT rowid FROM messages WHERE uuid='first'`).Scan(&beforeRowID))
	must(t, db.db.QueryRow(`PRAGMA schema_version`).Scan(&beforeVersion))
	var revision int
	must(t, db.db.QueryRow(`PRAGMA user_version`).Scan(&revision))
	if revision != currentRevision {
		t.Fatalf("revision = %d", revision)
	}
	must(t, db.Close())
	db, err = OpenDB(path)
	must(t, err)
	message.Content = "replacement"
	must(t, db.InsertMessage(inputID, message))
	var rowID, version int
	must(t, db.db.QueryRow(`SELECT rowid FROM messages WHERE uuid='first'`).Scan(&rowID))
	must(t, db.db.QueryRow(`PRAGMA schema_version`).Scan(&version))
	if rowID != beforeRowID || version != beforeVersion {
		t.Fatalf("row/schema changed: %d/%d", rowID, version)
	}
	messages, err := db.GetMessages(inputID, SourceCodex, "s1")
	must(t, err)
	if len(messages) != 1 || messages[0].Content != "original" {
		t.Fatalf("messages = %+v", messages)
	}
	must(t, db.Close())
}
