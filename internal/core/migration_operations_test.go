package core

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/ryotapoi/somniloq/internal/ingest/codex"
)

const operationsDigest = "snapshot"

var operationsInput = Input{Source: SourceCodex, Root: "/codex"}

func TestMigrationOperationsCopyBoundary(t *testing.T) {
	store := newOperationsStore()
	owner := legacyMigrationOwner{operationsDigest, SourceCodex, "first"}
	run := startOperationsRun(t, store)
	if !run.needsCopy() {
		t.Fatal("first run must copy the snapshot")
	}
	if _, err := run.commitGroup(operationsInput, operationsGroup("first", "parsed"), ""); err == nil {
		t.Fatal("group succeeded before the initial copy")
	}
	run.stopMigration()
	if err := run.commitCopy(); err == nil {
		t.Fatal("stopped run could still copy")
	}
	if store.receipt != "" {
		t.Fatalf("receipt after stop before copy = %q", store.receipt)
	}
	assertOperationsLegacy(t, store, owner, false)

	run = startOperationsRun(t, store)
	store.commitError = errors.New("copy interrupted before commit")
	if err := run.commitCopy(); !errors.Is(err, store.commitError) {
		t.Fatalf("interrupted copy error = %v", err)
	}
	run.stopMigration()
	if store.receipt != "" {
		t.Fatalf("receipt after interrupted copy = %q", store.receipt)
	}
	assertOperationsLegacy(t, store, owner, false)

	store.commitError = nil
	run = startOperationsRun(t, store)
	copyOperationsSnapshot(t, run)
	run.stopMigration()
	if store.receipt != operationsDigest {
		t.Fatalf("receipt after committed copy = %q", store.receipt)
	}
	assertOperationsLegacy(t, store, owner, true, "first old body", "first old-only body")
	if _, err := run.commitGroup(operationsInput, operationsGroup("first", "parsed"), ""); err == nil {
		t.Fatal("stopped run could still replace a group")
	}
	run = startOperationsRun(t, store)
	if run.needsCopy() {
		t.Fatal("same receipt did not resume at owner processing")
	}
	if err := run.commitCopy(); err == nil {
		t.Fatal("resumed run could still copy")
	}
	run.stopMigration()
	if _, err := startMigration(store, "other snapshot"); err == nil {
		t.Fatal("different snapshot was accepted")
	}
	assertOperationsLegacy(t, store, owner, true, "first old body", "first old-only body")
}

func TestMigrationOperationsOwnerFailureAndResume(t *testing.T) {
	store := newOperationsStore()
	first := legacyMigrationOwner{operationsDigest, SourceCodex, "first"}
	second := legacyMigrationOwner{operationsDigest, SourceCodex, "second"}
	third := legacyMigrationOwner{operationsDigest, SourceCodex, "third"}
	run := startOperationsRun(t, store)
	copyOperationsSnapshot(t, run)

	store.commitError = errors.New("second group transaction failed")
	if removed, err := run.commitGroup(operationsInput, operationsGroup("second", "second parsed body"), ""); removed != 0 || !errors.Is(err, store.commitError) {
		t.Fatalf("failed second group = (%d, %v)", removed, err)
	}
	store.commitError = nil
	commitOperationsGroup(t, run, "first", 2, "first parsed body")
	run.stopMigration()
	assertOperationsLegacy(t, store, first, false)
	assertOperationsCurrent(t, store, operationsInput, "first", true, "first parsed body")
	assertOperationsLegacy(t, store, second, true, "second old body")
	assertOperationsCurrent(t, store, operationsInput, "second", false)
	assertOperationsLegacy(t, store, third, true, "third old body")
	assertOperationsCurrent(t, store, operationsInput, "third", false)

	run = startOperationsRun(t, store)
	if run.needsCopy() {
		t.Fatal("same snapshot must resume without reviving retired history")
	}
	commitOperationsGroup(t, run, "second", 1, "second parsed body")
	store.commitError = errors.New("first group retry transaction failed")
	if removed, err := run.commitGroup(operationsInput, operationsGroup("first", "uncommitted first body"), ""); removed != 0 || !errors.Is(err, store.commitError) {
		t.Fatalf("failed first group retry = (%d, %v)", removed, err)
	}
	run.stopMigration()
	assertOperationsLegacy(t, store, first, false)
	assertOperationsCurrent(t, store, operationsInput, "first", true, "first parsed body")
	assertOperationsLegacy(t, store, second, false)
	assertOperationsCurrent(t, store, operationsInput, "second", true, "second parsed body")
	assertOperationsLegacy(t, store, third, true, "third old body")
	assertOperationsCurrent(t, store, operationsInput, "third", false)
}

