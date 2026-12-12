package core

import (
	"bytes"
	"database/sql"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestHistoryUpgradeTransactions(t *testing.T) {
	oldSchema, err := os.ReadFile("testdata/revision1.sql")
	must(t, err)
	const saved = `
		INSERT INTO legacy_sessions(snapshot_sha256,source,session_id,imported_at) VALUES('digest','codex','s','before');
		INSERT INTO legacy_messages(snapshot_sha256,uuid,source,session_id,role,content,number) VALUES('digest','m','codex','s','user','preserve',7);`
	t.Run("empty old history updates revision without a backup", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "session.db")
		raw, err := sql.Open("sqlite", path)
		must(t, err)
		_, err = raw.Exec(string(oldSchema))
		must(t, err)
		must(t, raw.Close())
		db, err := openDatabase(path, upgradeDatabase)
		must(t, err)
		defer db.Close()
		var revision int
		must(t, db.db.QueryRow("PRAGMA user_version").Scan(&revision))
		if revision != currentRevision {
			t.Fatalf("revision = %d", revision)
		}
		if _, err := os.Stat(path + ".pre-v0.15.0"); !os.IsNotExist(err) {
			t.Fatalf("empty DB backup: %v", err)
		}
	})
	for _, tc := range []struct {
		name      string
		extraSQL  string
		collision bool
	}{
		{name: "existing backup is preserved", collision: true},
		{name: "message copy failure rolls back inserted inputs and sessions", extraSQL: `UPDATE legacy_messages SET content=X'0102' WHERE uuid='m'`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "session.db")
			raw, err := sql.Open("sqlite", path)
			must(t, err)
			_, err = raw.Exec(string(oldSchema) + saved + tc.extraSQL)
			must(t, err)
			must(t, raw.Close())
			before, err := os.ReadFile(path)
			must(t, err)
			backupPath := path + ".pre-v0.15.0"
			if tc.collision {
				must(t, os.WriteFile(backupPath, []byte("existing"), 0o600))
			}
			db, err := openDatabase(path, upgradeDatabase)
			if db != nil {
				db.Close()
			}
			message := "convert saved history"
			if tc.collision {
				message = "already exists"
			}
			if err == nil || !strings.Contains(err.Error(), message) {
				t.Fatalf("upgrade error = %v, want %q", err, message)
			}
			after, err := os.ReadFile(path)
			must(t, err)
			if !bytes.Equal(before, after) {
				t.Fatal("failed upgrade changed original DB")
			}
			if tc.collision {
				existing, err := os.ReadFile(backupPath)
				must(t, err)
				if string(existing) != "existing" {
					t.Fatal("existing backup changed")
				}
			}
		})
	}
	t.Run("backup follows a symlink before resolving its parent", func(t *testing.T) {
		root := testTempDir(t)
		child := filepath.Join(root, "actual", "child")
		parent := filepath.Join(root, "actual", "only")
		must(t, os.MkdirAll(child, 0o700))
		must(t, os.Mkdir(parent, 0o700))
		must(t, os.Symlink(child, filepath.Join(root, "link")))
		physicalPath := filepath.Join(parent, "session.db")
		raw, err := sql.Open("sqlite", physicalPath)
		must(t, err)
		_, err = raw.Exec(string(oldSchema) + saved)
		must(t, err)
		must(t, raw.Close())

		t.Chdir(root)
		db, err := openDatabase("link/../only/session.db", upgradeDatabase)
		must(t, err)
		defer db.Close()
		var content string
		must(t, db.db.QueryRow(`SELECT content FROM messages WHERE uuid='m'`).Scan(&content))
		if content != "preserve" {
			t.Fatalf("converted content = %q", content)
		}

		backupPath := physicalPath + ".pre-v0.15.0"
		backup, err := sql.Open("sqlite", (&url.URL{Scheme: "file", Path: backupPath, RawQuery: "mode=ro"}).String())
		must(t, err)
		defer backup.Close()
		must(t, backup.QueryRow(`SELECT content FROM legacy_messages WHERE uuid='m'`).Scan(&content))
		if content != "preserve" {
			t.Fatalf("backup content = %q", content)
		}
	})
	t.Run("backup includes committed WAL data with private permissions", func(t *testing.T) {
		t.Chdir(t.TempDir())
		const path = "session.db"
		raw, err := sql.Open("sqlite", path)
		must(t, err)
		defer raw.Close()
		_, err = raw.Exec(string(oldSchema) + `PRAGMA journal_mode=WAL; PRAGMA wal_autocheckpoint=0;` + saved)
		must(t, err)
		db, err := openDatabase(path, upgradeDatabase)
		must(t, err)
		defer db.Close()
		backupPath := path + ".pre-v0.15.0"
		info, err := os.Stat(backupPath)
		must(t, err)
		if p := info.Mode().Perm(); p != 0o600 {
			t.Fatalf("backup mode = %o", p)
		}
		backup, err := sql.Open("sqlite", backupPath)
		must(t, err)
		defer backup.Close()
		var content string
		must(t, backup.QueryRow(`SELECT content FROM legacy_messages WHERE uuid='m'`).Scan(&content))
		if content != "preserve" {
			t.Fatalf("backup content = %q", content)
		}
	})
}
