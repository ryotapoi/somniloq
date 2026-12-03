package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ryotapoi/somniloq/internal/core"
)

func TestCodexImportPreservesPreviousOwnerOfReusedPath(t *testing.T) {
	dir := t.TempDir()
	root := filepath.Join(dir, "rollouts")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	root, err := filepath.EvalSymlinks(root)
	if err != nil {
		t.Fatal(err)
	}
	cfg := filepath.Join(dir, "config.toml")
	configText := fmt.Sprintf("db = %q\n[[inputs]]\nsource = \"codex\"\nroot = %q\n", filepath.Join(dir, "history.db"), root)
	if err := os.WriteFile(cfg, []byte(configText), 0600); err != nil {
		t.Fatal(err)
	}
	write := func(path, owner, body string) {
		t.Helper()
		metadata := fmt.Sprintf(`{"type":"session_meta","payload":{"id":%q}}`+"\n", owner)
		if err := os.WriteFile(filepath.Join(root, path), []byte(metadata+codexRecoveryBodyLine(body)), 0600); err != nil {
			t.Fatal(err)
		}
	}
	run := func(args ...string) []byte {
		t.Helper()
		var out, stderr bytes.Buffer
		code, err := runCommand(append(args, "--config", cfg), strings.NewReader(""), &out, &stderr, false)
		if code != 0 || err != nil || stderr.Len() != 0 {
			t.Fatalf("%v: exit=%d err=%v stdout=%q stderr=%q", args, code, err, out.String(), stderr.String())
		}
		return out.Bytes()
	}
	assertOwner := func(owner string, want ...string) {
		t.Helper()
		ref := core.IdentityREF(core.InputKey(core.SourceCodex, root), core.SourceCodex, fmt.Sprintf("[%q]", owner))
		var shown showJSON
		if err := json.Unmarshal(run("show", "--format", "json", ref), &shown); err != nil {
			t.Fatal(err)
		}
		var found searchDetailJSON
		if err := json.Unmarshal(run("search", "--format", "json", "--session", ref, "-F", "utterance"), &found); err != nil {
			t.Fatal(err)
		}
		if shown.Total != len(want) || len(shown.Items) != len(want) {
			t.Errorf("%s show: %+v, want %q", owner, shown, want)
		} else {
			for i, item := range shown.Items {
				if item.REF != ref || item.MessageNumber != i+1 || item.Text != want[i] {
					t.Errorf("%s show: %+v, want message %d %q", owner, item, i+1, want[i])
				}
			}
		}
		if found.Total != len(want) || len(found.Items) != len(want) {
			t.Errorf("%s search: %+v, want %q", owner, found, want)
		} else {
			for i, item := range found.Items {
				if item.REF != ref || item.MessageNumber != i+1 || item.LineText != want[i] {
					t.Errorf("%s search: %+v, want message %d %q", owner, item, i+1, want[i])
				}
			}
		}
	}

	write("01.jsonl", "a", "utterance A1")
	write("02.jsonl", "a", "utterance A2")
	run("import", "--source", "codex")
	assertOwner("a", "utterance A1", "utterance A2")
	write("01.jsonl", "b", "utterance B1")
	file, err := os.OpenFile(filepath.Join(root, "02.jsonl"), os.O_WRONLY|os.O_APPEND, 0600)
	if err != nil {
		t.Fatal(err)
	}
	_, err = file.WriteString(codexRecoveryBodyLine("utterance A3"))
	closeErr := file.Close()
	if err != nil {
		t.Fatal(err)
	}
	if closeErr != nil {
		t.Fatal(closeErr)
	}
	run("import", "--source", "codex")
	assertOwner("a", "utterance A1", "utterance A2", "utterance A3")
	assertOwner("b", "utterance B1")
}
