package ingest

import (
	"errors"
	"testing"
)

func TestPersistMessage_ReturnsSessionErrorForEmptyBody(t *testing.T) {
	wantErr := errors.New("session save failed")
	record := NormalizedRecord{Session: SessionMeta{Source: SourceClaudeCode, SessionID: "s1"}}
	if err := PersistMessage(sessionErrorTx{err: wantErr}, &record); !errors.Is(err, wantErr) {
		t.Fatalf("PersistMessage error = %v, want wrapping %v", err, wantErr)
	}
}

type sessionErrorTx struct {
	ImportTransaction
	err error
}

func (t sessionErrorTx) UpsertSession(SessionMeta) error { return t.err }
