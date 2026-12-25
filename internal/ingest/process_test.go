package ingest

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"syscall"
	"testing"
)

func TestProcessJSONL_NoBodyDoesNotAdvanceOffsetOrCommit(t *testing.T) {
	path := filepath.Join(t.TempDir(), "session.jsonl")
	if err := os.WriteFile(path, []byte("metadata\\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	tx := &processRecordingTx{}
	_, err := ProcessJSONL(
		func() (ImportTransaction, error) { return tx, nil },
		SourceClaudeCode,
		ignoredHandler{},
		path,
		0)
	if err != nil {
		t.Fatalf("ProcessJSONL error = %v, want nil", err)
	}
	if tx.importStateWrites != 0 {
		t.Errorf("UpsertImportState calls = %d, want 0", tx.importStateWrites)
	}
	if tx.commits != 0 {
		t.Errorf("Commit calls = %d, want 0", tx.commits)
	}
	if tx.rollbacks != 1 {
		t.Errorf("Rollback calls = %d, want 1", tx.rollbacks)
	}
}

func TestProcessJSONL_RetainsFirstFiveLineDiagnosticsInEncounterOrder(t *testing.T) {
	const contents = "one\ntwo\nthree\nfour\nfive\nsix\n"
	path := filepath.Join(t.TempDir(), "session.jsonl")
	if err := os.WriteFile(path, []byte(contents), 0o600); err != nil {
		t.Fatal(err)
	}

	result, err := ProcessJSONL(
		func() (ImportTransaction, error) { return &processRecordingTx{}, nil },
		SourceClaudeCode,
		&diagnosticHandler{},
		path,
		0)
	if err != nil {
		t.Fatalf("ProcessJSONL error = %v, want nil", err)
	}
	if result.UnparsedLines != 6 {
		t.Errorf("UnparsedLines = %d, want 6", result.UnparsedLines)
	}
	if len(result.UnparsedDiagnostics) != MaxUnparsedDiagnostics {
		t.Fatalf("UnparsedDiagnostics count = %d, want %d", len(result.UnparsedDiagnostics), MaxUnparsedDiagnostics)
	}
	for i, want := range []string{"line 1", "line 2", "line 3", "line 4", "line 5"} {
		if got := result.UnparsedDiagnostics[i].Error(); got != want {
			t.Errorf("UnparsedDiagnostics[%d] = %q, want %q", i, got, want)
		}
	}
}

func TestProcessJSONL_BeginErrorKeepsOffsetWithoutStartingTransaction(t *testing.T) {
	const offset = 17
	wantErr := errors.New("restore state failed")
	transactions := 0
	_, err := ProcessJSONL(
		func() (ImportTransaction, error) {
			transactions++
			return &processRecordingTx{}, nil
		},
		SourceClaudeCode,
		beginErrorHandler{err: wantErr},
		"unused.jsonl",
		offset)
	if !errors.Is(err, wantErr) {
		t.Fatalf("ProcessJSONL error = %v, want wrapping %v", err, wantErr)
	}
	if transactions != 0 {
		t.Errorf("newTransaction calls = %d, want 0", transactions)
	}
}

func TestProcessJSONL_ReadErrorKeepsOffsetAndRollsBack(t *testing.T) {
	const savedOffset = 1
	tx := &processRecordingTx{}
	_, err := ProcessJSONL(
		func() (ImportTransaction, error) { return tx, nil },
		SourceClaudeCode,
		ignoredHandler{},
		t.TempDir(),
		savedOffset)
	if !errors.Is(err, syscall.EISDIR) {
		t.Fatalf("ProcessJSONL error = %v, want wrapping %v", err, syscall.EISDIR)
	}
	if tx.importStateWrites != 0 {
		t.Errorf("UpsertImportState calls = %d, want 0", tx.importStateWrites)
	}
	if tx.commits != 0 {
		t.Errorf("Commit calls = %d, want 0", tx.commits)
	}
	if tx.rollbacks != 1 {
		t.Errorf("Rollback calls = %d, want 1", tx.rollbacks)
	}
}

type ignoredHandler struct{}

func (ignoredHandler) Begin(string, int64) error { return nil }

func (ignoredHandler) HandleLine(ImportTransaction, []byte) (LineResult, error) {
	return LineResult{Outcome: LineIgnored}, nil
}

type diagnosticHandler struct{ line int }

func (diagnosticHandler) Begin(string, int64) error { return nil }

func (h *diagnosticHandler) HandleLine(ImportTransaction, []byte) (LineResult, error) {
	h.line++
	return LineResult{Outcome: LineUnparsed, Diagnostic: errors.New("line " + strconv.Itoa(h.line))}, nil
}

type beginErrorHandler struct{ err error }

func (h beginErrorHandler) Begin(string, int64) error { return h.err }

func (beginErrorHandler) HandleLine(ImportTransaction, []byte) (LineResult, error) {
	return LineResult{Outcome: LineIgnored}, nil
}

type bodyHandler struct{}

func (bodyHandler) Begin(string, int64) error { return nil }

func (bodyHandler) HandleLine(ImportTransaction, []byte) (LineResult, error) {
	return LineResult{Outcome: LineWroteBody}, nil
}

func TestProcessJSONL_HandlerErrorDiscardsOutcomeAndRollsBack(t *testing.T) {
	const prefix = "already-imported\n"
	const line = "misleading-outcome\n"

	path := filepath.Join(t.TempDir(), "session.jsonl")
	if err := os.WriteFile(path, []byte(prefix+line), 0o600); err != nil {
		t.Fatal(err)
	}

	wantErr := errors.New("persist failed")
	tests := []struct {
		name   string
		result LineResult
	}{
		{name: "body outcome", result: LineResult{Outcome: LineWroteBody}},
		{name: "unparsed diagnostic", result: LineResult{Outcome: LineUnparsed, Diagnostic: errors.New("must be discarded")}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tx := &processRecordingTx{}
			result, err := ProcessJSONL(
				func() (ImportTransaction, error) { return tx, nil },
				SourceClaudeCode,
				errorOutcomeHandler{result: tt.result, err: wantErr},
				path,
				int64(len(prefix)))

			if !errors.Is(err, wantErr) {
				t.Fatalf("ProcessJSONL error = %v, want wrapping %v", err, wantErr)
			}
			if result.UnparsedLines != 0 || len(result.UnparsedDiagnostics) != 0 {
				t.Errorf("unparsed result = (%d, %v), want no unparsed lines or diagnostics", result.UnparsedLines, result.UnparsedDiagnostics)
			}
			if tx.importStateWrites != 0 {
				t.Errorf("UpsertImportState calls = %d, want 0", tx.importStateWrites)
			}
			if tx.commits != 0 {
				t.Errorf("Commit calls = %d, want 0", tx.commits)
			}
			if tx.rollbacks != 1 {
				t.Errorf("Rollback calls = %d, want 1", tx.rollbacks)
			}
		})
	}
}

type errorOutcomeHandler struct {
	result LineResult
	err    error
}

func (h errorOutcomeHandler) Begin(string, int64) error { return nil }

func (h errorOutcomeHandler) HandleLine(ImportTransaction, []byte) (LineResult, error) {
	return h.result, h.err
}

type processRecordingTx struct {
	state             ImportState
	importStateWrites int
	commits           int
	rollbacks         int
	upsertErr         error
	commitErr         error
}

func (t *processRecordingTx) UpsertSession(SessionMeta) error { return nil }

func (t *processRecordingTx) InsertMessage(NormalizedMessage) error { return nil }

func (t *processRecordingTx) UpsertImportState(state ImportState) error {
	t.state = state
	t.importStateWrites++
	return t.upsertErr
}

func TestProcessJSONL_FinalLineResumeBoundary(t *testing.T) {
	const prefix = "prior-body\n"
	for _, tt := range []struct {
		name        string
		line        string
		outcome     LineOutcome
		wantAdvance bool
	}{
		{"unparsed without LF", "broken", LineUnparsed, false},
		{"unparsed with LF", "broken\n", LineUnparsed, true},
		{"body without LF", "body", LineWroteBody, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "session.jsonl")
			contents := prefix + tt.line
			if err := os.WriteFile(path, []byte(contents), 0o600); err != nil {
				t.Fatal(err)
			}
			tx := &processRecordingTx{}
			result, err := ProcessJSONL(func() (ImportTransaction, error) { return tx, nil }, SourceClaudeCode,
				errorOutcomeHandler{result: LineResult{Outcome: tt.outcome}}, path, int64(len(prefix)))
			if err != nil {
				t.Fatal(err)
			}
			wantOffset := int64(len(prefix))
			if tt.wantAdvance {
				wantOffset = int64(len(contents))
			}
			if tx.state.LastOffset != wantOffset || tx.state.FileSize != int64(len(contents)) || tx.commits != 1 {
				t.Fatalf("saved state = %+v, commits = %d; want offset %d and observed size %d", tx.state, tx.commits, wantOffset, len(contents))
			}
			wantUnparsed := 0
			if tt.outcome == LineUnparsed {
				wantUnparsed = 1
			}
			if result.UnparsedLines != wantUnparsed {
				t.Errorf("UnparsedLines = %d, want %d", result.UnparsedLines, wantUnparsed)
			}
		})
	}
}

