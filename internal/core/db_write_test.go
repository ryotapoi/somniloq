package core

import (
	"database/sql"
	"errors"
	"testing"

	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"
)

func TestUpsertSession_ChoosesInstantsAndPreservesUnknowns(t *testing.T) {
	db := testDB(t)
	upsert := func(startedAt, endedAt string) {
		t.Helper()
		if err := db.UpsertSession(testInput(t, db, SourceClaudeCode), SessionMeta{
			Source: SourceClaudeCode, SessionID: "instant-upsert", StartedAt: startedAt, EndedAt: endedAt,
		}, "2026-03-28T15:00:00Z"); err != nil {
			t.Fatalf("UpsertSession(%q, %q): %v", startedAt, endedAt, err)
		}
	}
	read := func() (string, string) {
		t.Helper()
		var startedAt, endedAt string
		if err := db.db.QueryRow("SELECT started_at, ended_at FROM sessions WHERE session_id='instant-upsert'").Scan(&startedAt, &endedAt); err != nil {
			t.Fatalf("read session endpoints: %v", err)
		}
		return startedAt, endedAt
	}

	upsert("2026-03-28T08:30:00Z", "2026-03-28T09:00:00Z")
	upsert("2026-03-28T10:00:00+02:00", "2026-03-28T10:30:00+02:00")
	if startedAt, endedAt := read(); startedAt != "2026-03-28T10:00:00+02:00" || endedAt != "2026-03-28T09:00:00Z" {
		t.Fatalf("after earlier offset values: started_at=%q ended_at=%q", startedAt, endedAt)
	}
	upsert("2026-03-28T08:00:00.5Z", "2026-03-28T11:00:00.5+02:00")
	if startedAt, endedAt := read(); startedAt != "2026-03-28T10:00:00+02:00" || endedAt != "2026-03-28T11:00:00.5+02:00" {
		t.Fatalf("after later offset/fraction values: started_at=%q ended_at=%q", startedAt, endedAt)
	}
	upsert("", "")
	if startedAt, endedAt := read(); startedAt != "2026-03-28T10:00:00+02:00" || endedAt != "2026-03-28T11:00:00.5+02:00" {
		t.Fatalf("empty values erased known endpoints: started_at=%q ended_at=%q", startedAt, endedAt)
	}

	for _, sessionID := range []string{"empty-endpoints", "null-endpoints"} {
		if err := db.UpsertSession(testInput(t, db, SourceClaudeCode), SessionMeta{Source: SourceClaudeCode, SessionID: sessionID}, "2026-03-28T15:00:00Z"); err != nil {
			t.Fatalf("insert %s: %v", sessionID, err)
		}
	}
	if _, err := db.db.Exec("UPDATE sessions SET started_at = NULL, ended_at = NULL WHERE session_id='null-endpoints'"); err != nil {
		t.Fatalf("set null endpoints: %v", err)
	}
	for _, sessionID := range []string{"empty-endpoints", "null-endpoints"} {
		if err := db.UpsertSession(testInput(t, db, SourceClaudeCode), SessionMeta{Source: SourceClaudeCode, SessionID: sessionID}, "2026-03-28T15:01:00Z"); err != nil {
			t.Fatalf("empty update for %s: %v", sessionID, err)
		}
	}
	var nullStart, nullEnd sql.NullString
	if err := db.db.QueryRow("SELECT started_at, ended_at FROM sessions WHERE session_id='null-endpoints'").Scan(&nullStart, &nullEnd); err != nil {
		t.Fatalf("read null endpoints after empty update: %v", err)
	}
	if nullStart.Valid || nullEnd.Valid {
		t.Fatalf("unknown NULL endpoints were replaced with values: %+v, %+v", nullStart, nullEnd)
	}

	for _, sessionID := range []string{"empty-endpoints", "null-endpoints"} {
		if err := db.UpsertSession(testInput(t, db, SourceClaudeCode), SessionMeta{Source: SourceClaudeCode, SessionID: sessionID, StartedAt: "2026-03-28T08:00:00.1Z", EndedAt: "2026-03-28T09:00:00.100+01:00"}, "2026-03-28T15:02:00Z"); err != nil {
			t.Fatalf("fill endpoints for %s: %v", sessionID, err)
		}
		var startedAt, endedAt string
		if err := db.db.QueryRow("SELECT started_at, ended_at FROM sessions WHERE session_id=?", sessionID).Scan(&startedAt, &endedAt); err != nil {
			t.Fatalf("read filled endpoints for %s: %v", sessionID, err)
		}
		if startedAt != "2026-03-28T08:00:00.1Z" || endedAt != "2026-03-28T09:00:00.100+01:00" {
			t.Errorf("filled endpoints for %s = %q, %q", sessionID, startedAt, endedAt)
		}
	}
}

func TestUpsertSession_RepoPath_EmptyDoesNotOverwrite(t *testing.T) {
	db := testDB(t)

	if err := db.UpsertSession(testInput(t, db, SourceClaudeCode), SessionMeta{Source: SourceClaudeCode, SessionID: "s1", RepoPath: "/Users/test/proj"}, "2026-03-28T15:00:00Z"); err != nil {
		t.Fatalf("first UpsertSession failed: %v", err)
	}
	if err := db.UpsertSession(testInput(t, db, SourceClaudeCode), SessionMeta{Source: SourceClaudeCode, SessionID: "s1", RepoPath: ""}, "2026-03-28T15:01:00Z"); err != nil {
		t.Fatalf("second UpsertSession failed: %v", err)
	}

	var repoPath string
	if err := db.db.QueryRow("SELECT repo_path FROM sessions WHERE session_id='s1'").Scan(&repoPath); err != nil {
		t.Fatalf("SELECT failed: %v", err)
	}
	if repoPath != "/Users/test/proj" {
		t.Errorf("repo_path should not be overwritten by empty value: got %q", repoPath)
	}
}

func TestImportTxInsertMessageRejectsInvalidMembership(t *testing.T) {
	db := testDB(t)
	inputID := testInput(t, db, SourceClaudeCode)
	tx, err := db.Begin()
	must(t, err)
	defer tx.Rollback()
	writer := importTx{tx: tx, inputID: inputID, importedAt: "2026-03-28T15:00:00Z"}
	must(t, writer.UpsertSession(SessionMeta{Source: SourceClaudeCode, SessionID: "s1"}))

	err = writer.InsertMessage(NormalizedMessage{
		Source:     SourceClaudeCode,
		UUID:       "m1",
		SessionID:  "s1",
		Role:       "user",
		Content:    "hello",
		Timestamp:  "2026-03-28T14:00:00Z",
		Membership: "invalid",
	})
	var constraint *sqlite.Error
	if !errors.As(err, &constraint) || constraint.Code() != sqlite3.SQLITE_CONSTRAINT_CHECK {
		t.Fatalf("InsertMessage with invalid membership = %v, want SQLite CHECK constraint error", err)
	}
}
