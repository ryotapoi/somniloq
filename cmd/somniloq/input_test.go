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
	root := testInputRoot(source)
	key := core.InputKey(source, root)
	if err := db.exec(`INSERT INTO inputs(input_key,source,root) VALUES(?,?,?) ON CONFLICT(input_key) DO NOTHING`, key, source, root); err != nil {
		t.Fatal(err)
	}
	var id int64
	err := db.writer.QueryRow(`SELECT id FROM inputs WHERE input_key=?`, key).Scan(&id)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func testInputRoot(source core.Source) string {
	return "/test/" + string(source)
}

func testRootREF(source core.Source, sessionID string) string {
	return rootREF(source, testInputRoot(source), sessionID)
}

func rootREF(source core.Source, root, sessionID string) string {
	return core.IdentityREF(core.InputKey(source, root), source, fixtureIdentity(sessionID))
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