func (t *processRecordingTx) Commit() error {
	t.commits++
	return t.commitErr
}

func (t *processRecordingTx) Rollback() error {
	t.rollbacks++
	return nil
}

func TestProcessJSONL_PersistenceFailureKeepsOffsetAndRollsBack(t *testing.T) {
	const prefix = "prior-body\n"
	const line = "body\n"

	path := filepath.Join(t.TempDir(), "session.jsonl")
	if err := os.WriteFile(path, []byte(prefix+line), 0o600); err != nil {
		t.Fatal(err)
	}
	offset := int64(len(prefix))

	tests := []struct {
		name             string
		configure        func(*processRecordingTx, error)
		wantImportStates int
		wantCommits      int
	}{
		{
			name: "upsert import state",
			configure: func(tx *processRecordingTx, wantErr error) {
				tx.upsertErr = wantErr
			},
			wantImportStates: 1,
			wantCommits:      0,
		},
		{
			name: "commit",
			configure: func(tx *processRecordingTx, wantErr error) {
				tx.commitErr = wantErr
			},
			wantImportStates: 1,
			wantCommits:      1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			wantErr := errors.New(tt.name + " failed")
			tx := &processRecordingTx{}
			tt.configure(tx, wantErr)

			_, err := ProcessJSONL(
				func() (ImportTransaction, error) { return tx, nil },
				SourceClaudeCode,
				bodyHandler{},
				path,
				offset)

			if !errors.Is(err, wantErr) {
				t.Fatalf("ProcessJSONL error = %v, want wrapping %v", err, wantErr)
			}
			if tx.importStateWrites != tt.wantImportStates {
				t.Errorf("UpsertImportState calls = %d, want %d", tx.importStateWrites, tt.wantImportStates)
			}
			if tx.commits != tt.wantCommits {
				t.Errorf("Commit calls = %d, want %d", tx.commits, tt.wantCommits)
			}
			if tx.rollbacks != 1 {
				t.Errorf("Rollback calls = %d, want 1", tx.rollbacks)
			}
		})
	}
}
