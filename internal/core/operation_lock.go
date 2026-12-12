package core

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

var ErrOperationBusy = errors.New("another import is running for this database")

var errOperationLockClosed = errors.New("import requires an active operation lock")

type OperationLock struct {
	state *operationLockState
}

type operationLockState struct {
	mu   sync.Mutex
	file *os.File
	path string
}

type ImportDB struct {
	db   *DB
	lock *operationLockState
}

func LockOperation(path string) (*OperationLock, error) {
	canonical, err := CanonicalPath(path, "")
	if err != nil {
		return nil, err
	}
	if err = os.MkdirAll(filepath.Dir(canonical), 0o700); err != nil {
		return nil, fmt.Errorf("create db directory: %w", err)
	}
	file, err := os.OpenFile(canonical+".lock", os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, fmt.Errorf("open operation lock: %w", err)
	}
	if err = lockOperationFile(file); err != nil {
		file.Close()
		return nil, err
	}
	return &OperationLock{state: &operationLockState{file: file, path: canonical}}, nil
}

func (l *OperationLock) OpenImportDB(full bool) (*ImportDB, error) {
	if l == nil || l.state == nil {
		return nil, errOperationLockClosed
	}
	state := l.state
	state.mu.Lock()
	defer state.mu.Unlock()
	if state.file == nil {
		return nil, errOperationLockClosed
	}
	mode := upgradeDatabase
	if full {
		mode = writeDatabase
	}
	db, err := openDatabase(state.path, mode)
	if err != nil {
		return nil, err
	}
	return &ImportDB{db: db, lock: state}, nil
}

func (l *OperationLock) Close() error {
	if l == nil || l.state == nil {
		return nil
	}
	state := l.state
	state.mu.Lock()
	defer state.mu.Unlock()
	if state.file == nil {
		return nil
	}
	err := state.file.Close()
	state.file = nil
	return err
}

func (db *ImportDB) Close() error {
	return db.db.Close()
}
