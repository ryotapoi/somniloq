package core

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestDatabaseSymlinkParentPathIdentity(t *testing.T) {
	for _, name := range []string{"sessions.db", "sessions.db?mode=ro#100%25"} {
		for _, relative := range []bool{false, true} {
			label := name + "/absolute"
			if relative {
				label = name + "/relative"
			}
			t.Run(label, func(t *testing.T) {
				root := testTempDir(t)
				physical := filepath.Join(root, "physical")
				lexical := filepath.Join(root, "lexical")
				must(t, os.MkdirAll(filepath.Join(physical, "nested"), 0700))
				must(t, os.Mkdir(lexical, 0700))
				must(t, os.Symlink(filepath.Join(physical, "nested"), filepath.Join(lexical, "link")))
				path := lexical + "/link/../" + name
				if relative {
					t.Chdir(root)
					path = "lexical/link/../" + name
				}
				db, err := OpenDB(path)
				must(t, err)
				defer db.Close()
				inputID := testInput(t, db, SourceCodex)
				must(t, db.UpsertSession(inputID, SessionMeta{Source: SourceCodex, SessionID: "s"}, ""))
				must(t, db.InsertMessage(inputID, NormalizedMessage{Source: SourceCodex, SessionID: "s", UUID: "u", Role: "user", Content: "physical content"}))
				must(t, db.Close())
				actual := filepath.Join(physical, name)
				assertDBFileMode(t, actual, 0600)
				data, err := os.ReadFile(actual)
				must(t, err)
				if !bytes.HasPrefix(data, []byte("SQLite format 3\x00")) {
					t.Fatal("OS-resolved file is not SQLite")
				}
				if _, err := os.Stat(filepath.Join(lexical, name)); !os.IsNotExist(err) {
					t.Fatalf("lexically cleaned path exists: %v", err)
				}
				reader, err := OpenDBRead(path)
				must(t, err)
				defer reader.Close()
				var content string
				must(t, reader.conn.QueryRow("SELECT content FROM messages").Scan(&content))
				if content != "physical content" {
					t.Fatalf("read content = %q", content)
				}
				if _, err := reader.conn.Exec("DELETE FROM messages"); err == nil {
					t.Fatal("read-only DB accepted write")
				}
			})
		}
	}
}
