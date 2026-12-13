package cursoragent

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ryotapoi/somniloq/internal/ingest"
)

func TestProcessFileKeepsSessionAndMessageNumbersPerFile(t *testing.T) {
	adapter := NewAdapter()
	dir := t.TempDir()
	for _, tc := range []struct {
		session  string
		messages int
	}{{"first", 2}, {"second", 1}} {
		path := filepath.Join(dir, "project", "agent-transcripts", tc.session, tc.session+".jsonl")
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		data := "\n" + strings.Repeat(`{"role":"user","message":{"content":[{"type":"text","text":"question"}]}}`+"\n", tc.messages)
		if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
		tx := &recordedCursorFile{}
		_, err := adapter.ProcessFile(func() (ImportTransaction, error) { return tx, nil }, path, 0)
		if err != nil {
			t.Fatal(err)
		}
		if len(tx.sessions) != 1 || tx.sessions[0].SessionID != tc.session || len(tx.messages) != tc.messages {
			t.Fatalf("%s: wrote sessions %v and messages %v, want one session %s with %d messages",
				path, tx.sessions, tx.messages, tc.session, tc.messages)
		}
		for i, msg := range tx.messages {
			if msg.SessionID != tc.session || msg.Number != i+1 || msg.OriginPath != path || msg.OriginLine != i+2 {
				t.Errorf("%s: message %d = %+v, want own session, number %d, and physical line %d", path, i, msg, i+1, i+2)
			}
		}
	}
}

type recordedCursorFile struct {
	sessions []ingest.SessionMeta
	messages []ingest.NormalizedMessage
}

func (tx *recordedCursorFile) UpsertSession(meta ingest.SessionMeta) error {
	tx.sessions = append(tx.sessions, meta)
	return nil
}

func (tx *recordedCursorFile) InsertMessage(msg ingest.NormalizedMessage) error {
	tx.messages = append(tx.messages, msg)
	return nil
}

func (*recordedCursorFile) UpsertImportState(ingest.ImportState) error { return nil }
func (*recordedCursorFile) Commit() error                              { return nil }
func (*recordedCursorFile) Rollback() error                            { return nil }
func (*recordedCursorFile) LastCursorBodyNumber(string) (int, error) {
	return 0, errors.New("a new transcript must not read a previous body number")
}

func TestScanFilesAcceptsOnlyCursorTranscriptPaths(t *testing.T) {
	root := t.TempDir()
	accepted := filepath.Join(root, "private-tmp", "agent-transcripts", "session", "session.jsonl")
	for _, path := range []string{
		accepted,
		filepath.Join(root, "project", "session.jsonl"),
		filepath.Join(root, "project", "agent-transcripts", "session", "other.jsonl"),
		filepath.Join(root, "project", "agent-transcripts", "nested", "session", "session.jsonl"),
	} {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("{}\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	links := map[string]string{
		filepath.Join(root, "linked-project"):                                           filepath.Join(root, "private-tmp"),
		filepath.Join(root, "project", "agent-transcripts", "session", "session.jsonl"): accepted,
	}
	for link, target := range links {
		if err := os.Symlink(target, link); err != nil {
			t.Fatal(err)
		}
	}

	files, errs := NewAdapter().ScanFiles(root)
	if len(errs) != 0 {
		t.Fatalf("ScanFiles errors: %v", errs)
	}
	if len(files) != 1 || files[0] != accepted {
		t.Fatalf("ScanFiles files = %v, want [%s]", files, accepted)
	}
}

func TestScanFilesReportsPermissionErrorsOnlyForCandidateDirectories(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("permission checks do not apply to root")
	}
	for _, tt := range []struct {
		name          string
		blocked       string
		wantScanError bool
	}{
		{name: "unrelated project directory", blocked: "project/cache"},
		{name: "directory below session", blocked: "project/agent-transcripts/session/session.jsonl"},
		{name: "candidate ancestor", blocked: "project/agent-transcripts", wantScanError: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			root := t.TempDir()
			blocked := filepath.Join(root, filepath.FromSlash(tt.blocked))
			accepted := filepath.Join(root, "sibling", "agent-transcripts", "session", "session.jsonl")
			for _, path := range []string{blocked, filepath.Dir(accepted)} {
				if err := os.MkdirAll(path, 0o755); err != nil {
					t.Fatal(err)
				}
			}
			if err := os.WriteFile(accepted, []byte("{}\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			if err := os.Chmod(blocked, 0o000); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = os.Chmod(blocked, 0o755) })

			files, errs := NewAdapter().ScanFiles(root)
			if len(files) != 1 || files[0] != accepted {
				t.Errorf("ScanFiles files = %v, want [%s]", files, accepted)
			}
			if !tt.wantScanError {
				if len(errs) != 0 {
					t.Errorf("ScanFiles errors = %v, want none", errs)
				}
				return
			}
			var pathErr *fs.PathError
			if len(errs) != 1 || !errors.Is(errs[0], fs.ErrPermission) || !errors.As(errs[0], &pathErr) || pathErr.Path != blocked {
				t.Errorf("ScanFiles errors = %v, want one permission error for %s", errs, blocked)
			}
		})
	}
}
