package core

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestDatabaseLiteralSpecialCharacterPaths(t *testing.T) {
	for _, relative := range []bool{false, true} {
		name := "absolute"
		if relative {
			name = "relative"
		}
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "sessions.db?mode=ro#100%25")
			if relative {
				t.Chdir(dir)
				path = filepath.Base(path)
			}
			db, err := OpenDB(path)
			must(t, err)
			defer db.Close()
			root := testTempDir(t)
			writeCursorFullFixture(t, root, "literal", "saved content")
			result, err := testImport(db, ImportOptions{Inputs: []Input{{Source: SourceCursorAgent, Root: root}}})
			must(t, err)
			if result.FilesImported != 1 || len(result.Errors) != 0 {
				t.Fatalf("import: %+v", result)
			}
			db.db.SetMaxIdleConns(0)
			var fk int
			must(t, db.db.QueryRow("PRAGMA foreign_keys").Scan(&fk))
			if fk != 1 {
				t.Fatal("replacement connection disabled foreign keys")
			}
			must(t, db.Close())
			assertDBFileMode(t, path, 0600)
			data, err := os.ReadFile(path)
			must(t, err)
			if !bytes.HasPrefix(data, []byte("SQLite format 3\x00")) {
				t.Fatal("specified file is not SQLite")
			}
			if _, err := os.Stat(filepath.Join(dir, "sessions.db")); !os.IsNotExist(err) {
				t.Fatalf("shortened file exists: %v", err)
			}
			reader, err := OpenDBRead(path)
			must(t, err)
			defer reader.Close()
			var content string
			must(t, reader.conn.QueryRow("SELECT content FROM messages").Scan(&content))
			if content != "saved content" {
				t.Fatalf("content = %q", content)
			}
			if _, err := reader.conn.Exec("DELETE FROM messages"); err == nil {
				t.Fatal("read-only DB accepted write")
			}
		})
	}
}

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
				// Keep /../ after the symlink: filepath.Join would change its meaning.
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
