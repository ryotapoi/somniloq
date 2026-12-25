package core

import (
	"testing"
	"time"
)

func TestTimedMessagePageReadsOnlySelectedPayloads(t *testing.T) {
	db := testDB(t)
	inputID := testInput(t, db, SourceCodex)
	session := SessionRow{InputID: inputID, Source: SourceCodex, Identity: rootIdentity("timed")}
	must(t, db.UpsertSession(inputID, SessionMeta{Source: SourceCodex, SessionID: "timed"}, "now"))
	stamps := []string{
		"9999-12-31T23:59:59.999999998Z",
		"9999-12-31T23:59:59.999999999Z",
		"9999-12-31T23:59:00-00:01",
		"9999-12-31T23:59:00.000000001-00:01",
	}
	for i, stamp := range stamps {
		must(t, db.InsertMessage(inputID, NormalizedMessage{
			Source: SourceCodex, SessionID: "timed", UUID: stamp, Timestamp: stamp,
			Role: "user", Number: i + 1, Content: "message", Blocks: []string{"message"},
		}))
	}
	_, err := db.db.Exec(`UPDATE messages SET blocks_json = '[' WHERE number <> 2`)
	must(t, err)
	since, err := time.Parse(time.RFC3339Nano, stamps[1])
	must(t, err)
	until, err := time.Parse(time.RFC3339Nano, stamps[3])
	must(t, err)

	filter := MessageFilter{Since: &since, Until: &until}
	count, err := db.CountSessionMessages(session, filter)
	must(t, err)
	if count != 2 {
		t.Fatalf("count = %d, want 2", count)
	}
	limit := 1
	rows, err := db.GetSessionMessagesFiltered(session, filter, &limit, 0)
	must(t, err)
	if len(rows) != 1 || rows[0].Number != 2 || rows[0].Timestamp != stamps[1] ||
		rows[0].Content != "message" || len(rows[0].Blocks) != 1 || rows[0].Blocks[0] != "message" {
		t.Fatalf("page = %+v, want original message 2", rows)
	}
	if _, err := db.GetSessionMessagesFiltered(session, filter, &limit, 1); err == nil {
		t.Fatal("selected invalid blocks did not fail")
	}
	until = until.Add(-time.Nanosecond)
	rows, err = db.GetSessionMessagesFiltered(session, filter, nil, 0)
	must(t, err)
	if len(rows) != 1 || rows[0].Number != 2 {
		t.Fatalf("date range = %+v, want only message 2", rows)
	}
}

func TestMessagesWithoutNumberUseRowidAndPreserveRawTimestamp(t *testing.T) {
	db := testDB(t)
	must(t, db.UpsertSession(testInput(t, db, SourceClaudeCode), SessionMeta{Source: SourceClaudeCode, SessionID: "instant-order"}, "2026-03-28T15:00:00Z"))
	for _, message := range []NormalizedMessage{
		{Source: SourceClaudeCode, UUID: "latest", SessionID: "instant-order", Role: "assistant", Content: "latest", Timestamp: "2026-03-28T08:00:00.2Z"},
		{Source: SourceClaudeCode, UUID: "tie-first", SessionID: "instant-order", Role: "user", Content: "tie first", Timestamp: "2026-03-28T09:00:00.100+01:00"},
		{Source: SourceClaudeCode, UUID: "tie-second", SessionID: "instant-order", Role: "user", Content: "tie second", Timestamp: "2026-03-28T08:00:00.1Z"},
		{Source: SourceClaudeCode, UUID: "earliest", SessionID: "instant-order", Role: "user", Content: "earliest", Timestamp: "2026-03-28T10:00:00+02:00"},
	} {
		must(t, db.InsertMessage(testInput(t, db, message.Source), message))
	}

	messages, err := db.GetMessages(testInput(t, db, SourceClaudeCode), SourceClaudeCode, "instant-order")
	if err != nil {
		t.Fatalf("GetMessages: %v", err)
	}
	want := []string{"latest", "tie-first", "tie-second", "earliest"}
	if len(messages) != len(want) {
		t.Fatalf("GetMessages rows = %d, want %d", len(messages), len(want))
	}
	for i, uuid := range want {
		if messages[i].UUID != uuid {
			t.Errorf("GetMessages[%d].UUID = %q, want %q", i, messages[i].UUID, uuid)
		}
	}
	if messages[0].Role != "assistant" || messages[0].Content != "latest" || messages[0].Timestamp != "2026-03-28T08:00:00.2Z" || messages[3].Role != "user" {
		t.Errorf("message fields = %+v, want raw role/content/timestamp", messages)
	}
	if messages[1].Timestamp != "2026-03-28T09:00:00.100+01:00" || messages[2].Timestamp != "2026-03-28T08:00:00.1Z" {
		t.Errorf("equal-instant stored strings changed: %q, %q", messages[1].Timestamp, messages[2].Timestamp)
	}

}

func TestGetMessages_IncludesOwnerSidechain(t *testing.T) {
	db := testDB(t)

	must(t, db.UpsertSession(testInput(t, db, SourceClaudeCode), SessionMeta{Source: SourceClaudeCode, SessionID: "s1", StartedAt: "2026-03-28T10:00:00Z"}, "2026-03-28T15:00:00Z"))
	must(t, db.InsertMessage(testInput(t, db, SourceClaudeCode), NormalizedMessage{Source: SourceClaudeCode, UUID: "m1", SessionID: "s1", Role: "user", Content: "hello", Timestamp: "2026-03-28T10:00:00Z"}))
	must(t, db.InsertMessage(testInput(t, db, SourceClaudeCode), NormalizedMessage{Source: SourceClaudeCode, UUID: "m2", SessionID: "s1", Role: "assistant", Content: "sidechain thought", Timestamp: "2026-03-28T10:00:30Z", IsSidechain: true}))
	must(t, db.InsertMessage(testInput(t, db, SourceClaudeCode), NormalizedMessage{Source: SourceClaudeCode, UUID: "m3", SessionID: "s1", Role: "assistant", Content: "visible reply", Timestamp: "2026-03-28T10:01:00Z"}))

	msgs, err := db.GetMessages(testInput(t, db, SourceClaudeCode), SourceClaudeCode, "s1")
	if err != nil {
		t.Fatalf("GetMessages failed: %v", err)
	}
	if len(msgs) != 3 {
		t.Fatalf("expected 3 messages, got %d", len(msgs))
	}
	if msgs[0].UUID != "m1" || msgs[1].UUID != "m2" || msgs[2].UUID != "m3" {
		t.Errorf("expected m1, m2 and m3 (owner sidechain included), got %s and %s", msgs[0].UUID, msgs[1].UUID)
	}
}

func TestGetMessages_ExcludesCursorAgentSidechain(t *testing.T) {
	db := testDB(t)
	inputID := testInput(t, db, SourceCursorAgent)
	must(t, db.UpsertSession(inputID, SessionMeta{Source: SourceCursorAgent, SessionID: "s1"}, "2026-03-28T15:00:00Z"))
	must(t, db.InsertMessage(inputID, NormalizedMessage{Source: SourceCursorAgent, UUID: "m1", SessionID: "s1", Role: "user", Content: "hello"}))
	must(t, db.InsertMessage(inputID, NormalizedMessage{Source: SourceCursorAgent, UUID: "m2", SessionID: "s1", Role: "assistant", Content: "sidechain", IsSidechain: true}))

	messages, err := db.GetMessages(inputID, SourceCursorAgent, "s1")
	must(t, err)
	if len(messages) != 1 || messages[0].UUID != "m1" {
		t.Fatalf("messages = %+v, want only m1", messages)
	}
}
