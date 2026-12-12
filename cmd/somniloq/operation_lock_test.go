package main

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ryotapoi/somniloq/internal/core"
)

// The child pauses at the real DB-open boundary, after import has acquired its lock.
func TestImportLockProcessHelper(t *testing.T) {
	path := os.Getenv("SOMNILOQ_IMPORT_LOCK_DB")
	if path == "" {
		return
	}
	open := func(lock *core.OperationLock, full bool) (*core.ImportDB, error) {
		fmt.Fprintln(os.Stdout, "ready")
		if _, err := bufio.NewReader(os.Stdin).ReadString('\n'); err != nil {
			return nil, err
		}
		return openImportDB(lock, full)
	}
	var args []string
	if os.Getenv("SOMNILOQ_IMPORT_LOCK_CODEX_FULL") == "1" {
		args = []string{"--source", "codex", "--full", "--yes"}
	}
	code, err := importConfiguredCmd(args, open, config{DB: path}, strings.NewReader(""), io.Discard, io.Discard, false)
	if code != 0 || err != nil {
		t.Fatalf("import: %d %v", code, err)
	}
}

func startImportLockProcess(t *testing.T, path string, codexFull bool) (*exec.Cmd, io.WriteCloser) {
	t.Helper()
	cmd := exec.Command(os.Args[0], "-test.run=^TestImportLockProcessHelper$")
	cmd.Env = append(os.Environ(), "SOMNILOQ_IMPORT_LOCK_DB="+path)
	if codexFull {
		cmd.Env = append(cmd.Env, "SOMNILOQ_IMPORT_LOCK_CODEX_FULL=1")
	}
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		stdin.Close()
		if cmd.ProcessState == nil {
			cmd.Process.Kill()
			cmd.Wait()
		}
	})
	ready := make(chan error, 1)
	go func() {
		line, err := bufio.NewReader(stdout).ReadString('\n')
		if err == nil && line != "ready\n" {
			err = fmt.Errorf("unexpected readiness: %q", line)
		}
		ready <- err
	}()
	select {
	case err := <-ready:
		if err != nil {
			t.Fatalf("child readiness: %v %s", err, stderr.String())
		}
	case <-time.After(10 * time.Second):
		t.Fatal("child did not reach DB open")
	}
	return cmd, stdin
}

func TestImportOperationLockBeforeOpenAcrossProcesses(t *testing.T) {
	path := filepath.Join(t.TempDir(), "new", "history.db")
	cmd, release := startImportLockProcess(t, path, true)
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("DB already touched: %v", err)
	}
	sidecar := path + ".lock"
	before, err := os.Stat(sidecar)
	if err != nil {
		t.Fatal(err)
	}
	for _, source := range core.ImportSourceChoices() {
		for _, full := range []bool{false, true} {
			args := []string{"--source", source}
			if full {
				args = append(args, "--full", "--yes")
			}
			opened := false
			code, err := importConfiguredCmd(args, func(*core.OperationLock, bool) (*core.ImportDB, error) {
				opened = true
				return nil, errors.New("must not open")
			}, config{DB: path}, strings.NewReader(""), io.Discard, io.Discard, false)
			if code != 1 || !errors.Is(err, core.ErrOperationBusy) || opened {
				t.Fatalf("args=%v code=%d err=%v opened=%v", args, code, err, opened)
			}
		}
	}
	other := filepath.Join(t.TempDir(), "other.db")
	code, err := importConfiguredCmd(nil, openImportDB, config{DB: other}, strings.NewReader(""), io.Discard, io.Discard, false)
	if code != 0 || err != nil {
		t.Fatalf("other DB: %d %v", code, err)
	}
	fmt.Fprintln(release, "finish")
	release.Close()
	if err := cmd.Wait(); err != nil {
		t.Fatal(err)
	}
	code, err = importConfiguredCmd(nil, openImportDB, config{DB: path}, strings.NewReader(""), io.Discard, io.Discard, false)
	if code != 0 || err != nil {
		t.Fatalf("after success: %d %v", code, err)
	}
	after, err := os.Stat(sidecar)
	if err != nil {
		t.Fatal(err)
	}
	if !os.SameFile(before, after) {
		t.Fatalf("operation lock file %s was replaced after import: waiters on the original inode would not serialize with new imports", sidecar)
	}
	cmd, _ = startImportLockProcess(t, path, false)
	if err := cmd.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	cmd.Wait()
	lock, err := core.LockOperation(path)
	if err != nil {
		t.Fatalf("after kill: %v", err)
	}
	lock.Close()
	code, err = importConfiguredCmd(nil, func(*core.OperationLock, bool) (*core.ImportDB, error) { return nil, errors.New("open failed") }, config{DB: path}, strings.NewReader(""), io.Discard, io.Discard, false)
	if code != 1 || err == nil {
		t.Fatalf("open failure: %d %v", code, err)
	}
	lock, err = core.LockOperation(path)
	if err != nil {
		t.Fatalf("after open failure: %v", err)
	}
	lock.Close()
}