func TestMigrationOperationsEmptyReplacementAfterImport(t *testing.T) {
	store := newOperationsStore()
	owner := legacyMigrationOwner{operationsDigest, SourceCodex, "second"}
	otherOwner := legacyMigrationOwner{operationsDigest, SourceCodex, "first"}
	otherSource := legacyMigrationOwner{operationsDigest, SourceClaudeCode, "second"}
	otherSnapshot := legacyMigrationOwner{"different snapshot", SourceCodex, "second"}
	otherInput := Input{Source: SourceCodex, Root: "/other-codex"}
	store.seedLegacy(otherSnapshot, "different snapshot body")
	run := startOperationsRun(t, store)
	copyOperationsSnapshot(t, run)
	run.stopMigration()

	store.seedCurrent(operationsInput, "second", "previous import body")
	store.seedCurrent(otherInput, "second", "other input body")

	run = startOperationsRun(t, store)
	parseError := errors.New("second owner could not be parsed")
	failed := operationsGroup("second")
	failed.Err = parseError
	if removed, err := run.commitGroup(operationsInput, failed, ""); removed != 0 || !errors.Is(err, parseError) {
		t.Fatalf("failed parse = (%d, %v)", removed, err)
	}
	run.stopMigration()
	assertOperationsLegacy(t, store, owner, true, "second old body")
	assertOperationsCurrent(t, store, operationsInput, "second", true, "previous import body")

	run = startOperationsRun(t, store)
	commitOperationsGroup(t, run, "second", 1)
	run.stopMigration()
	assertOperationsLegacy(t, store, owner, false)
	assertOperationsCurrent(t, store, operationsInput, "second", true)
	assertOperationsLegacy(t, store, otherOwner, true, "first old body", "first old-only body")
	assertOperationsLegacy(t, store, otherSource, true, "other source body")
	assertOperationsLegacy(t, store, otherSnapshot, true, "different snapshot body")
	assertOperationsCurrent(t, store, otherInput, "second", true, "other input body")
}

func startOperationsRun(t *testing.T, store *operationsStore) *migrationRun {
	t.Helper()
	run, err := startMigration(store, operationsDigest)
	if err != nil {
		t.Fatal(err)
	}
	return run
}

func copyOperationsSnapshot(t *testing.T, run *migrationRun) {
	t.Helper()
	if err := run.commitCopy(); err != nil {
		t.Fatal(err)
	}
}

func operationsGroup(owner string, body ...string) codex.Group {
	group := codex.Group{Session: SessionMeta{Source: SourceCodex, SessionID: owner}}
	for _, content := range body {
		group.Messages = append(group.Messages, NormalizedMessage{Source: SourceCodex, SessionID: owner, Membership: "body", Content: content})
	}
	return group
}

func commitOperationsGroup(t *testing.T, run *migrationRun, owner string, wantRemoved int, body ...string) {
	t.Helper()
	if removed, err := run.commitGroup(operationsInput, operationsGroup(owner, body...), ""); err != nil || removed != wantRemoved {
		t.Fatalf("commit %q = (%d, %v), want (%d, nil)", owner, removed, err, wantRemoved)
	}
}

func assertOperationsLegacy(t *testing.T, store *operationsStore, owner legacyMigrationOwner, exists bool, body ...string) {
	t.Helper()
	if gotExists, gotBody := store.legacyConversations[owner], store.legacyBody[owner]; gotExists != exists || !slices.Equal(gotBody, body) {
		t.Fatalf("legacy %v = (%v, %q), want (%v, %q)", owner, gotExists, gotBody, exists, body)
	}
}

func assertOperationsCurrent(t *testing.T, store *operationsStore, input Input, owner string, exists bool, body ...string) {
	t.Helper()
	key := operationsCurrentOwner{input, owner}
	if gotExists, gotBody := store.currentConversations[key], store.currentBody[key]; gotExists != exists || !slices.Equal(gotBody, body) {
		t.Fatalf("current %v = (%v, %q), want (%v, %q)", key, gotExists, gotBody, exists, body)
	}
}

