package core

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"net/url"
	"os"
	"path/filepath"
	"time"

	"modernc.org/sqlite"
)

const rfc3339UTCNanosLayout = "2006-01-02T15:04:05.000000000Z"

func init() {
	sqlite.MustRegisterDeterministicScalarFunction("rfc3339_utc_nanos", 1, func(_ *sqlite.FunctionContext, args []driver.Value) (driver.Value, error) {
		if args[0] == nil {
			return nil, nil
		}
		value, ok := args[0].(string)
		if !ok || value == "" {
			return nil, nil
		}
		t, err := time.Parse(time.RFC3339Nano, value)
		// Keep malformed source timestamps stored, but compare them as unknown.
		if err != nil {
			return nil, nil
		}
		return t.UTC().Format(rfc3339UTCNanosLayout), nil
	})
}

type DB struct {
	db *sql.DB
}

type ReadDB struct {
	conn *sql.DB
}

type Snapshot struct {
	tx *sql.Tx
}

// execer abstracts *sql.DB and *sql.Tx for shared query methods.
type execer interface {
	Exec(query string, args ...any) (sql.Result, error)
	Query(query string, args ...any) (*sql.Rows, error)
	QueryRow(query string, args ...any) *sql.Row
}

type databaseMode int

const (
	readDatabase databaseMode = iota
	writeDatabase
	upgradeDatabase
)

func OpenDB(path string) (*DB, error) { return openDatabase(path, writeDatabase) }

func OpenDBRead(path string) (*ReadDB, error) {
	conn, err := openConnection(path, readDatabase)
	if err != nil {
		return nil, err
	}
	return &ReadDB{conn: conn}, nil
}

func openDatabase(path string, mode databaseMode) (*DB, error) {
	conn, err := openConnection(path, mode)
	if err != nil {
		return nil, err
	}
	return &DB{db: conn}, nil
}

func openConnection(path string, mode databaseMode) (*sql.DB, error) {
	readOnly := mode == readDatabase
	dsn := path
	if readOnly {
		if _, err := os.Stat(path); err != nil {
			return nil, err
		}
	} else if path != ":memory:" && path != "" {
		file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if err != nil && !os.IsExist(err) {
			return nil, err
		}
		if err == nil {
			if err = file.Close(); err != nil {
				return nil, err
			}
		}
	}
	// Encode filesystem paths separately from SQLite connection options.
	// Preserve the existing empty and in-memory DSNs.
	query := url.Values{"_pragma": {"foreign_keys(1)", "busy_timeout(5000)"}}
	if path != ":memory:" && path != "" {
		absolute := path
		if !filepath.IsAbs(path) {
			cwd, err := os.Getwd()
			if err != nil {
				return nil, err
			}
			// Do not clean symlink/.. components before SQLite resolves the path.
			absolute = cwd + string(filepath.Separator) + path
		}
		if readOnly {
			query.Set("mode", "ro")
		}
		dsn = (&url.URL{Scheme: "file", Path: absolute, RawQuery: query.Encode()}).String()
	} else {
		dsn += "?" + query.Encode()
	}
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	// Each SQLite :memory: connection is a separate database. Keep schema checks and queries on one connection.
	db.SetMaxOpenConns(1)
	if err := prepareSchema(db, path, mode); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

func prepareSchema(db *sql.DB, path string, mode databaseMode) error {
	const historyUpgradeHint = "run somniloq import with the same --config value before using this database"
	var revision int
	err := readSnapshot(db, func(snapshot *Snapshot) error {
		var err error
		revision, err = inspectSchema(snapshot.tx)
		return err
	})
	if err != nil || revision == currentRevision {
		return err
	}
	if mode == readDatabase || (revision == historyRevision && mode != upgradeDatabase) {
		switch revision {
		case historyRevision:
			return &SchemaError{Revision: revision, Reason: historyUpgradeHint}
		default:
			return &SchemaError{Revision: revision, Reason: "empty database"}
		}
	}

	tx, err := (&DB{db: db}).Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	revision, err = inspectSchema(tx)
	if err != nil {
		return err
	}
	switch revision {
	case emptyRevision:
		_, err = tx.Exec(schema)
	case historyRevision:
		if mode != upgradeDatabase {
			return &SchemaError{Revision: revision, Reason: historyUpgradeHint}
		}
		err = tx.convertHistory(path)
	case currentRevision:
		return tx.Commit()
	}
	if err != nil {
		return err
	}
	if err := setCurrentRevision(tx); err != nil {
		return err
	}
	return tx.Commit()
}

func (d *DB) Close() error {
	return d.db.Close()
}

// writeTx owns its connection until SQLite has ended the transaction.
// sql.Tx is already done after a failed Commit, although SQLite may not be.
type writeTx struct {
	*sql.Tx
	conn *sql.Conn
	done bool
}

func (d *DB) Begin() (*writeTx, error) {
	conn, err := d.db.Conn(context.Background())
	if err != nil {
		return nil, err
	}
	tx, err := conn.BeginTx(context.Background(), nil)
	if err != nil {
		conn.Close()
		return nil, err
	}
	return &writeTx{Tx: tx, conn: conn}, nil
}

func (t *writeTx) finish(err error) error {
	if err != nil {
		// Keep the connection reserved while clearing a transaction left by the driver.
		if _, cleanupErr := t.conn.ExecContext(context.Background(), "ROLLBACK"); cleanupErr != nil {
			// Never return a connection with uncertain transaction state to the pool.
			t.conn.Raw(func(any) error { return driver.ErrBadConn })
		}
	}
	t.conn.Close()
	return err
}

func (t *writeTx) Commit() error {
	if t.done {
		return sql.ErrTxDone
	}
	t.done = true
	return t.finish(t.Tx.Commit())
}

func (t *writeTx) Rollback() error {
	if t.done {
		return sql.ErrTxDone
	}
	t.done = true
	return t.finish(t.Tx.Rollback())
}

func (d *ReadDB) Close() error {
	return d.conn.Close()
}

func (d *ReadDB) ReadSnapshot(read func(*Snapshot) error) error {
	return readSnapshot(d.conn, read)
}

func readSnapshot(db *sql.DB, read func(*Snapshot) error) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := read(&Snapshot{tx: tx}); err != nil {
		return err
	}
	return tx.Commit()
}
