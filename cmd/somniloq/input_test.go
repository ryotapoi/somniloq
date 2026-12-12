package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"testing"

	"github.com/ryotapoi/somniloq/internal/core"
)

func testInputID(t *testing.T, db *fixtureDB, source core.Source) int64 {
	t.Helper()
	id, err := db.writer.EnsureInput(core.Input{Source: source, Root: testInputRoot(source)})
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func testInputRoot(source core.Source) string {
	return "/test/" + string(source)
}

func testRootREF(source core.Source, sessionID string) string {
	return core.RootREF(core.InputKey(source, testInputRoot(source)), source, sessionID)
}

func fixtureREF(source core.Source, id string) string {
	key := sha256.Sum256([]byte(string(source) + "\x00/test/" + string(source)))
	return fmt.Sprintf("slq1:%x:%s:%s", key, source, base64.RawURLEncoding.EncodeToString([]byte(fixtureIdentity(id))))
}

func fixtureIdentity(id string) string {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	_ = enc.Encode([]string{id})
	return string(bytes.TrimSuffix(buf.Bytes(), []byte("\n")))
}

func canonicalTestPath(t *testing.T, path string) string {
	t.Helper()
	canonical, err := core.CanonicalPath(path, "")
	if err != nil {
		t.Fatal(err)
	}
	return canonical
}
func importedInputID(t *testing.T, db *core.DB, source core.Source, root string) int64 {
	t.Helper()
	id, err := db.EnsureInput(core.Input{Source: source, Root: canonicalTestPath(t, root)})
	if err != nil {
		t.Fatal(err)
	}
	return id
}
