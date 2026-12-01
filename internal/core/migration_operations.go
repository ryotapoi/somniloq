package core

import (
	"fmt"

	"github.com/ryotapoi/somniloq/internal/ingest/codex"
)

type migrationStore interface {
	copyReceipt() (digest string, exists bool, err error)
	checkSnapshot(digest string) error
	beginCopy() (migrationCopyTx, error)
	beginGroup(Input, codex.Group) (migrationGroupTx, error)
}

type migrationCopyTx interface {
	copySnapshotRows(digest string) error
	writeCopyReceipt(digest string) error
	Commit() error
	Rollback() error
}

type migrationGroupTx interface {
	ReplaceSession(source Source, sessionID string) error
	saveCurrentGroup(group codex.Group, importedAt string) error
	removeLegacyBody(legacyMigrationOwner) (int, error)
	removeLegacyConversation(legacyMigrationOwner) error
	Commit() error
	Rollback() error
}

type legacyMigrationOwner struct {
	digest    string
	source    Source
	sessionID string
}

type migrationPhase uint8

const (
	migrationStopped migrationPhase = iota
	migrationCopyPending
	migrationReadyForGroups
)

type migrationRun struct {
	store  migrationStore
	digest string
	phase  migrationPhase
}

func startMigration(store migrationStore, digest string) (*migrationRun, error) {
	saved, exists, err := store.copyReceipt()
	if err != nil {
		return nil, err
	}
	phase := migrationCopyPending
	if exists {
		if saved != digest {
			return nil, fmt.Errorf("snapshot digest mismatch")
		}
		if err = store.checkSnapshot(digest); err != nil {
			return nil, err
		}
		phase = migrationReadyForGroups
	}
	return &migrationRun{store: store, digest: digest, phase: phase}, nil
}

func (run *migrationRun) needsCopy() bool {
	return run.phase == migrationCopyPending
}

func (run *migrationRun) commitCopy() error {
	if !run.needsCopy() {
		return fmt.Errorf("migration copy is not pending")
	}
	tx, err := run.store.beginCopy()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = tx.copySnapshotRows(run.digest); err != nil {
		return err
	}
	if err = tx.writeCopyReceipt(run.digest); err != nil {
		return err
	}
	if err = run.store.checkSnapshot(run.digest); err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	run.phase = migrationReadyForGroups
	return nil
}

func (run *migrationRun) stopMigration() {
	run.phase = migrationStopped
}

func (run *migrationRun) commitGroup(input Input, group codex.Group, importedAt string) (int, error) {
	if run.phase != migrationReadyForGroups {
		return 0, fmt.Errorf("migration is not ready for groups")
	}
	if group.Err != nil {
		return 0, group.Err
	}
	tx, err := run.store.beginGroup(input, group)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	owner := legacyMigrationOwner{digest: run.digest, source: SourceCodex, sessionID: group.Session.SessionID}
	if err = tx.ReplaceSession(owner.source, owner.sessionID); err != nil {
		return 0, err
	}
	if err = tx.saveCurrentGroup(group, importedAt); err != nil {
		return 0, err
	}
	removed, err := tx.removeLegacyBody(owner)
	if err != nil {
		return 0, err
	}
	if err = tx.removeLegacyConversation(owner); err != nil {
		return 0, err
	}
	if err = tx.Commit(); err != nil {
		return 0, err
	}
	return removed, nil
}
