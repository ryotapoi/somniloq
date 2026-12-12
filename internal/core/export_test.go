package core

func (d *DB) UpsertSession(inputID int64, meta SessionMeta, importedAt string) error {
	return upsertSession(d.db, inputID, meta, importedAt, false)
}

func (d *DB) InsertMessage(inputID int64, msg NormalizedMessage) error {
	return insertMessage(d.db, inputID, msg)
}

func (d *DB) UpsertImportState(inputID int64, state ImportState) error {
	return upsertImportState(d.db, inputID, state)
}

func (d *DB) DeleteInputs(inputIDs []int64) error {
	if len(inputIDs) == 0 {
		return nil
	}
	tx, err := d.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, inputID := range inputIDs {
		if err := deleteInputData(tx, inputID); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (d *DB) ReadSnapshot(read func(*Snapshot) error) error {
	return readSnapshot(d.db, read)
}

func snapshotResult[T any](d *DB, read func(*Snapshot) (T, error)) (T, error) {
	var result T
	err := d.ReadSnapshot(func(snapshot *Snapshot) error {
		var err error
		result, err = read(snapshot)
		return err
	})
	return result, err
}

func (d *DB) GetMessages(inputID int64, source Source, sessionID string) ([]MessageRow, error) {
	return d.getIdentityMessages(inputID, source, rootIdentity(sessionID))
}

func (d *DB) GetIdentityMessages(inputID int64, source Source, identity string) ([]MessageRow, error) {
	return d.getIdentityMessages(inputID, source, identity)
}

func (d *DB) CountSessionMessages(session SessionRow, filter MessageFilter) (int, error) {
	return snapshotResult(d, func(s *Snapshot) (int, error) {
		return s.CountSessionMessages(session, filter)
	})
}

func (d *DB) GetSessionMessagesFiltered(session SessionRow, filter MessageFilter, limit *int, offset int) ([]MessageRow, error) {
	return snapshotResult(d, func(s *Snapshot) ([]MessageRow, error) {
		return s.GetSessionMessagesFiltered(session, filter, limit, offset)
	})
}

func (d *DB) ListSessions(filter SessionFilter) ([]SessionRow, error) {
	return snapshotResult(d, func(s *Snapshot) ([]SessionRow, error) {
		return s.ListSessions(filter)
	})
}

func (d *DB) ListProjects(filter SessionFilter) ([]ProjectRow, error) {
	return snapshotResult(d, func(s *Snapshot) ([]ProjectRow, error) {
		return s.ListProjects(filter)
	})
}

func (d *DB) GetSession(inputID int64, source Source, sessionID string) (*SessionRow, error) {
	return snapshotResult(d, func(s *Snapshot) (*SessionRow, error) {
		return s.GetSession(inputID, source, sessionID)
	})
}

func (d *DB) LookupSessionREF(ref string) (*SessionRow, error) {
	return snapshotResult(d, func(s *Snapshot) (*SessionRow, error) {
		return s.LookupSessionREF(ref)
	})
}

func (d *DB) ResolveSession(ref string) (*SessionResolution, error) {
	return snapshotResult(d, func(s *Snapshot) (*SessionResolution, error) {
		return s.ResolveSession(ref)
	})
}

func (d *DB) SearchGroups(candidates SearchCandidates, filter SessionFilter, matcher *PatternMatcher, all bool, mode SearchTimeMode) ([]SearchGroup, error) {
	return snapshotResult(d, func(s *Snapshot) ([]SearchGroup, error) {
		return s.SearchGroups(candidates, filter, matcher, all, mode)
	})
}
