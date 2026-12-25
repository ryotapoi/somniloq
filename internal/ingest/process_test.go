package ingest

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestProcessJSONL_BeginErrorIsReturned(t *testing.T) {
	wantErr := errors.New("restore state failed")
	_, err := ProcessJSONL(
		func() (ImportTransaction, error) { return &processTestTx{}, nil },
		SourceCursorAgent,
		processTestHandler{beginErr: wantErr},
		writeBodyWithoutLF(t),
		0)
	if !errors.Is(err, wantErr) {
		t.Fatalf("ProcessJSONL error = %v, want wrapping %v", err, wantErr)
	}
}

func TestProcessJSONL_CommitErrorIsReturned(t *testing.T) {
	wantErr := errors.New("commit failed")
	_, err := ProcessJSONL(
		func() (ImportTransaction, error) { return &processTestTx{commitErr: wantErr}, nil },
		SourceCursorAgent,
		processTestHandler{},
		writeBodyWithoutLF(t),
		0)
	if !errors.Is(err, wantErr) {
		t.Fatalf("ProcessJSONL error = %v, want wrapping %v", err, wantErr)
	}
}

func TestProcessJSONL_BodyWithoutLFAdvancesToEnd(t *testing.T) {
	tx := &processTestTx{}
	path := writeBodyWithoutLF(t)
	if _, err := ProcessJSONL(func() (ImportTransaction, error) { return tx, nil }, SourceCursorAgent, processTestHandler{}, path, 0); err != nil {
		t.Fatal(err)
	}
	if tx.state.LastOffset != 4 || tx.state.FileSize != 4 {
		t.Fatalf("saved state = %+v, want offset and size 4", tx.state)
	}
}

func writeBodyWithoutLF(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "session.jsonl")
	if err := os.WriteFile(path, []byte("body"), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

type processTestHandler struct{ beginErr error }

func (h processTestHandler) Begin(string, int64) error { return h.beginErr }

func (processTestHandler) HandleLine(ImportTransaction, []byte) (LineResult, error) {
	return LineResult{Outcome: LineWroteBody}, nil
}

type processTestTx struct {
	state     ImportState
	commitErr error
}

func (*processTestTx) UpsertSession(SessionMeta) error { return nil }

func (*processTestTx) InsertMessage(NormalizedMessage) error { return nil }

func (t *processTestTx) UpsertImportState(state ImportState) error {
	t.state = state
	return nil
}

func (t *processTestTx) Commit() error { return t.commitErr }

func (*processTestTx) Rollback() error { return nil }