type operationsCurrentOwner struct {
	input Input
	id    string
}

type operationsRows struct {
	receipt              string
	legacyConversations  map[legacyMigrationOwner]bool
	legacyBody           map[legacyMigrationOwner][]string
	currentConversations map[operationsCurrentOwner]bool
	currentBody          map[operationsCurrentOwner][]string
}

func (rows *operationsRows) seedLegacy(owner legacyMigrationOwner, body ...string) {
	rows.legacyConversations[owner] = true
	rows.legacyBody[owner] = body
}

func (rows *operationsRows) seedCurrent(input Input, owner string, body ...string) {
	key := operationsCurrentOwner{input, owner}
	rows.currentConversations[key] = true
	rows.currentBody[key] = body
}

type operationsStore struct {
	operationsRows
	active      *operationsTx
	commitError error
}

func newOperationsStore() *operationsStore {
	return &operationsStore{operationsRows: operationsRows{
		legacyConversations:  make(map[legacyMigrationOwner]bool),
		legacyBody:           make(map[legacyMigrationOwner][]string),
		currentConversations: make(map[operationsCurrentOwner]bool),
		currentBody:          make(map[operationsCurrentOwner][]string),
	}}
}

func (store *operationsStore) copyReceipt() (string, bool, error) {
	return store.receipt, store.receipt != "", nil
}

func (store *operationsStore) checkSnapshot(string) error {
	return nil
}

func (store *operationsStore) beginCopy() (migrationCopyTx, error) {
	return store.begin(Input{})
}

func (store *operationsStore) beginGroup(input Input, _ codex.Group) (migrationGroupTx, error) {
	return store.begin(input)
}

func (store *operationsStore) begin(input Input) (*operationsTx, error) {
	if store.active != nil {
		return nil, fmt.Errorf("previous transaction remains open")
	}
	tx := &operationsTx{
		store: store,
		input: input,
		operationsRows: operationsRows{
			receipt:              store.receipt,
			legacyConversations:  maps.Clone(store.legacyConversations),
			legacyBody:           maps.Clone(store.legacyBody),
			currentConversations: maps.Clone(store.currentConversations),
			currentBody:          maps.Clone(store.currentBody),
		},
	}
	store.active = tx
	return tx, nil
}

type operationsTx struct {
	operationsRows
	store *operationsStore
	input Input
}

func (tx *operationsTx) copySnapshotRows(digest string) error {
	tx.seedLegacy(legacyMigrationOwner{digest, SourceCodex, "first"}, "first old body", "first old-only body")
	tx.seedLegacy(legacyMigrationOwner{digest, SourceCodex, "second"}, "second old body")
	tx.seedLegacy(legacyMigrationOwner{digest, SourceCodex, "third"}, "third old body")
	tx.seedLegacy(legacyMigrationOwner{digest, SourceClaudeCode, "second"}, "other source body")
	return nil
}

func (tx *operationsTx) writeCopyReceipt(digest string) error {
	tx.receipt = digest
	return nil
}

func (tx *operationsTx) ReplaceSession(source Source, owner string) error {
	input := tx.input
	input.Source = source
	key := operationsCurrentOwner{input, owner}
	delete(tx.currentConversations, key)
	delete(tx.currentBody, key)
	return nil
}

func (tx *operationsTx) saveCurrentGroup(group codex.Group, _ string) error {
	key := operationsCurrentOwner{tx.input, group.Session.SessionID}
	tx.currentConversations[key] = true
	bodies := slices.Clone(tx.currentBody[key])
	for _, message := range group.Messages {
		bodies = append(bodies, message.Content)
	}
	tx.currentBody[key] = bodies
	return nil
}

func (tx *operationsTx) removeLegacyBody(owner legacyMigrationOwner) (int, error) {
	n := len(tx.legacyBody[owner])
	delete(tx.legacyBody, owner)
	return n, nil
}

func (tx *operationsTx) removeLegacyConversation(owner legacyMigrationOwner) error {
	delete(tx.legacyConversations, owner)
	return nil
}

func (tx *operationsTx) Commit() error {
	if tx.store.commitError != nil {
		return tx.store.commitError
	}
	tx.store.operationsRows = tx.operationsRows
	tx.store.active = nil
	return nil
}

func (tx *operationsTx) Rollback() error {
	if tx.store.active == tx {
		tx.store.active = nil
	}
	return nil
}
