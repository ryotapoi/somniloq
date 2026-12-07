package cursoragent

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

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
