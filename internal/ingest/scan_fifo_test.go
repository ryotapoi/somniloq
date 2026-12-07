//go:build aix || darwin || dragonfly || freebsd || linux || netbsd || openbsd || solaris

package ingest

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"golang.org/x/sys/unix"
)

func TestScanFilesRecursive_OnlyAcceptsRegularFiles(t *testing.T) {
	root := t.TempDir()
	accepted := filepath.Join(root, "c-log.jsonl")
	for _, path := range []string{accepted, filepath.Join(root, "d-not-a-log.txt")} {
		if err := os.WriteFile(path, []byte("{}\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := unix.Mkfifo(filepath.Join(root, "a-pipe.jsonl"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(accepted, filepath.Join(root, "b-link.jsonl")); err != nil {
		t.Fatal(err)
	}

	files, errs := ScanFilesRecursive(root, func(path string, isDir bool) bool {
		return isDir || strings.HasSuffix(path, ".jsonl")
	})
	if len(errs) != 0 {
		t.Fatalf("errs = %v, want no errors", errs)
	}
	if !slices.Equal(files, []string{accepted}) {
		t.Fatalf("files = %v, want [%s]", files, accepted)
	}
}
