//go:build aix || darwin || dragonfly || freebsd || linux || netbsd || openbsd || solaris

package claudecode

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"golang.org/x/sys/unix"
)

func TestScanFilesOnlyAcceptsRegularLogsWithoutFollowingSymlinks(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	project := filepath.Join(root, "project")
	agents := filepath.Join(project, "root", "subagents")
	linkedSession := filepath.Join(project, "linked-session")
	otherProject := filepath.Join(root, "project-b")
	memory := filepath.Join(project, "memory")
	for _, dir := range []string{agents, linkedSession, otherProject, memory} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	rootLog := filepath.Join(project, "root.jsonl")
	agentLog := filepath.Join(agents, "agent-real.jsonl")
	otherLog := filepath.Join(otherProject, "other.jsonl")
	outsideLog := filepath.Join(outside, "agent-outside.jsonl")
	for _, path := range []string{rootLog, agentLog, otherLog, outsideLog, filepath.Join(project, "notes.txt"), filepath.Join(memory, "notes.jsonl")} {
		if err := os.WriteFile(path, []byte("{}\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, path := range []string{filepath.Join(project, "pipe.jsonl"), filepath.Join(agents, "agent-pipe.jsonl")} {
		if err := unix.Mkfifo(path, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for path, target := range map[string]string{
		filepath.Join(project, "link.jsonl"):      outsideLog,
		filepath.Join(agents, "agent-link.jsonl"): outsideLog,
		filepath.Join(linkedSession, "subagents"): outside,
	} {
		if err := os.Symlink(target, path); err != nil {
			t.Fatal(err)
		}
	}

	files, errs := NewAdapter(nil).ScanFiles(root)
	if len(errs) != 0 {
		t.Fatalf("scan errors = %v, want none", errs)
	}
	var paths []string
	for _, file := range files {
		paths = append(paths, file.Path)
	}
	want := []string{otherLog, rootLog, agentLog}
	if !slices.Equal(paths, want) {
		t.Fatalf("scanned paths = %v, want %v", paths, want)
	}
}
