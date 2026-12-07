package core

import (
	"database/sql/driver"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"unicode/utf8"

	"modernc.org/sqlite"
)

const savedHistoryRoot = "somniloq:retained-history"

func init() {
	sqlite.MustRegisterDeterministicScalarFunction("root_identity", 1, func(_ *sqlite.FunctionContext, args []driver.Value) (driver.Value, error) {
		id, ok := args[0].(string)
		if !ok || id == "" || !utf8.ValidString(id) {
			return nil, errors.New("invalid saved session ID")
		}
		return rootIdentity(id), nil
	})
}

func (tx *writeTx) convertHistory(path string) error {
	var hasHistory bool
	if err := tx.QueryRow(`SELECT EXISTS(SELECT 1 FROM legacy_sessions) OR EXISTS(SELECT 1 FROM legacy_messages)`).Scan(&hasHistory); err != nil {
		return err
	}
	if hasHistory {
		if err := tx.backupHistory(path + ".pre-v0.15.0"); err != nil {
			return fmt.Errorf("back up database before converting saved history: %w", err)
		}
		if err := tx.copyHistory(); err != nil {
			return fmt.Errorf("convert saved history: %w", err)
		}
	}
	_, err := tx.Exec(`DROP TABLE legacy_messages; DROP TABLE legacy_sessions; DROP TABLE migration_origin`)
	return err
}

func (tx *writeTx) copyHistory() error {
	for _, source := range []Source{SourceClaudeCode, SourceCodex, SourceCursorAgent} {
		if _, err := tx.Exec(`INSERT INTO inputs (input_key,source,root)
			SELECT ?,?,? WHERE EXISTS(SELECT 1 FROM legacy_messages WHERE source=?)`,
			InputKey(source, savedHistoryRoot), source, savedHistoryRoot, source); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(`INSERT INTO sessions (input_id, source, session_id, identity,
			cwd, repo_path, git_branch, custom_title, agent_name, version, started_at, ended_at, imported_at)
		SELECT i.id, s.source, s.session_id, root_identity(s.session_id),
			s.cwd, s.repo_path, s.git_branch, s.custom_title, s.agent_name, s.version, s.started_at, s.ended_at, s.imported_at
		FROM legacy_sessions s JOIN inputs i ON i.root=? AND i.source=s.source
		WHERE EXISTS(SELECT 1 FROM legacy_messages m
			WHERE m.snapshot_sha256=s.snapshot_sha256 AND m.source=s.source AND m.session_id=s.session_id)`, savedHistoryRoot); err != nil {
		return err
	}
	_, err := tx.Exec(`INSERT INTO messages (input_id, uuid, source, session_id, identity,
			parent_uuid, role, content, blocks_json, timestamp, is_sidechain, number)
		SELECT (SELECT i.id FROM inputs i WHERE i.root=? AND i.source=m.source), m.uuid, m.source, m.session_id, root_identity(m.session_id),
			m.parent_uuid, m.role, m.content, json_array(m.content), COALESCE(m.timestamp,''), m.is_sidechain, m.number
		FROM legacy_messages m ORDER BY m.legacy_rowid`, savedHistoryRoot)
	return err
}

func (tx *writeTx) backupHistory(destination string) error {
	if _, err := os.Lstat(destination); err == nil {
		return fmt.Errorf("backup %s already exists", destination)
	} else if !os.IsNotExist(err) {
		return err
	}
	parent, _ := filepath.Split(destination)
	if !filepath.IsAbs(parent) {
		cwd, err := os.Getwd()
		if err != nil {
			return err
		}
		parent = cwd + string(filepath.Separator) + parent
	}
	resolvedParent, err := filepath.EvalSymlinks(parent)
	if err != nil {
		return err
	}
	temp, err := os.CreateTemp(resolvedParent, ".somniloq-backup-*")
	if err != nil {
		return err
	}
	defer os.Remove(temp.Name())
	if err := temp.Close(); err != nil {
		return err
	}
	uri := (&url.URL{Scheme: "file", Path: temp.Name()}).String()
	if err := tx.conn.Raw(func(conn any) error {
		backup, err := conn.(interface {
			NewBackup(string) (*sqlite.Backup, error)
		}).NewBackup(uri)
		if err != nil {
			return err
		}
		_, copyErr := backup.Step(-1)
		return errors.Join(copyErr, backup.Finish())
	}); err != nil {
		return err
	}
	return os.Link(temp.Name(), destination)
}
